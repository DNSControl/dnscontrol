package js

import (
	"container/heap"
	"time"

	"github.com/grafana/sobek"
)

// eventLoop runs timers (setTimeout and friends) and the completions of
// asynchronous Go work (such as fetch) on the goroutine that owns the
// runtime. A sobek.Runtime is not safe for concurrent use, so all access to
// it happens in Run, or in builtins that Run (or the main script) calls.
//
// Promise jobs need no help from the loop: sobek runs them when the
// outermost call into the runtime returns.
type eventLoop struct {
	vm *sobek.Runtime

	// Timers, ordered by when they are due. Only touched on the loop goroutine.
	timers    timerHeap
	timerByID map[int64]*timer
	nextID    int64
	nextSeq   int64

	// Completions of asynchronous Go work. pending counts the work that has
	// been started and whose completion has not yet been run.
	completions chan func() error
	pending     int
	closed      chan struct{} // closed by Close; unblocks finish() calls
}

// Minimum delays, matching ottoext (the previous implementation).
const (
	minTimeoutDelay  = 4 * time.Millisecond
	minIntervalDelay = 10 * time.Millisecond
)

type timer struct {
	id       int64
	seq      int64 // breaks ties between timers due at the same time
	when     time.Time
	interval time.Duration // zero for a one-shot timer
	fn       sobek.Callable
	args     []sobek.Value
	index    int // position in the heap
}

type timerHeap []*timer

func (h timerHeap) Len() int { return len(h) }
func (h timerHeap) Less(i, j int) bool {
	if h[i].when.Equal(h[j].when) {
		return h[i].seq < h[j].seq
	}
	return h[i].when.Before(h[j].when)
}
func (h timerHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
	h[i].index = i
	h[j].index = j
}
func (h *timerHeap) Push(x any) {
	t := x.(*timer)
	t.index = len(*h)
	*h = append(*h, t)
}
func (h *timerHeap) Pop() any {
	old := *h
	t := old[len(old)-1]
	old[len(old)-1] = nil
	*h = old[:len(old)-1]
	t.index = -1
	return t
}

func newEventLoop(vm *sobek.Runtime) *eventLoop {
	return &eventLoop{
		vm:          vm,
		timerByID:   map[int64]*timer{},
		completions: make(chan func() error),
		closed:      make(chan struct{}),
	}
}

// defineTimers adds setTimeout, setInterval, setImmediate and their clear
// functions to the runtime.
func (l *eventLoop) defineTimers() error {
	funcs := map[string]func(sobek.FunctionCall) sobek.Value{
		"setTimeout":     func(c sobek.FunctionCall) sobek.Value { return l.setTimer(c, false, minTimeoutDelay) },
		"setInterval":    func(c sobek.FunctionCall) sobek.Value { return l.setTimer(c, true, minIntervalDelay) },
		"setImmediate":   l.setImmediate,
		"clearTimeout":   l.clearTimer,
		"clearInterval":  l.clearTimer,
		"clearImmediate": l.clearTimer,
	}
	for name, fn := range funcs {
		if err := l.vm.Set(name, fn); err != nil {
			return err
		}
	}
	return nil
}

// setTimer implements setTimeout(fn, delay, ...args) and setInterval.
func (l *eventLoop) setTimer(call sobek.FunctionCall, repeat bool, minDelay time.Duration) sobek.Value {
	delay := time.Duration(call.Argument(1).ToInteger()) * time.Millisecond
	delay = max(delay, minDelay)
	var extra []sobek.Value
	if len(call.Arguments) > 2 {
		extra = call.Arguments[2:]
	}
	t := l.addTimer(call.Argument(0), delay, extra)
	if repeat {
		t.interval = delay
	}
	return l.vm.ToValue(t.id)
}

// setImmediate implements setImmediate(fn, ...args).
func (l *eventLoop) setImmediate(call sobek.FunctionCall) sobek.Value {
	var extra []sobek.Value
	if len(call.Arguments) > 1 {
		extra = call.Arguments[1:]
	}
	return l.vm.ToValue(l.addTimer(call.Argument(0), time.Millisecond, extra).id)
}

func (l *eventLoop) addTimer(fnValue sobek.Value, delay time.Duration, args []sobek.Value) *timer {
	fn, ok := sobek.AssertFunction(fnValue)
	if !ok {
		panic(l.vm.NewTypeError("timer callback must be a function"))
	}
	l.nextID++
	l.nextSeq++
	t := &timer{id: l.nextID, seq: l.nextSeq, when: time.Now().Add(delay), fn: fn, args: args}
	heap.Push(&l.timers, t)
	l.timerByID[t.id] = t
	return t
}

// clearTimer implements clearTimeout(id), clearInterval and clearImmediate.
// Unknown or already-run ids are ignored.
func (l *eventLoop) clearTimer(call sobek.FunctionCall) sobek.Value {
	id := call.Argument(0).ToInteger()
	if t, ok := l.timerByID[id]; ok {
		delete(l.timerByID, id)
		if t.index >= 0 {
			heap.Remove(&l.timers, t.index)
		}
	}
	return sobek.Undefined()
}

// startAsync records that asynchronous Go work has begun. The work must
// call finish exactly once, from any goroutine, with a function that runs
// on the loop goroutine (for example, to resolve a Promise).
func (l *eventLoop) startAsync() (finish func(func() error)) {
	l.pending++
	return func(fn func() error) {
		select {
		case l.completions <- fn:
		case <-l.closed: // The loop is gone; drop the completion.
		}
	}
}

// Close releases goroutines still waiting to deliver completions. Call it
// when the runtime is no longer used, even if Run was never called.
func (l *eventLoop) Close() {
	close(l.closed)
}

// Run runs timers and completions until there is nothing left to wait for,
// or until a callback returns an error (such as an uncaught exception).
func (l *eventLoop) Run() error {
	for len(l.timers) > 0 || l.pending > 0 {
		var due <-chan time.Time
		var tm *time.Timer
		if len(l.timers) > 0 {
			wait := time.Until(l.timers[0].when)
			if wait <= 0 {
				if err := l.runTimer(heap.Pop(&l.timers).(*timer)); err != nil {
					return err
				}
				continue
			}
			tm = time.NewTimer(wait)
			due = tm.C
		}
		var err error
		select {
		case fn := <-l.completions:
			l.pending--
			err = fn()
		case <-due:
		}
		if tm != nil {
			tm.Stop()
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (l *eventLoop) runTimer(t *timer) error {
	if t.interval > 0 {
		// Reschedule before running, so the callback can clear it.
		l.nextSeq++
		t.seq = l.nextSeq
		t.when = time.Now().Add(t.interval)
		heap.Push(&l.timers, t)
	} else {
		delete(l.timerByID, t.id)
	}
	_, err := t.fn(sobek.Undefined(), t.args...)
	return err
}
