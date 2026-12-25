package backend

import (
	"os"
	"testing"
)

// Windows流水线按测试名前缀筛选，在打包程序上运行目录关联、原生索引与开场脚本检查。
func TestWindowsMultiFolder(t *testing.T) {
	if os.Getenv("MEMODOCK_TEST_APP") == "" {
		t.Skip("需要已构建的桌面程序")
	}
	t.Run("ProjectFolders", TestProjectFolders)
	t.Run("AntigravityFolders", TestProjectAntigravityFolders)
	t.Run("AntigravityStart", TestProjectAntigravityStart)
}
