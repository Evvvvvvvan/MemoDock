package backend

import (
	"context"
	"os/exec"
	"syscall"
)

// cmd.exe 自行解析 /c 后的完整命令行，不能用普通参数转义二次处理脚本路径的引号。
func projectHookShell(ctx context.Context, command string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "cmd.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: "cmd.exe /d /s /c " + command}
	return cmd
}
