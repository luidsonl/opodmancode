// Package terminal contains terminal detection helpers used for interactive
// forwarding. It has no provider or agent dependencies.
package terminal

import (
	"io"
	"os"
)

// IsTerminal reports whether an input stream is backed by a character device.
func IsTerminal(input io.Reader) bool {
	file, ok := input.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}
