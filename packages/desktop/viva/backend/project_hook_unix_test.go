//go:build !windows

package backend

import (
	"context"
	"os/exec"
)

func projectHookShell(ctx context.Context, command string) *exec.Cmd {
	return exec.CommandContext(ctx, "/bin/sh", "-c", command)
}
