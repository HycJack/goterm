//go:build !windows

package pty

import (
	"os"
	"os/exec"
	"syscall"
	"time"
	"unsafe"
)

// Open runs a program on a new pseudo-terminal and returns it. The
// program starts in its own session, with the slave as its controlling
// terminal, at the size the options name.
func Open(o Options) (*PTY, error) {
	if o.Cols <= 0 {
		o.Cols = 80
	}
	if o.Rows <= 0 {
		o.Rows = 24
	}
	argv := o.Command
	if len(argv) == 0 {
		argv = Shell()
	}
	env := o.Env
	if len(env) == 0 {
		env = environ()
	}

	ptmx, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_CLOEXEC|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, err
	}
	slavePath, err := ptsname(ptmx.Fd())
	if err == nil {
		err = unlock(ptmx.Fd())
	}
	if err != nil {
		ptmx.Close()
		return nil, err
	}
	slave, err := os.OpenFile(slavePath, os.O_RDWR, 0)
	if err != nil {
		ptmx.Close()
		return nil, err
	}

	p := &PTY{file: ptmx, done: make(chan struct{})}
	if err := p.resize(uintptr(slave.Fd()), o.Cols, o.Rows, o.CellW, o.CellH); err != nil {
		ptmx.Close()
		slave.Close()
		return nil, err
	}

	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = o.Dir
	cmd.Env = env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setsid:  true, // a session of its own: closing the master hangs it up
		Setctty: true,
		// Stdin is the slave, so the child's fd 0 is it: Ctty counts in
		// the child, not here.
		Ctty: 0,
	}
	if err := cmd.Start(); err != nil {
		ptmx.Close()
		slave.Close()
		return nil, err
	}
	slave.Close() // the child holds the slave now
	p.cmd, p.pid = cmd, cmd.Process.Pid

	go func() {
		cmd.Wait()
		close(p.done)
	}()
	return p, nil
}

func (p *PTY) Read(b []byte) (int, error)  { return p.file.Read(b) }
func (p *PTY) Write(b []byte) (int, error) { return p.file.Write(b) }

// Resize tells the kernel the grid's new size, which sends SIGWINCH to
// the program's process group.
func (p *PTY) Resize(cols, rows, cellW, cellH int) error {
	return p.resize(uintptr(p.file.Fd()), cols, rows, cellW, cellH)
}

// Close hangs the session up and escalates: the master's close makes the
// kernel SIGHUP the program's process group; a leader that ignored it
// gets SIGTERM after 250ms and SIGKILL after another. It returns at once;
// Done reports the end.
func (p *PTY) Close() error {
	err := p.file.Close()
	pid := p.pid
	go func() {
		for _, sig := range []syscall.Signal{syscall.SIGHUP, syscall.SIGTERM, syscall.SIGKILL} {
			if syscall.Kill(-pid, sig) != nil {
				return // the session is gone
			}
			select {
			case <-p.done:
				return
			case <-time.After(250 * time.Millisecond):
			}
		}
	}()
	return err
}

type winsize struct {
	rows, cols, x, y uint16
}

func (p *PTY) resize(fd uintptr, cols, rows, cellW, cellH int) error {
	ws := winsize{rows: uint16(rows), cols: uint16(cols), x: uint16(cellW), y: uint16(cellH)}
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, syscall.TIOCSWINSZ, uintptr(unsafe.Pointer(&ws)))
	if errno != 0 {
		return errno
	}
	return nil
}

func environ() []string {
	env := os.Environ()
	return append(env,
		"TERM=xterm-256color",
		"COLORTERM=truecolor",
		"TERM_PROGRAM=goterm",
	)
}
