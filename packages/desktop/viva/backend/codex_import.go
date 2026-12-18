package backend

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

const importOrigin = "MemoDock-Import-"

var threadUUID = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")

type codexText struct {
	role, text, stamp string
}

func importUUID() string {
	var v [16]byte
	rand.Read(v[:])
	v[6], v[8] = v[6]&15|64, v[8]&63|128
	return fmt.Sprintf("%x-%x-%x-%x-%x", v[:4], v[4:6], v[6:8], v[8:10], v[10:])
}

type transferTranscript struct {
	conv                 M
	lines                []codexText
	origin, lastQuestion string
	masked, intro        int
}

func codexTranscript(conv M, quoteIntro bool) (transferTranscript, error) {
	out := transferTranscript{conv: conv}
	var fingerprint, intro strings.Builder
	for _, msg := range maps(conv["messages"]) {
		role, text := str(msg["role"]), str(msg["content"])
		if (role != "user" && role != "assistant") || strings.TrimSpace(text) == "" {
			continue
		}
		body, n := maskSecrets(text)
		out.masked += n
		// 目标会话由用户提问开启。只有明确选择引用时，开场回复才能附在真实首问前。
		if len(out.lines) == 0 && role == "assistant" {
			if !quoteIntro {
				return transferTranscript{}, errors.New("请先确认将开场回复作为引用，或使用续聊稿")
			}
			out.intro++
			intro.WriteString("【助手开场回复 · 引用】\n> " + strings.ReplaceAll(body, "\n", "\n> ") + "\n\n")
			continue
		}
		if role == "user" {
			out.lastQuestion = body
		}
		if len(out.lines) == 0 && out.intro > 0 {
			body = intro.String() + "【用户首问】\n" + body
		}
		out.lines = append(out.lines, codexText{role, body, collectTime(msg["createdAt"])})
		fmt.Fprintf(&fingerprint, "%s:%d:%s", role, len(body), body)
	}
	if len(out.lines) == 0 {
		return transferTranscript{}, errors.New("没有可导入的用户提问，请使用续聊稿")
	}
	out.origin = importOrigin + hash(str(conv["id"]) + ":" + fingerprint.String())[:24] + "-" + fmt.Sprint(len(out.lines))
	return out, nil
}

// Codex 分别从消息项和界面事件恢复模型上下文与可见历史。临时文件只含对话正文。
func writeRollout(w io.Writer, id, origin, cwd string, lines []codexText) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	stamp := now()
	var err error
	emit := func(kind string, data M) {
		if err == nil {
			err = enc.Encode(M{"timestamp": stamp, "type": kind, "payload": data})
		}
	}
	emit("session_meta", M{"id": id, "session_id": id, "timestamp": stamp, "cwd": cwd, "originator": origin,
		"source": "cli", "cli_version": version, "history_mode": "legacy"})
	var turn string
	for _, line := range lines {
		if line.role == "user" && turn != "" {
			emit("event_msg", M{"type": "task_complete", "turn_id": turn})
		}
		stamp = pickText(line.stamp, stamp)
		block := "output_text"
		event := M{"type": "agent_message", "message": line.text}
		if line.role == "user" {
			turn, block = importUUID(), "input_text"
			emit("event_msg", M{"type": "task_started", "turn_id": turn})
			event = M{"type": "user_message", "message": line.text, "images": []string{}, "local_images": []string{}, "text_elements": []M{}}
		}
		emit("response_item", M{"type": "message", "id": importUUID(), "role": line.role, "content": []M{{"type": block, "text": line.text}}})
		emit("event_msg", event)
	}
	emit("event_msg", M{"type": "task_complete", "turn_id": turn})
	return err
}

func matchesHistory(thread M, lines []codexText, existing bool) bool {
	n := 0
	for _, turn := range maps(thread["turns"]) {
		for _, item := range maps(turn["items"]) {
			role, text := "assistant", str(item["text"])
			switch item["type"] {
			case "userMessage":
				role, text = "user", collectText(item["content"])
			case "agentMessage":
			default:
				continue
			}
			if n == len(lines) {
				return existing
			}
			if role != lines[n].role || text != lines[n].text {
				return false
			}
			n++
		}
	}
	return n == len(lines)
}

type codexRPC struct {
	in  *json.Encoder
	out *json.Decoder
	id  int
}

func (c *codexRPC) call(method string, params M) (M, error) {
	c.id++
	if err := c.in.Encode(M{"id": c.id, "method": method, "params": params}); err != nil {
		return nil, err
	}
	for {
		var response M
		if err := c.out.Decode(&response); err != nil {
			return nil, fmt.Errorf("Codex 未正常响应 %s，请核对本机版本", method)
		}
		if response["method"] != nil || integer(response["id"]) != c.id {
			continue
		}
		if response["error"] != nil {
			return nil, fmt.Errorf("Codex 无法完成 %s，请检查版本和本机工作区", method)
		}
		return obj(response["result"]), nil
	}
}

func (c *codexRPC) lookup(origin, cwd string) (string, error) {
	var found string
	args := M{"cwd": cwd, "limit": 100, "currentAccountOnly": true}
	for {
		page, err := c.call("thread/list", args)
		if err != nil {
			return "", err
		}
		for _, thread := range maps(page["data"]) {
			if thread["originator"] == origin && thread["cwd"] == cwd {
				if found != "" || !threadUUID.MatchString(str(thread["id"])) {
					return "", errors.New("导入记录不唯一，请在 Codex 项目中核对已有会话")
				}
				found = str(thread["id"])
			}
		}
		next := str(page["nextCursor"])
		if next == "" {
			return found, nil
		}
		args["cursor"] = next
	}
}

func (c *codexRPC) fork(cwd, origin string, lines []codexText) (string, error) {
	dir, err := os.MkdirTemp("", "memodock-codex-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	id := importUUID()
	path := filepath.Join(dir, "rollout-"+time.Now().Format("2006-01-02T15-04-05-")+id+".jsonl")
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	if err = errors.Join(writeRollout(f, id, origin, cwd, lines), f.Close()); err != nil {
		return "", err
	}
	result, err := c.call("thread/fork", M{"threadId": id, "path": path, "cwd": cwd, "ephemeral": false})
	if err != nil {
		return "", err
	}
	thread := obj(result["thread"])
	created := str(thread["id"])
	if !threadUUID.MatchString(created) || created == id || thread["forkedFromId"] != id || thread["cwd"] != cwd {
		return "", errors.New("Codex 未返回预期的新会话，请检查目标项目")
	}
	return created, nil
}

// 文件转换与直接导入都使用同一份正文，预审时不启动目标客户端。
func (s *service) transferSource(opts M) (transferTranscript, error) {
	conv, err := s.Conversation(str(opts["id"]))
	if err != nil {
		return transferTranscript{}, err
	}
	if conv == nil || conv["syncedAt"] != opts["syncedAt"] {
		return transferTranscript{}, errors.New("原文已变化，请刷新后重新选择")
	}
	return codexTranscript(conv, opts["quoteIntro"] == true)
}

func transferDirectory(opts M) (string, error) {
	cwd := str(opts["cwd"])
	// 归档中的工作区来自外部文本，预览时不要访问网络共享或设备路径。
	if !filepath.IsAbs(cwd) || runtime.GOOS == "windows" && len(filepath.VolumeName(cwd)) != 2 {
		return "", errors.New("请选择有效的本机项目目录")
	}
	if st, err := os.Stat(cwd); err != nil || !st.IsDir() {
		return "", errors.New("请选择有效的本机项目目录")
	}
	return cwd, nil
}

func (s *service) transferInfo(opts M) (M, error) {
	source, err := s.transferSource(M{"id": opts["id"], "syncedAt": opts["syncedAt"], "quoteIntro": true})
	if err != nil {
		return nil, err
	}
	conv, lines := source.conv, source.lines
	info := M{"codex": codexExecutable() != "", "intro": source.intro}
	cwd, _ := transferDirectory(M{"cwd": conv["workspaceCwd"]})
	info["cwd"], info["count"], info["masked"] = cwd, len(lines), source.masked
	turns, merged, users := 0, 0, 0
	for i, line := range lines {
		if line.role == "user" {
			users++
		}
		if i > 0 && line.role == lines[i-1].role {
			merged++
		} else if line.role == "user" {
			turns++
		}
	}
	// 预览与写入共用遮盖后的正文，末问尚无回复时不拼接上一轮回答。
	info["users"], info["lastUser"] = users, storeClip(source.lastQuestion, 420)
	if lines[len(lines)-1].role == "assistant" {
		info["lastReply"] = storeClip(lines[len(lines)-1].text, 420)
	}
	info["turns"], info["merged"], info["unanswered"] = turns, merged, lines[len(lines)-1].role == "user"
	return info, nil
}

func codexExecutable() string {
	if runtime.GOOS != "darwin" {
		return ""
	}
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
func (s *service) importCodex(ctx context.Context, opts M) (M, error) {
	if runtime.GOOS != "darwin" {
		return nil, errors.New("Codex 直接导入需要 macOS 断网沙箱，请改用复制续聊稿")
	}
	if !s.importMu.TryLock() {
		return nil, errors.New("正在导入另一条会话")
	}
	defer s.importMu.Unlock()
	source, err := s.transferSource(opts)
	if err != nil {
		return nil, err
	}
	conv, lines, origin := source.conv, source.lines, source.origin
	cwd, err := transferDirectory(opts)
	if err != nil {
		return nil, err
	}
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
