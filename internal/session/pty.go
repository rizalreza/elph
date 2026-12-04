package session

import (
	"os"
	"os/exec"
	"strings"
	"sync"

	"github.com/creack/pty"
)

type Process struct {
	cmd          *exec.Cmd
	pty          *os.File
	passwordFile string
	once         sync.Once
	onExit       func(code int)
}

// Start launches the plan under a PTY. The password file stays on disk for the session's
// lifetime: ssh asks for the password only once authentication begins, which can be seconds
// after launch, so removing it early would answer a later prompt with nothing. It is removed
// when the session exits or is closed.
func Start(plan Plan, onOutput func([]byte), onExit func(code int)) (*Process, error) {
	cmd := exec.Command(plan.Executable, plan.Args...)
	cmd.Env = mergedEnvironment(plan.Env)

	f, err := pty.Start(cmd)
	if err != nil {
		RemovePasswordFile(plan.PasswordFile)
		return nil, err
	}

	p := &Process{
		cmd:          cmd,
		pty:          f,
		passwordFile: plan.PasswordFile,
		onExit:       onExit,
	}
	go p.read(onOutput)
	return p, nil
}

func (p *Process) read(onOutput func([]byte)) {
	buf := make([]byte, 32*1024)
	for {
		n, err := p.pty.Read(buf)
		if n > 0 {
			onOutput(buf[:n])
		}
		if err != nil {
			break
		}
	}
	code := 0
	if err := p.cmd.Wait(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			code = exitErr.ExitCode()
		} else {
			code = -1
		}
	}
	RemovePasswordFile(p.passwordFile)
	if p.onExit != nil {
		p.onExit(code)
	}
}

func (p *Process) Write(data []byte) error {
	_, err := p.pty.Write(data)
	return err
}

func (p *Process) Resize(cols, rows int) error {
	if cols <= 0 || rows <= 0 {
		return nil
	}
	return pty.Setsize(p.pty, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
}

// Terminate ends the session's process, closes its PTY, and removes the password file. A
// session closed by the operator therefore leaves no password on disk.
func (p *Process) Terminate() {
	p.once.Do(func() {
		if p.cmd.Process != nil {
			_ = p.cmd.Process.Signal(os.Interrupt)
			_ = p.cmd.Process.Kill()
		}
		_ = p.pty.Close()
		RemovePasswordFile(p.passwordFile)
	})
}

// mergedEnvironment overlays the plan's variables on the inherited environment, so an
// SSH_ASKPASS already exported by the operator's shell cannot override the plan.
func mergedEnvironment(extra map[string]string) []string {
	base := os.Environ()
	if len(extra) == 0 {
		return base
	}
	override := map[string]bool{}
	for key := range extra {
		override[key] = true
	}
	merged := make([]string, 0, len(base)+len(extra))
	for _, pair := range base {
		key, _, _ := strings.Cut(pair, "=")
		if !override[key] {
			merged = append(merged, pair)
		}
	}
	for key, value := range extra {
		merged = append(merged, key+"="+value)
	}
	return merged
}
