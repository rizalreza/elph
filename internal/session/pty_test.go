package session_test

import (
	"bytes"
	"os"
	"testing"
	"time"

	"elph/internal/session"
)

func TestPTYRoundTrip(t *testing.T) {
	plan := session.Plan{
		Executable: "/bin/sh",
		Args:       []string{"-c", `printf 'ready\n'; read line; printf 'got:%s\n' "$line"`},
		Env:        map[string]string{},
	}

	var output bytes.Buffer
	exited := make(chan int, 1)
	proc, err := session.Start(plan, func(data []byte) {
		output.Write(data)
	}, func(code int) {
		exited <- code
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	defer proc.Terminate()

	deadline := time.Now().Add(5 * time.Second)
	for !bytes.Contains(output.Bytes(), []byte("ready")) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !bytes.Contains(output.Bytes(), []byte("ready")) {
		t.Fatalf("the process did not write to the PTY: %q", output.String())
	}

	if err := proc.Write([]byte("hello\n")); err != nil {
		t.Fatalf("write: %v", err)
	}
	for !bytes.Contains(output.Bytes(), []byte("got:hello")) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !bytes.Contains(output.Bytes(), []byte("got:hello")) {
		t.Fatalf("terminal input did not reach the process: %q", output.String())
	}

	select {
	case code := <-exited:
		if code != 0 {
			t.Fatalf("exit code should be 0, got %d", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("the exit callback never ran")
	}
}

func TestPasswordFileLifecycle(t *testing.T) {
	dir := t.TempDir()
	path, err := session.WritePasswordFile(dir, "pw")
	if err != nil {
		t.Fatal(err)
	}
	plan := session.Plan{
		Executable:   "/bin/sh",
		Args:         []string{"-c", "sleep 1"},
		Env:          map[string]string{session.AskpassFileKey: path},
		PasswordFile: path,
	}
	proc, err := session.Start(plan, func([]byte) {}, nil)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the password file should still exist while the session runs: %v", err)
	}
	proc.Terminate()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("closing a session should remove its password file")
	}
}

func TestClearPasswordFiles(t *testing.T) {
	dir := t.TempDir()
	stale, err := session.WritePasswordFile(dir, "stale")
	if err != nil {
		t.Fatal(err)
	}
	other := dir + "/notes.txt"
	if err := os.WriteFile(other, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := session.ClearPasswordFiles(dir); err != nil {
		t.Fatalf("clear: %v", err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("the stale password file should be gone")
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatalf("unrelated files should be kept: %v", err)
	}
	if err := session.ClearPasswordFiles(dir + "/missing"); err != nil {
		t.Fatalf("a missing directory should not be an error: %v", err)
	}
}

func TestIsAskpass(t *testing.T) {
	t.Setenv(session.AskpassFileKey, "/tmp/x")
	if !session.IsAskpass() {
		t.Fatalf("the handoff variable should mark this process as the helper")
	}
	t.Setenv(session.AskpassFileKey, "")
	if session.IsAskpass() {
		t.Fatalf("an empty handoff variable should not mark the process as the helper")
	}
}

func TestPTYResize(t *testing.T) {
	plan := session.Plan{
		Executable: "/bin/sh",
		Args:       []string{"-c", "sleep 2"},
		Env:        map[string]string{},
	}
	proc, err := session.Start(plan, func([]byte) {}, nil)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	defer proc.Terminate()
	if err := proc.Resize(120, 40); err != nil {
		t.Fatalf("resize: %v", err)
	}
	if err := proc.Resize(0, 0); err != nil {
		t.Fatalf("a zero-size resize should be a no-op, got %v", err)
	}
}
