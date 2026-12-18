package backend

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

func localTransferDirectory(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

func codexAvailable() bool { return codexExecutable() != "" }

func codexExecutable() string {
	for _, app := range []string{"ChatGPT.app", "Codex.app"} {
		for _, file := range []string{"codex-cli/CodexCLI.app/Contents/MacOS/codex", "codex"} {
			path := filepath.Join("/Applications", app, "Contents/Resources", file)
			if st, e := os.Stat(path); e == nil && st.Mode().IsRegular() && st.Mode()&0111 != 0 {
				return path
			}
		}
	}
	return ""
}

// 仅从已安装的桌面应用启动本地协议进程。禁止联网，不发送新回合，也不直接写客户端的会话库。
func importLocalCodex(ctx context.Context, cwd string, source transferTranscript) (M, error) {
	conv, lines, origin := source.conv, source.lines, source.origin
	cli := codexExecutable()
	if cli == "" {
		return nil, errors.New("未找到本机 Codex 桌面应用，可改用复制续聊稿")
	}
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/sandbox-exec", "-p", "(version 1)(allow default)(deny network*)", cli,
		"app-server", "--stdio", "--disable", "plugins", "-c", "analytics.enabled=false", "-c", "check_for_update_on_startup=false", "-c", "mcp_servers={}")
	cmd.Dir = cwd
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	// 子进程持有管道时也能响应超时和应用退出。
	closePipes := func() {
		in.Close()
		out.Close()
	}
	stop := context.AfterFunc(ctx, closePipes)
	defer func() {
		stop()
		closePipes()
		cmd.Wait()
	}()
	c := codexRPC{in: json.NewEncoder(in), out: json.NewDecoder(out)}
	if _, err = c.call("initialize", M{"clientInfo": M{"name": "memodock", "version": version}, "capabilities": M{"experimentalApi": true}}); err != nil {
		return nil, err
	}
	if err = c.in.Encode(M{"method": "initialized"}); err != nil {
		return nil, err
	}
	id, err := c.lookup(origin, cwd)
	if err != nil {
		return nil, err
	}
	existing := id != ""
	if !existing {
		id, err = c.fork(cwd, origin, lines)
		if err != nil {
			return nil, err
		}
	}
	read, err := c.call("thread/read", M{"threadId": id, "includeTurns": true})
	thread := obj(read["thread"])
	if err != nil || !threadUUID.MatchString(id) || thread["id"] != id || thread["cwd"] != cwd || thread["originator"] != origin || !matchesHistory(thread, lines, existing) {
		return nil, errors.New("Codex 历史回读不完整，请先查看目标项目，不要重复导入")
	}
	if !existing {
		label, _ := maskSecrets(str(conv["title"]))
		label = collectTitle(label, filepath.Base(cwd))
		if len(label) >= 36 && threadUUID.MatchString(label[:36]) {
			label = filepath.Base(cwd)
		}
		_, err = c.call("thread/name/set", M{"threadId": id, "name": "接力 · " + platformName(str(conv["platform"])) + " · " + storeClip(label, 46)})
	}
	return M{"id": id, "count": len(lines), "masked": source.masked, "existing": existing, "named": err == nil}, nil
}
