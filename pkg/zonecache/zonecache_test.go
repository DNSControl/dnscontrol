package zonecache

import (
	"errors"
	"slices"
	"testing"
)

func TestHasZone(t *testing.T) {
	c := New[int](func() (map[string]int, error) {
		return map[string]int{"example.com": 1, "other.com": 2}, nil
	})

	got, err := c.HasZone("example.com")
	if err != nil || !got {
		t.Errorf("HasZone(example.com) = %v, %v; want true, nil", got, err)
	}

	got, err = c.HasZone("missing.com")
	if err != nil || got {
		t.Errorf("HasZone(missing.com) = %v, %v; want false, nil", got, err)
	}
}

func TestHasZoneFetchError(t *testing.T) {
	c := New[int](func() (map[string]int, error) {
		return nil, errors.New("fetch failed")
	})

	if _, err := c.HasZone("example.com"); err == nil {
		t.Error("HasZone should propagate the fetch error")
	}
}

func TestGetZone(t *testing.T) {
	c := New[int](func() (map[string]int, error) {
		return map[string]int{"example.com": 1}, nil
	})

	got, err := c.GetZone("example.com")
	if err != nil || got != 1 {
		t.Errorf("GetZone(example.com) = %v, %v; want 1, nil", got, err)
	}

	_, err = c.GetZone("missing.com")
	if !errors.Is(err, ErrZoneNotFound) {
		t.Errorf("GetZone(missing.com) error = %v; want ErrZoneNotFound", err)
	}
}

func TestGetZoneFetchError(t *testing.T) {
	c := New[int](func() (map[string]int, error) {
		return nil, errors.New("fetch failed")
	})

	if _, err := c.GetZone("example.com"); err == nil {
		t.Error("GetZone should propagate the fetch error")
	}
}

func TestGetZoneNames(t *testing.T) {
	c := New[int](func() (map[string]int, error) {
		return map[string]int{"example.com": 1, "other.com": 2, "zzz.com": 3}, nil
	})

	got, err := c.GetZoneNames()
	if err != nil {
		t.Fatalf("GetZoneNames() error = %v", err)
	}
	slices.Sort(got)
	want := []string{"example.com", "other.com", "zzz.com"}
	if !slices.Equal(got, want) {
		t.Errorf("GetZoneNames() = %v, want %v", got, want)
	}
}

func TestGetZoneNamesFetchError(t *testing.T) {
	c := New[int](func() (map[string]int, error) {
		return nil, errors.New("fetch failed")
	})

	if _, err := c.GetZoneNames(); err == nil {
		t.Error("GetZoneNames should propagate the fetch error")
	}
}

// TestFetchAllCalledOnce verifies that a successful fetch caches the result
// for subsequent lookups, and that SetZone on a cached cache does not re-fetch.
func TestFetchAllCalledOnce(t *testing.T) {
	fetches := 0
	c := New[int](func() (map[string]int, error) {
		fetches++
		return map[string]int{"example.com": 1}, nil
	})

	for range 4 {
		if _, err := c.HasZone("example.com"); err != nil {
			t.Fatalf("HasZone() error = %v", err)
		}
	}
	if _, err := c.GetZone("example.com"); err != nil {
		t.Fatalf("GetZone() error = %v", err)
	}
	if _, err := c.GetZoneNames(); err != nil {
		t.Fatalf("GetZoneNames() error = %v", err)
	}
	c.SetZone("another.com", 7)
	if fetches != 1 {
		t.Errorf("fetchAll called %d times, want 1", fetches)
	}

	// The zone set after caching must be readable.
	if got, err := c.GetZone("another.com"); err != nil || got != 7 {
		t.Errorf("GetZone(another.com) = %v, %v; want 7, nil", got, err)
	}
}

// TestFailedFetchIsRetried verifies that a failed fetch does not mark the
// cache as filled: the next lookup fetches again.
func TestFailedFetchIsRetried(t *testing.T) {
	fetches := 0
	fail := true
	c := New[int](func() (map[string]int, error) {
		fetches++
		if fail {
			return nil, errors.New("fetch failed")
		}
		return map[string]int{"example.com": 1}, nil
	})

	if _, err := c.HasZone("example.com"); err == nil {
		t.Fatal("first HasZone should fail")
	}

	fail = false
	got, err := c.HasZone("example.com")
	if err != nil || !got {
		t.Errorf("retry HasZone = %v, %v; want true, nil", got, err)
	}
	if fetches != 2 {
		t.Errorf("fetchAll called %d times, want 2", fetches)
	}
}

// TestSetZoneBeforeFetch verifies that a zone set before the first fetch is
// not wiped out when the cache is later filled.
func TestSetZoneBeforeFetch(t *testing.T) {
	c := New[int](func() (map[string]int, error) {
		return map[string]int{"example.com": 1}, nil
	})

	c.SetZone("manual.com", 42)

	// The first lookup triggers the fetch, which must merge rather than replace.
	if got, err := c.GetZone("manual.com"); err != nil || got != 42 {
		t.Errorf("GetZone(manual.com) = %v, %v; want 42, nil", got, err)
	}
	if got, err := c.GetZone("example.com"); err != nil || got != 1 {
		t.Errorf("GetZone(example.com) = %v, %v; want 1, nil", got, err)
	}
}
