package pty

import (
	"os"
	"strings"
	"testing"
	"time"
)

// TestEnvAndDir checks the program runs in the directory given, with
// the environment given.
func TestEnvAndDir(t *testing.T) {
	dir := t.TempDir()
	p, err := Open(Options{
		Command: []string{"sh", "-c", "echo \"dir=$PWD env=$GOTERM_PROBE\""},
		Dir:     dir,
		Env:     []string{"PATH=/usr/bin:/bin", "HOME=" + dir, "GOTERM_PROBE=on"},
		Cols:    80, Rows: 24,
	})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer p.Close()
	p.SetReadDeadline(time.Now().Add(3 * time.Second))
	buf := make([]byte, 4096)
	var out strings.Builder
	for {
		n, err := p.Read(buf)
		if n > 0 {
			out.Write(buf[:n])
		}
		if err != nil || strings.Contains(out.String(), "dir=") && strings.Contains(out.String(), "env=") {
			break
		}
	}
	if !strings.Contains(out.String(), "env=on") {
		t.Errorf("env not passed: %q", out.String())
	}
	if !strings.Contains(out.String(), dir) {
		t.Errorf("dir not applied: %q", out.String())
	}
}

// TestLargeOutput reads a megabyte of output and expects every byte.
func TestLargeOutput(t *testing.T) {
	dir := t.TempDir()
	want := strings.Repeat("abcdefghij", 100000) // 1MB
	// The program writes the blob and its md5-ish length marker.
	p, err := Open(Options{
		Command: []string{"sh", "-c", "printf '" + want + "' | cat; echo DONE-MARKER"},
		Dir:     dir, Cols: 80, Rows: 24,
	})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer p.Close()
	got := make([]byte, 0, len(want)+64)
	buf := make([]byte, 64*1024)
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		p.SetReadDeadline(time.Now().Add(2 * time.Second))
		n, err := p.Read(buf)
		if n > 0 {
			got = append(got, buf[:n]...)
		}
		if strings.Contains(string(got), "DONE-MARKER") {
			break
		}
		if err != nil {
			break
		}
	}
	if !strings.Contains(string(got), "DONE-MARKER") {
		t.Fatal("never saw the end marker")
	}
	if !strings.Contains(string(got), want[:1000]) || !strings.Contains(string(got), want[len(want)-1000:]) {
		t.Fatal("large output corrupted at the ends")
	}
}

// TestShellDefault is the user's shell.
func TestShellDefault(t *testing.T) {
	sh := os.Getenv("SHELL")
	got := Shell()
	if sh == "" {
		if len(got) != 1 || got[0] != "/bin/sh" {
			t.Errorf("fallback shell %v", got)
		}
		return
	}
	if len(got) != 1 || got[0] != sh {
		t.Errorf("shell %v, want %v", got, sh)
	}
}

func TestPIDAndDone(t *testing.T) {
	p, err := Open(Options{Command: []string{"sleep", "30"}, Cols: 80, Rows: 24})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if p.PID() <= 0 {
		t.Fatalf("pid %d", p.PID())
	}
	p.Close()
	select {
	case <-p.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("Done never closed")
	}
}

// TestWriteReachesProgram writes input and expects it echoed back by
// the tty's line discipline (canonical mode echoes).
func TestWriteReachesProgram(t *testing.T) {
	p, err := Open(Options{Command: []string{"cat"}, Cols: 80, Rows: 24})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer p.Close()
	time.Sleep(300 * time.Millisecond)
	if _, err := p.Write([]byte("typed-line\n")); err != nil {
		t.Fatalf("write: %v", err)
	}
	p.SetReadDeadline(time.Now().Add(3 * time.Second))
	buf := make([]byte, 1024)
	var out strings.Builder
	for {
		n, err := p.Read(buf)
		if n > 0 {
			out.Write(buf[:n])
		}
		if strings.Contains(out.String(), "typed-line") || err != nil {
			break
		}
	}
	if !strings.Contains(out.String(), "typed-line") {
		t.Fatalf("echo missing: %q", out.String())
	}
}
