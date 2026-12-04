package session

import (
	"bytes"
	"context"
	"os/exec"
	"time"
)

func RunRemote(plan Plan, timeout time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, plan.Executable, plan.Args...)
	cmd.Env = mergedEnvironment(plan.Env)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out

	err := cmd.Run()
	RemovePasswordFile(plan.PasswordFile)
	if ctx.Err() != nil {
		return out.String(), ctx.Err()
	}
	return out.String(), err
}
