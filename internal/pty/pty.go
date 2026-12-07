// Package pty opens pseudo-terminals in pure Go: /dev/ptmx on macOS and
// Linux, ConPTY on Windows. A PTY is what a terminal session reads and
// writes; it knows nothing about terminal emulation, which is vtcore's
// work, or about drawing, which the view's is.
package pty

import (
	"errors"
	"os"
	"os/exec"
)

// ErrUnsupported says the platform has no PTY here yet.
var ErrUnsupported = errors.New("pty: not supported on this platform")

// Options are the options of a PTY's program.
type Options struct {
	// Command is the argv to run. Empty uses the user's shell.
	Command []string

	// Dir is the working directory. Empty is the current one.
	Dir string

	// Env is the program's complete environment. Empty uses this process's
	// environment with TERM and friends set for a terminal.
	Env []string

	// Cols and Rows are the grid the program starts at.
	Cols, Rows int

	// CellW and CellH are a cell's size in pixels, which size-aware
	// programs ask for. 0 keeps the grid the only size.
	CellW, CellH int
}

// PTY is a pseudo-terminal running one program. Read is the program's
// output; Write is its input, what the user typed and what the emulator
// answered to its queries. One PTY is not safe for concurrent Write; a
// session serializes its writers.
type PTY struct {
	file *os.File
	cmd  *exec.Cmd
	pid  int

	done chan struct{}
}

// Shell returns the argv of the user's shell.
func Shell() []string {
	if sh := os.Getenv("SHELL"); sh != "" {
		return []string{sh}
	}
	return []string{"/bin/sh"}
}

// PID is the program's pid, also its session's id on macOS and Linux.
func (p *PTY) PID() int { return p.pid }

// Done is closed once the program exited and its resources are reaped.
func (p *PTY) Done() <-chan struct{} { return p.done }
