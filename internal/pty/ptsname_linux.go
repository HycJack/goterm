//go:build linux

package pty

import (
	"fmt"
	"syscall"
	"unsafe"
)

// ptsname is the slave's path: Linux numbers it through TIOCGPTN.
func ptsname(fd uintptr) (string, error) {
	var n uint32
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(syscall.TIOCGPTN), uintptr(unsafe.Pointer(&n)))
	if errno != 0 {
		return "", errno
	}
	return fmt.Sprintf("/dev/pts/%d", n), nil
}

// unlock lets opens of the slave through: a new pty is locked.
func unlock(fd uintptr) error {
	var zero uint32
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(syscall.TIOCSPTLCK), uintptr(unsafe.Pointer(&zero)))
	if errno != 0 {
		return errno
	}
	return nil
}
