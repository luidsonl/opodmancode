// Package clipboard forwards OSC 52 clipboard writes from a sandboxed agent
// to the host clipboard.
//
// Agents such as OpenCode copy by emitting OSC 52 on their terminal output.
// When an intermediate terminal drops or cannot handle that sequence, the copy
// never reaches the host. The writer here scans the output stream, decodes
// OSC 52 payloads, and applies them with a native host clipboard tool. Other
// terminal output passes through unchanged.
package clipboard

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
)

const (
	esc = 0x1b
	bel = 0x07

	// maxOSC bounds one buffered escape sequence so a hostile or malformed
	// stream cannot exhaust host memory.
	maxOSC = 4 << 20
)

// HostWriter applies text to the host clipboard.
type HostWriter interface {
	Write(text string) error
}

// Filter builds terminal output writers that forward clipboard writes.
type Filter struct {
	Writer HostWriter
}

// New returns a filter using the current host's clipboard tool.
func New() Filter {
	return Filter{Writer: NewHostWriter()}
}

// Wrap returns out unchanged when no host clipboard tool is available, so the
// original OSC 52 sequence still reaches a capable terminal. Otherwise it
// returns a writer that applies OSC 52 payloads to the host clipboard and
// removes them from the terminal stream.
func (f Filter) Wrap(out io.Writer) io.Writer {
	if out == nil {
		return nil
	}
	writer := f.Writer
	if writer == nil {
		writer = NewHostWriter()
	}
	if host, ok := writer.(HostClipboard); ok && !host.Available() {
		return out
	}
	return &OSC52Writer{Out: out, Clipboard: writer}
}

// OSC52Writer scans terminal output for OSC 52 sequences and applies their
// payloads to the host clipboard. Non-clipboard output is forwarded unchanged.
// It is not safe for concurrent Write calls.
type OSC52Writer struct {
	Out       io.Writer
	Clipboard HostWriter

	pending []byte
}

// Write scans p, buffering partial escape sequences between calls.
func (w *OSC52Writer) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	w.pending = append(w.pending, p...)
	if err := w.process(false); err != nil {
		return len(p), err
	}
	return len(p), nil
}

// Flush forwards any buffered partial sequence. Call it after the output
// stream ends so a truncated tail is not lost.
func (w *OSC52Writer) Flush() error {
	return w.process(true)
}

func (w *OSC52Writer) process(final bool) error {
	for {
		idx := bytes.IndexByte(w.pending, esc)
		if idx < 0 {
			if err := w.writeOut(w.pending); err != nil {
				return err
			}
			w.pending = w.pending[:0]
			return nil
		}
		if idx > 0 {
			if err := w.writeOut(w.pending[:idx]); err != nil {
				return err
			}
			w.pending = w.pending[idx:]
		}

		if len(w.pending) == 1 {
			if final {
				return w.flushAll()
			}
			return nil
		}
		if w.pending[1] != ']' {
			// Not an operating-system command; forward the escape byte.
			if err := w.writeOut(w.pending[:1]); err != nil {
				return err
			}
			w.pending = w.pending[1:]
			continue
		}

		end, termLen, found := findOSCEnd(w.pending)
		if !found {
			if final {
				return w.flushAll()
			}
			if len(w.pending) > maxOSC {
				// Malformed sequence without a terminator; emit one byte and
				// keep scanning instead of buffering forever.
				if err := w.writeOut(w.pending[:1]); err != nil {
					return err
				}
				w.pending = w.pending[1:]
				continue
			}
			return nil
		}

		handled := w.handleOSC(w.pending[:end])
		if !handled {
			if err := w.writeOut(w.pending[:end+termLen]); err != nil {
				return err
			}
		}
		w.pending = w.pending[end+termLen:]
	}
}

func (w *OSC52Writer) writeOut(p []byte) error {
	if len(p) == 0 {
		return nil
	}
	if w.Out == nil {
		return nil
	}
	if _, err := w.Out.Write(p); err != nil {
		return fmt.Errorf("write terminal output: %w", err)
	}
	return nil
}

func (w *OSC52Writer) flushAll() error {
	if err := w.writeOut(w.pending); err != nil {
		return err
	}
	w.pending = w.pending[:0]
	return nil
}

// findOSCEnd returns the index just past the OSC body and the terminator
// length. A stray ESC inside the body ends the malformed sequence without
// consuming it so it can be rescanned.
func findOSCEnd(b []byte) (end, termLen int, found bool) {
	for i := 2; i < len(b); i++ {
		switch b[i] {
		case bel:
			return i, 1, true
		case esc:
			if i+1 >= len(b) {
				return 0, 0, false
			}
			if b[i+1] == '\\' {
				return i, 2, true
			}
			return i, 0, true
		}
	}
	return 0, 0, false
}

// handleOSC applies an OSC 52 payload and reports whether it was consumed.
// Non-OSC-52 sequences, invalid payloads, and host write failures return false
// so the caller forwards the original bytes to the terminal.
func (w *OSC52Writer) handleOSC(body []byte) bool {
	prefix := []byte("\x1b]52;")
	if !bytes.HasPrefix(body, prefix) {
		return false
	}
	rest := body[len(prefix):]
	// The payload is base64, which never contains ';'. Using the last
	// separator also accepts multiple selection targets such as "c;p".
	separator := bytes.LastIndexByte(rest, ';')
	if separator < 0 {
		return false
	}
	data := rest[separator+1:]
	if len(data) == 0 {
		// Clearing the terminal clipboard is not mirrored to the host.
		return true
	}
	text, ok := decodeOSC52Data(data)
	if !ok {
		return false
	}
	if len(text) == 0 {
		return true
	}
	if w.Clipboard == nil {
		return false
	}
	if err := w.Clipboard.Write(string(text)); err != nil {
		return false
	}
	return true
}

func decodeOSC52Data(data []byte) ([]byte, bool) {
	clean := make([]byte, 0, len(data))
	for _, b := range data {
		if b == '\r' || b == '\n' || b == ' ' || b == '\t' {
			continue
		}
		clean = append(clean, b)
	}
	if len(clean) == 0 {
		return nil, true
	}
	if decoded, err := base64.StdEncoding.DecodeString(string(clean)); err == nil {
		return decoded, true
	}
	// Some terminals omit padding.
	if decoded, err := base64.RawStdEncoding.DecodeString(string(clean)); err == nil {
		return decoded, true
	}
	return nil, false
}
