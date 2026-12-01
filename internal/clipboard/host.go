package clipboard

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// CommandRunner runs one host clipboard command. It is injectable for tests.
type CommandRunner func(name string, args []string, stdin string) error

// CommandSelector picks the host clipboard command for a platform. It is
// injectable for tests.
type CommandSelector func(goos string) (string, []string, bool)

// HostClipboard uses the host clipboard tools. Payloads are passed on stdin
// and never logged.
type HostClipboard struct {
	Run     CommandRunner
	Command CommandSelector
}

// NewHostWriter returns a writer for the current host platform.
func NewHostWriter() HostClipboard {
	return HostClipboard{Run: runCommand}
}

// Available reports whether a known host clipboard tool was found.
func (w HostClipboard) Available() bool {
	selectCommand := w.Command
	if selectCommand == nil {
		selectCommand = clipboardCommand
	}
	_, _, ok := selectCommand(runtime.GOOS)
	return ok
}

// Write writes text to the host clipboard.
func (w HostClipboard) Write(text string) error {
	if w.Run == nil {
		w.Run = runCommand
	}
	selectCommand := w.Command
	if selectCommand == nil {
		selectCommand = clipboardCommand
	}
	name, args, ok := selectCommand(runtime.GOOS)
	if !ok {
		return errors.New("no supported host clipboard tool found")
	}
	return w.Run(name, args, text)
}

// commandProbe supplies the host facts used to choose a clipboard tool. It is
// injectable so the platform mapping is testable without the host environment.
type commandProbe struct {
	HasCommand func(string) bool
	IsWSL      func() bool
	Getenv     func(string) string
}

var hostProbe = commandProbe{
	HasCommand: hasCommand,
	IsWSL:      isWSL,
	Getenv:     os.Getenv,
}

// clipboardCommand picks a platform clipboard command for the current host.
func clipboardCommand(goos string) (string, []string, bool) {
	return clipboardCommandFor(goos, hostProbe)
}

// clipboardCommandFor picks a platform clipboard command. Linux prefers the
// tool matching the active display server, then any installed fallback. The
// boolean reports whether a known tool was selected.
func clipboardCommandFor(goos string, probe commandProbe) (string, []string, bool) {
	switch goos {
	case "darwin":
		return "pbcopy", nil, true
	case "windows":
		return "clip.exe", nil, true
	case "linux":
		// WSL exposes clip.exe regardless of X/Wayland variables.
		if probe.IsWSL() {
			return "clip.exe", nil, true
		}
		wayland := probe.Getenv("WAYLAND_DISPLAY") != ""
		x11 := probe.Getenv("DISPLAY") != ""
		if wayland && probe.HasCommand("wl-copy") {
			return "wl-copy", nil, true
		}
		if x11 && probe.HasCommand("xclip") {
			return "xclip", []string{"-selection", "clipboard"}, true
		}
		if x11 && probe.HasCommand("xsel") {
			return "xsel", []string{"--clipboard", "--input"}, true
		}
		if probe.HasCommand("wl-copy") {
			return "wl-copy", nil, true
		}
		if probe.HasCommand("xclip") {
			return "xclip", []string{"-selection", "clipboard"}, true
		}
		if probe.HasCommand("xsel") {
			return "xsel", []string{"--clipboard", "--input"}, true
		}
		return "", nil, false
	default:
		return "", nil, false
	}
}

func hasCommand(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func isWSL() bool {
	// Uname reports a Microsoft kernel on WSL 1 and 2.
	out, err := exec.Command("uname", "-r").Output()
	if err != nil {
		return false
	}
	lower := strings.ToLower(string(out))
	return strings.Contains(lower, "microsoft") || strings.Contains(lower, "wsl")
}

func runCommand(name string, args []string, stdin string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = strings.NewReader(stdin)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("run %s: %w", name, err)
	}
	return nil
}
