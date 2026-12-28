package backend

import (
	"context"
	"errors"
	"os"
)

func localTransferDirectory(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

// Linux只提供项目服务和检索，不对未支持的桌面客户端执行原生会话写入。
func codexAvailable() bool { return false }

func importLocalCodex(context.Context, string, transferTranscript) (M, error) {
	return nil, errors.New("Linux服务不提供桌面会话写入")
}

func sessionAppRunning(string) (bool, error) {
	return false, errors.New("Linux服务不管理桌面客户端")
}
