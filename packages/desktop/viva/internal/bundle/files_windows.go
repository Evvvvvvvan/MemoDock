//go:build memodock_bundle

package bundle

import (
	"embed"
	"path/filepath"
)

const Embedded = true

// 发行程序只读取编译时打包的资源，单文件启动时无需解压，也不受同目录文件影响。
//
//go:embed Resources/assets Resources/icon.png Resources/licenses
var resources embed.FS

func ReadFile(path string) ([]byte, error) {
	return resources.ReadFile(filepath.ToSlash(path))
}
