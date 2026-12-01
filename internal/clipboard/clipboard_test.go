package clipboard

import (
	"bytes"
	"encoding/base64"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func osc52(text string) string {
	return "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte(text)) + "\x07"
}

type fakeWriter struct {
	values []string
	err    error
}

func (f *fakeWriter) Write(text string) error {
	f.values = append(f.values, text)
	return f.err
}

func newWriter(out *bytes.Buffer, clip HostWriter) *OSC52Writer {
	return &OSC52Writer{Out: out, Clipboard: clip}
}

func TestOSC52WriterForwardsClipboardAndPassesThrough(t *testing.T) {
	var out bytes.Buffer
	clip := &fakeWriter{}
	writer := newWriter(&out, clip)
	input := "before " + osc52("hello world") + " after"
	if _, err := writer.Write([]byte(input)); err != nil {
		t.Fatalf("write: %v", err)
	}
	if got := out.String(); got != "before  after" {
		t.Fatalf("terminal output = %q", got)
	}
	if len(clip.values) != 1 || clip.values[0] != "hello world" {
		t.Fatalf("clipboard values = %q", clip.values)
	}
}

func TestOSC52WriterHandlesMultipleTargets(t *testing.T) {
	var out bytes.Buffer
	clip := &fakeWriter{}
	writer := newWriter(&out, clip)
	sequence := "\x1b]52;c;p;" + base64.StdEncoding.EncodeToString([]byte("both")) + "\x07"
	if _, err := writer.Write([]byte(sequence)); err != nil {
		t.Fatalf("write: %v", err)
	}
	if len(clip.values) != 1 || clip.values[0] != "both" {
		t.Fatalf("clipboard values = %q", clip.values)
	}
}

func TestOSC52WriterHandlesStringTerminator(t *testing.T) {
	var out bytes.Buffer
	clip := &fakeWriter{}
	writer := newWriter(&out, clip)
	sequence := "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte("st")) + "\x1b\\"
	if _, err := writer.Write([]byte(sequence)); err != nil {
		t.Fatalf("write: %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("terminal output = %q, want empty", out.String())
	}
	if len(clip.values) != 1 || clip.values[0] != "st" {
		t.Fatalf("clipboard values = %q", clip.values)
	}
}

func TestOSC52WriterHandlesSplitWrites(t *testing.T) {
	var out bytes.Buffer
	clip := &fakeWriter{}
	writer := newWriter(&out, clip)
	input := []byte("a" + osc52("split") + "b")
	for _, b := range input {
		if _, err := writer.Write([]byte{b}); err != nil {
			t.Fatalf("write: %v", err)
		}
	}
	if got := out.String(); got != "ab" {
		t.Fatalf("terminal output = %q", got)
	}
	if len(clip.values) != 1 || clip.values[0] != "split" {
		t.Fatalf("clipboard values = %q", clip.values)
	}
}

func TestOSC52WriterPassesThroughOtherOSC(t *testing.T) {
	var out bytes.Buffer
	clip := &fakeWriter{}
	writer := newWriter(&out, clip)
	input := "\x1b]0;window title\x07visible"
	if _, err := writer.Write([]byte(input)); err != nil {
		t.Fatalf("write: %v", err)
	}
	if out.String() != input {
		t.Fatalf("terminal output = %q, want %q", out.String(), input)
	}
	if len(clip.values) != 0 {
		t.Fatalf("clipboard values = %q, want none", clip.values)
	}
}

func TestOSC52WriterPassesThroughWhenHostWriteFails(t *testing.T) {
	var out bytes.Buffer
	clip := &fakeWriter{err: errors.New("no clipboard")}
	writer := newWriter(&out, clip)
	sequence := osc52("keep me")
	if _, err := writer.Write([]byte(sequence)); err != nil {
		t.Fatalf("write: %v", err)
	}
	if out.String() != sequence {
		t.Fatalf("terminal output = %q, want the original sequence", out.String())
	}
}

func TestOSC52WriterStripsClear(t *testing.T) {
	var out bytes.Buffer
	clip := &fakeWriter{}
	writer := newWriter(&out, clip)
	if _, err := writer.Write([]byte("\x1b]52;c;\x07")); err != nil {
		t.Fatalf("write: %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("terminal output = %q, want empty", out.String())
	}
	if len(clip.values) != 0 {
		t.Fatalf("clipboard values = %q, want none", clip.values)
	}
}

func TestOSC52WriterFlushesPartialTail(t *testing.T) {
	var out bytes.Buffer
	writer := newWriter(&out, &fakeWriter{})
	partial := []byte("\x1b]52;c;aGVs")
	if _, err := writer.Write(partial); err != nil {
		t.Fatalf("write: %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("terminal output before flush = %q, want empty", out.String())
	}
	if err := writer.Flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}
	if got := out.String(); got != string(partial) {
		t.Fatalf("terminal output = %q, want %q", got, partial)
	}
}

func TestOSC52WriterHandlesMultipleSequences(t *testing.T) {
	var out bytes.Buffer
	clip := &fakeWriter{}
	writer := newWriter(&out, clip)
	input := osc52("one") + "middle" + osc52("two")
	if _, err := writer.Write([]byte(input)); err != nil {
		t.Fatalf("write: %v", err)
	}
	if got := out.String(); got != "middle" {
		t.Fatalf("terminal output = %q", got)
	}
	if len(clip.values) != 2 || clip.values[0] != "one" || clip.values[1] != "two" {
		t.Fatalf("clipboard values = %q", clip.values)
	}
}

func TestOSC52WriterDropsWhitespaceInPayload(t *testing.T) {
	var out bytes.Buffer
	clip := &fakeWriter{}
	writer := newWriter(&out, clip)
	encoded := base64.StdEncoding.EncodeToString([]byte("wrapped payload"))
	// Terminals may wrap long base64 with newlines.
	input := "\x1b]52;c;" + encoded[:4] + "\n" + encoded[4:] + "\x07"
	if _, err := writer.Write([]byte(input)); err != nil {
		t.Fatalf("write: %v", err)
	}
	if len(clip.values) != 1 || clip.values[0] != "wrapped payload" {
		t.Fatalf("clipboard values = %q", clip.values)
	}
}

func TestFilterWrapReturnsOriginalWithoutTool(t *testing.T) {
	var out bytes.Buffer
	filter := Filter{Writer: HostClipboard{Command: func(string) (string, []string, bool) {
		return "", nil, false
	}}}
	if got := filter.Wrap(&out); got != &out {
		t.Fatal("Wrap should return the original writer when no clipboard tool exists")
	}
}

func TestFilterWrapReturnsOSC52WriterWithTool(t *testing.T) {
	var out bytes.Buffer
	filter := Filter{Writer: HostClipboard{Command: func(string) (string, []string, bool) {
		return "wl-copy", nil, true
	}}}
	if _, ok := filter.Wrap(&out).(*OSC52Writer); !ok {
		t.Fatalf("Wrap returned %T, want *OSC52Writer", filter.Wrap(&out))
	}
}

func TestHostWriterRunsSelectedCommand(t *testing.T) {
	var gotName string
	var gotArgs []string
	var gotInput string
	writer := HostClipboard{
		Command: func(goos string) (string, []string, bool) {
			return "xclip", []string{"-selection", "clipboard"}, true
		},
		Run: func(name string, args []string, stdin string) error {
			gotName = name
			gotArgs = args
			gotInput = stdin
			return nil
		},
	}
	if err := writer.Write("copy me"); err != nil {
		t.Fatalf("write: %v", err)
	}
	if gotInput != "copy me" {
		t.Fatalf("input = %q", gotInput)
	}
	if gotName != "xclip" {
		t.Fatalf("name = %q", gotName)
	}
	if len(gotArgs) != 2 || gotArgs[0] != "-selection" || gotArgs[1] != "clipboard" {
		t.Fatalf("args = %v", gotArgs)
	}
}

func TestHostClipboardAvailable(t *testing.T) {
	found := HostClipboard{Command: func(string) (string, []string, bool) {
		return "wl-copy", nil, true
	}}
	if !found.Available() {
		t.Fatal("expected Available for a selected command")
	}
	missing := HostClipboard{Command: func(string) (string, []string, bool) {
		return "", nil, false
	}}
	if missing.Available() {
		t.Fatal("expected unavailable when no command is selected")
	}
}

func TestHostWriterReportsMissingTool(t *testing.T) {
	writer := HostClipboard{
		Command: func(string) (string, []string, bool) { return "", nil, false },
		Run:     func(string, []string, string) error { return nil },
	}
	if err := writer.Write("text"); err == nil || !strings.Contains(err.Error(), "no supported") {
		t.Fatalf("err = %v, want a missing-tool error", err)
	}
}

func TestOSC52WriterForwardsOversizedMalformedSequence(t *testing.T) {
	var out bytes.Buffer
	clip := &fakeWriter{}
	writer := newWriter(&out, clip)
	input := append([]byte("\x1b]52;c;"), bytes.Repeat([]byte("A"), maxOSC+16)...)
	if _, err := writer.Write(input); err != nil {
		t.Fatalf("write: %v", err)
	}
	if !bytes.Equal(out.Bytes(), input) {
		t.Fatalf("terminal output = %d bytes, want the %d-byte input preserved", out.Len(), len(input))
	}
	if len(writer.pending) != 0 {
		t.Fatalf("pending = %d bytes, want buffered data flushed", len(writer.pending))
	}
	if len(clip.values) != 0 {
		t.Fatalf("clipboard values = %q, want none", clip.values)
	}
}

func testProbe(commands map[string]bool, wsl bool, env map[string]string) commandProbe {
	return commandProbe{
		HasCommand: func(name string) bool { return commands[name] },
		IsWSL:      func() bool { return wsl },
		Getenv:     func(key string) string { return env[key] },
	}
}

func TestClipboardCommandForPlatforms(t *testing.T) {
	tests := []struct {
		name     string
		goos     string
		probe    commandProbe
		wantName string
		wantArgs []string
		wantOK   bool
	}{
		{
			name:     "darwin uses pbcopy",
			goos:     "darwin",
			probe:    testProbe(nil, false, nil),
			wantName: "pbcopy",
			wantOK:   true,
		},
		{
			name:     "windows uses clip.exe",
			goos:     "windows",
			probe:    testProbe(nil, false, nil),
			wantName: "clip.exe",
			wantOK:   true,
		},
		{
			name:     "wsl uses clip.exe before display tools",
			goos:     "linux",
			probe:    testProbe(map[string]bool{"wl-copy": true, "xclip": true}, true, map[string]string{"WAYLAND_DISPLAY": "wayland-0", "DISPLAY": ":0"}),
			wantName: "clip.exe",
			wantOK:   true,
		},
		{
			name:     "wayland prefers wl-copy over x11 tools",
			goos:     "linux",
			probe:    testProbe(map[string]bool{"wl-copy": true, "xclip": true}, false, map[string]string{"WAYLAND_DISPLAY": "wayland-0", "DISPLAY": ":0"}),
			wantName: "wl-copy",
			wantOK:   true,
		},
		{
			name:     "x11 prefers xclip",
			goos:     "linux",
			probe:    testProbe(map[string]bool{"xclip": true, "xsel": true}, false, map[string]string{"DISPLAY": ":0"}),
			wantName: "xclip",
			wantArgs: []string{"-selection", "clipboard"},
			wantOK:   true,
		},
		{
			name:     "x11 falls back to xsel",
			goos:     "linux",
			probe:    testProbe(map[string]bool{"xsel": true}, false, map[string]string{"DISPLAY": ":0"}),
			wantName: "xsel",
			wantArgs: []string{"--clipboard", "--input"},
			wantOK:   true,
		},
		{
			name:     "fallback wl-copy without display variables",
			goos:     "linux",
			probe:    testProbe(map[string]bool{"wl-copy": true}, false, nil),
			wantName: "wl-copy",
			wantOK:   true,
		},
		{
			name:     "fallback xclip without display variables",
			goos:     "linux",
			probe:    testProbe(map[string]bool{"xclip": true}, false, nil),
			wantName: "xclip",
			wantArgs: []string{"-selection", "clipboard"},
			wantOK:   true,
		},
		{
			name:     "fallback xsel without display variables",
			goos:     "linux",
			probe:    testProbe(map[string]bool{"xsel": true}, false, nil),
			wantName: "xsel",
			wantArgs: []string{"--clipboard", "--input"},
			wantOK:   true,
		},
		{
			name:   "linux with no tools",
			goos:   "linux",
			probe:  testProbe(nil, false, map[string]string{"WAYLAND_DISPLAY": "wayland-0", "DISPLAY": ":0"}),
			wantOK: false,
		},
		{
			name:   "unsupported operating system",
			goos:   "plan9",
			probe:  testProbe(map[string]bool{"wl-copy": true}, false, nil),
			wantOK: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			name, args, ok := clipboardCommandFor(tc.goos, tc.probe)
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tc.wantOK)
			}
			if name != tc.wantName {
				t.Fatalf("name = %q, want %q", name, tc.wantName)
			}
			if !reflect.DeepEqual(args, tc.wantArgs) {
				t.Fatalf("args = %v, want %v", args, tc.wantArgs)
			}
		})
	}
}
