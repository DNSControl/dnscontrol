package printer

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestPrintln checks that Println prints its arguments like fmt.Println,
// not as a bracketed slice.
func TestPrintln(t *testing.T) {
	output := &bytes.Buffer{}
	p := ConsolePrinter{Writer: output}

	p.Println("a", "b")
	assert.Equal(t, "a b\n", output.String())
}
