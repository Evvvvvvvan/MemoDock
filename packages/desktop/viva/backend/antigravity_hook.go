package backend

import (
	_ "embed"
	"errors"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

//go:embed antigravity.cjs
var antigravityScript string

// 桌面端仅生成用户选定的脚本和配置片段，不读写客户端已有的 hooks.json。
func (s *service) antigravityHook(project, expected, path, node string) (M, error) {
	folders, err := loadProjectFolders(s.Store)
	if err != nil {
		return nil, err
	}
	if folders.root(project) != project || folders.scope(project) != expected {
		return nil, errFolderConflict
	}
	if node == "" {
		node, err = exec.LookPath("node")
		if err != nil {
			return M{"pickNode": true}, nil
		}
	}
	if !filepath.IsAbs(node) || !collectRegular(node) || !filepath.IsAbs(s.exe) || !filepath.IsAbs(s.Dir) {
		return nil, errors.New("请指定Node.js可执行文件的完整路径")
	}
	if !filepath.IsAbs(path) || filepath.Ext(path) != ".cjs" || strings.ContainsAny(path+node, "\r\n\x00") {
		return nil, errors.New("请将脚本保存为.cjs文件")
	}
	quote := func(value string) string { return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'" }
	command := quote(node) + " " + quote(path)
	if runtime.GOOS == "windows" {
		if strings.ContainsAny(path+node, "\"%!") {
			return nil, errors.New("Windows脚本和Node.js路径不能包含双引号、百分号或感叹号")
		}
		command = `""` + node + `" "` + path + `""`
	}
	id := StableID("project", project)
	binding := M{"exe": s.exe, "dir": s.Dir, "folders": folders.members(project), "header": promptHeader + id}
	script := "'use strict';\nconst binding = " + jsonText(binding) + ";\n" + antigravityScript
	config := M{"memodock-" + id: M{"SessionStart": []M{{"type": "command", "command": command, "timeout": 10}}}}
	return M{"script": script, "config": formatted(config)}, nil
}
