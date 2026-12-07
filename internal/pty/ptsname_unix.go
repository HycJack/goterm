//go:build darwin

package pty

import (
	"strings"
	"syscall"
	"unsafe"
)

// ptsname is the slave's path: macOS grants the slave to this user
// (TIOCPTYGRANT), unlocks it (TIOCPTYUNLK), then names it
// (TIOCPTYGNAME) — the order nsgo's own pty uses.
func ptsname(fd uintptr) (string, error) {
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(syscall.TIOCPTYGRANT), 0); errno != 0 {
		return "", errno
	}
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(syscall.TIOCPTYUNLK), 0); errno != 0 {
		return "", errno
	}
	var buf [128]byte
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(syscall.TIOCPTYGNAME), uintptr(unsafe.Pointer(&buf))); errno != 0 {
		return "", errno
	}
	return strings.SplitN(string(buf[:]), "\x00", 2)[0], nil
}

// unlock is folded into ptsname on macOS.
func unlock(fd uintptr) error { return nil }
