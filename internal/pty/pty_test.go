package pty

import (
	"strings"
	"testing"
	"time"
)

func TestOpenEcho(t *testing.T) {
	p, err := Open(Options{Command: []string{"/bin/echo", "hello-goterm"}, Cols: 80, Rows: 24})
	if err != nil {
		t.Fatalf("open: %v", err) // a healthy desktop grants ptys; a failure is a bug
	}
	defer p.Close()
	buf := make([]byte, 512)
	p.SetReadDeadline(time.Now().Add(5 * time.Second))
	n, err := p.Read(buf)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !strings.Contains(string(buf[:n]), "hello-goterm") {
		t.Fatalf("output %q misses the echo", buf[:n])
	}
}

func TestResize(t *testing.T) {
	p, err := Open(Options{Command: []string{"sleep", "5"}, Cols: 80, Rows: 24})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer p.Close()
	if err := p.Resize(100, 30, 8, 16); err != nil {
		t.Fatalf("resize: %v", err)
	}
}

func TestCloseEndsProgram(t *testing.T) {
	p, err := Open(Options{Command: []string{"sleep", "60"}, Cols: 80, Rows: 24})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	p.Close()
	select {
	case <-p.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("program outlived Close")
	}
}
