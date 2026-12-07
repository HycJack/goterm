//go:build windows

package pty

import "errors"

// Open is ConPTY on Windows, which this build does not bring yet: the
// session model and the emulator above it are platform-free, and the
// same PTY interface is what the ConPTY build implements, as nsgo's
// base/terminal/internal/pty does with x/sys/windows.
func Open(o Options) (*PTY, error) {
	return nil, ErrUnsupported
}

func (p *PTY) Read(b []byte) (int, error)      { return 0, ErrUnsupported }
func (p *PTY) Write(b []byte) (int, error)     { return 0, ErrUnsupported }
func (p *PTY) Resize(int, int, int, int) error { return ErrUnsupported }
func (p *PTY) Close() error                    { return ErrUnsupported }
