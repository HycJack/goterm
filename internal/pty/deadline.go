//go:build !windows

package pty

import "time"

// SetReadDeadline bounds one read, so tests cannot hang on a silent
// program. The reader of a session sets none: Close unblocks it.
func (p *PTY) SetReadDeadline(t time.Time) { p.file.SetReadDeadline(t) }
