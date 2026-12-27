package backend

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

var LocalAgents = []string{"antigravity", "codex", "claude_code", "gemini_cli", "cursor", "opencode", "deepseek_harness", "workbuddy", "zcode", "qwen_work", "hermes", "pi", "omp", "trae_cn", "grok_bot"}

func IsLocalAgent(id string) bool { return slices.Contains(LocalAgents, id) }

// Windows 的 file URI 在盘符前带斜线。只转换路径分隔符，保留原始目录段供附件校验。
func collectFilePath(path string) string {
	if runtime.GOOS == "windows" && strings.HasPrefix(path, "/") && len(filepath.VolumeName(path[1:])) == 2 {
		path = path[1:]
	}
	return filepath.FromSlash(path)
}

func customCodexHome() string {
	if runtime.GOOS == "windows" {
		return os.Getenv("CODEX_HOME")
	}
	return ""
}

func collectRoots() (map[string][]string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	cursor, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	codex := filepath.Join(home, ".codex/sessions")
	archived := filepath.Join(home, ".codex/archived_sessions")
	if custom := customCodexHome(); custom != "" {
		// 直导和同步使用同一份本机会话。自定义目录不可用时，不能退回其他用户配置。
		codex = filepath.Join(custom, "sessions")
		archived = filepath.Join(custom, "archived_sessions")
		if !localTransferDirectory(archived) {
			archived = ""
		}
		if !localTransferDirectory(codex) {
			codex = ""
		}
	}
	pi, _ := piDirectory(home)
	omp, _ := piSessionDirectory(home, "omp")
	// 第一个目录是唯一的收录来源，其余路径只用来判断是否装过客户端。
	trae := []string{
		filepath.Join(home, ".trae-cn", "memodock"),
		filepath.Join(home, ".trae-cn"),
		filepath.Join(cursor, "Trae CN", "ModularData", "ai-agent", "database.db"),
		filepath.Join(cursor, "TRAE SOLO CN", "ModularData", "ai-agent", "database.db"),
	}
	if runtime.GOOS == "darwin" {
		trae = append(trae, "/Applications/Trae CN.app", filepath.Join(home, "Applications", "Trae CN.app"))
	} else if local := os.Getenv("LOCALAPPDATA"); runtime.GOOS == "windows" && local != "" {
		trae = append(trae, filepath.Join(local, "Programs", "Trae CN", "Trae CN.exe"))
	}
	return map[string][]string{
		"antigravity": {filepath.Join(home, ".gemini/antigravity/brain"), filepath.Join(home, ".gemini/antigravity-cli/brain"), filepath.Join(home, ".gemini/antigravity-ide/brain")},
		"codex":       {codex, archived},

		"claude_code":      {filepath.Join(home, ".claude/projects")},
		"gemini_cli":       {filepath.Join(home, ".gemini/tmp")},
		"cursor":           {filepath.Join(cursor, "Cursor/User/workspaceStorage")},
		"opencode":         {filepath.Join(home, ".local/share/opencode/storage")},
		"deepseek_harness": {filepath.Join(home, ".dsh/sessions")},
		"workbuddy":        {filepath.Join(home, ".workbuddy/projects")},
		"zcode":            {filepath.Join(home, ".zcode/cli/db/db.sqlite")},
		"qwen_work":        {filepath.Join(home, ".qwenworkcn"), filepath.Join(home, ".qwen")},
		"hermes":           {hermesDatabase(home)},
		"pi":               {pi},
		"omp":              {omp},
		"trae_cn":          trae,
		"grok_bot":         {filepath.Join(home, ".grokbot/exports")},
	}, nil
}
func collectRegular(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.Mode().IsRegular()
}
func collectFiles(agent string, roots []string) ([]string, error) {
	var paths []string
	add := func(path string) {
		if collectRegular(path) {
			paths = append(paths, path)
		}
	}
	root := roots[0]
	if root == "" && agent != "codex" {
		return nil, nil
	}
	switch agent {
	case "trae_cn":
		// 仅采集专用交接目录，不尝试读取客户端受保护的会话库。
		return traeFiles(root)
	case "zcode", "hermes":
		add(root)
		return paths, nil
	case "antigravity", "cursor":
		visit := func(folder string) {
			if agent == "cursor" {
				add(filepath.Join(folder, "state.vscdb"))
				return
			}
			logs := filepath.Join(folder, ".system_generated/logs")
			compact := filepath.Join(logs, "transcript.jsonl")
			if collectRegular(compact) {
				add(compact)
			} else {
				add(filepath.Join(logs, "transcript_full.jsonl"))
			}
		}
		for _, root := range roots {
			visit(root)
			items, err := os.ReadDir(root)
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return nil, err
			}
			for _, entry := range items {
				if entry.IsDir() && (agent == "cursor" || !strings.HasPrefix(entry.Name(), ".")) {
					visit(filepath.Join(root, entry.Name()))
				}
			}
			if agent == "cursor" {
				visit(filepath.Join(filepath.Dir(root), "globalStorage"))
			}
		}
		return paths, nil
	}
	depth := 4
	switch agent {
	case "codex":
		depth = 5
	case "claude_code", "grok_bot":
		depth = 3
	}
	for _, dir := range roots {
		if dir == "" {
			continue
		}
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					return nil
				}
				return err
			}
			if path == dir {
				return nil
			}
			base := d.Name()
			if d.IsDir() {
				if base == ".git" || base == "node_modules" || strings.Count(path[len(dir):], string(filepath.Separator)) > depth {
					return fs.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() {
				return nil
			}
			accept := false
			switch agent {
			case "codex":
				accept = strings.HasSuffix(base, ".jsonl") || strings.HasSuffix(base, ".jsonl.zst")
			case "pi", "omp":
				accept = strings.HasSuffix(base, ".jsonl") && base != "changes.jsonl"
				if agent == "omp" && strings.HasSuffix(base, ".jsonl.gz") && base != "changes.jsonl.gz" {
					accept = !collectRegular(strings.TrimSuffix(path, ".gz"))
				}
			case "claude_code", "workbuddy":
				accept = strings.HasSuffix(base, ".jsonl") && !strings.HasPrefix(base, "agent-")
			case "gemini_cli":
				accept = strings.HasPrefix(base, "session-") && strings.HasSuffix(base, ".json")
			case "opencode":
				accept = strings.Contains(filepath.ToSlash(path), "/session/") && strings.HasSuffix(base, ".json")
			case "deepseek_harness":
				accept = dshSession.MatchString(base)
			case "grok_bot":
				accept = strings.HasSuffix(base, ".json")
			case "qwen_work":
				base = strings.ToLower(base)
				switch base {
				case "settings.json", "config.json", "auth.json", "credentials.json", "package.json", "mcp.json":
					return nil
				}
				accept = !strings.HasPrefix(base, "agent-") && (strings.HasSuffix(base, ".jsonl") || strings.HasSuffix(base, ".json"))
			}
			if accept {
				paths = append(paths, path)
			}
			return nil
		})
		if err != nil {
			return paths, err
		}
	}
	return paths, nil
}

func databaseAgent(agent string) bool {
	return agent == "cursor" || agent == "zcode" || agent == "hermes"
}

func collectStat(agent, path string) (fs.FileInfo, float64, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, 0, err
	}
	modified := st.ModTime()
	var other string
	switch agent {
	case "antigravity":
		other = filepath.Join(filepath.Dir(path), "transcript_full.jsonl")
	case "cursor", "zcode", "hermes":
		source, err := filepath.EvalSymlinks(path)
		if err != nil {
			return nil, 0, err
		}
		other = source + "-wal"
	}
	if other != "" {
		if info, e := os.Stat(other); e == nil && info.ModTime().After(modified) {
			modified = info.ModTime()
		}
	}
	return st, float64(modified.UnixNano()) / 1e6, nil
}
func (s *Store) Detect() ([]M, error) {
	roots, err := collectRoots()
	if err != nil {
		return nil, err
	}
	config := obj(s.Config()["enabledAgents"])
	counts, err := s.Query("SELECT platform,COUNT(*) AS n FROM conversations GROUP BY platform")
	if err != nil {
		return nil, err
	}
	synced := map[string]int{}
	for _, row := range counts {
		synced[str(row["platform"])] = integer(row["n"])
	}
	rows := []M{}
	buf := make([]byte, 65536)
	for _, id := range LocalAgents {
		dirs := roots[id]
		root := dirs[0]
		exists := false
		for _, dir := range dirs {
			if dir == "" {
				continue
			}
			if _, e := os.Stat(dir); e == nil {
				if id != "trae_cn" {
					root = dir
				}
				exists = true
				break
			}
		}
		if (id == "pi" || id == "omp") && !exists {
			if home, e := os.UserHomeDir(); e == nil {
				exists = piInstalled(home, id)
			}
		}
		files, scanErr := collectFiles(id, dirs)
		db := databaseAgent(id)
		count := 0
		if db {
			count = synced[id]
		}
		for _, file := range files {
			info, mtime, e := collectStat(id, file)
			if e != nil || info.Size() == 0 {
				continue
			}
			record, e := s.SourceRecord(file)
			if e != nil {
				return nil, e
			}
			if record != nil && math.Abs(num(record["mtimeMs"])-mtime) < 1 {
				if !db && record["status"] != "empty" && record["status"] != mediaEmpty {
					count++
				}
				continue
			}
			if id == "antigravity" {
				f, e := os.Open(file)
				if e != nil {
					continue
				}
				n, e := f.Read(buf)
				f.Close()
				if (e != nil && e != io.EOF) || !bytes.Contains(buf[:n], []byte("USER_EXPLICIT")) {
					continue
				}
			}
			count++
		}
		row := M{"agent": id, "name": platformName(id), "rootPath": root, "exists": exists || len(files) > 0, "enabled": config[id] != false, "detectedFiles": len(files), "estimatedSessions": count, "syncedConversations": synced[id]}
		if err := s.sourceReport(row); err != nil {
			return nil, err
		}
		if scanErr != nil {
			row["error"] = scanErr.Error()
		}
		rows = append(rows, row)
	}
	return rows, nil
}
func (s *Store) Sync(agent string, config M) (M, error) {
	return s.syncSources(agent, config, false)
}

func (s *Store) syncSources(agent string, config M, rescan bool) (M, error) {
	if agent != "" && !IsLocalAgent(agent) {
		return nil, errors.New("未知的本地来源")
	}
	roots, err := collectRoots()
	if err != nil {
		return nil, err
	}
	enabled := obj(config["enabledAgents"])
	started := now()
	results := []M{}
	total := 0
	for _, id := range LocalAgents {
		item := M{"agent": id, "scannedFiles": 0, "synced": 0, "skippedUnchanged": 0, "errors": []string{}}
		results = append(results, item)
		if agent != "" && agent != id || agent == "" && enabled[id] == false {
			continue
		}
		files, scanErr := collectFiles(id, roots[id])
		if err = s.PrepareSourceCheck(id); err != nil {
			return nil, err
		}
		scan, err := s.startScan(id, files, rescan)
		if err != nil {
			return nil, err
		}
		synced, skipped, gaps := 0, 0, 0
		problems := []string{}
		if scanErr != nil {
			problems = append(problems, scanErr.Error())
		}
		var folderUpdates map[string]bool
		if id == "antigravity" && len(files) > 0 {
			if err := scan.antigravityIndex(roots[id]); err != nil {
				problems = append(problems, "Antigravity index: "+err.Error())
			}
			if folderUpdates, err = s.refreshWorkspaces(scan.workspaces); err != nil {
				return nil, err
			}
		}
		var groups map[string][]string
		if id == "codex" {
			if err := scan.codexIndex(roots[id], files); err != nil {
				problems = append(problems, "Codex index: "+err.Error())
			}
			groups = codexGroups(files)
		}
		consumed := map[string]bool{}
		for _, path := range files {
			if consumed[path] {
				continue
			}
			if group := groups[path]; group != nil {
				n, skip, e := s.codexGroup(group, scan)
				for _, part := range group {
					consumed[part] = true
					if e != nil {
						scan.skip(part, "unreadable")
					}
				}
				if e != nil {
					problems = append(problems, filepath.Base(path)+": "+e.Error())
					if errors.Is(e, errLogGap) {
						gaps++
					}
				}
				synced += n
				skipped += skip
				continue
			}
			count, skip, gap, e := s.collectOne(id, path, agent != "", scan)
			if folderUpdates[path] {
				count, skip = max(count, 1), false
			}
			synced += count
			if skip {
				skipped++
			}
			if gap {
				gaps++
			}
			if e != nil {
				if !gap || scan.next[path] == nil {
					scan.skip(path, "unreadable")
				}
				problems = append(problems, filepath.Base(path)+": "+e.Error())
			}
		}
		total += synced
		item["scannedFiles"], item["synced"], item["skippedUnchanged"], item["errors"] = len(files), synced, skipped, problems
		if err = scan.save(s, item, gaps); err != nil {
			return nil, err
		}
	}
	return M{"startedAt": started, "finishedAt": now(), "results": results, "totalSynced": total}, nil
}

func (s *Store) collectOne(agent, path string, retry bool, scan *sourceScan) (int, bool, bool, error) {
	info, mtime, err := collectStat(agent, path)
	if err != nil {
		return 0, false, false, err
	}
	cached, err := s.SourceRecord(path)
	if err != nil {
		return 0, false, false, err
	}
	prev := cached["mtimeMs"]
	archived := func() (any, error) {
		row, e := s.One("SELECT source_mtime_ms FROM conversations WHERE source_path=? LIMIT 1", path)
		return row["source_mtime_ms"], e
	}
	if prev == nil {
		prev, err = archived()
		if err != nil {
			return 0, false, false, err
		}
	}
	same := prev != nil && math.Abs(num(prev)-mtime) < 1
	// 数据库可以在同一毫秒内连续提交仅归档状态不同的事务，不能丢掉WAL的亚毫秒变化。
	if databaseAgent(agent) {
		same = prev != nil && num(prev) == mtime
		// 另一个硬链接名下的WAL提交不会改变当前路径的修改时间。
		if same {
			linked, e := sourceHasLinks(path, info)
			if e != nil {
				return 0, false, false, e
			}
			same = !linked
		}
	}
	// 同一路径在归档、取消归档后可能复用旧时间戳，已离开上轮清单的文件必须重读。
	verifyCached := same && scan.needsRead(path) && !scan.rescan && (cached["status"] == "synced" || cached["status"] == mediaSynced)
	if scan.needsRead(path) && (scan.rescan || cached["status"] != "recheck") {
		same = false
	}
	partial := cached["status"] == "partial"
	recheck := same && cached["status"] == "recheck"
	media := collectsMedia(agent)
	backfill := same && media && (cached["status"] == "synced" || cached["status"] == nil || recheck)
	// 曾按旧表结构扫描过的ZCode库即使未改动，也需要重新识别一次。
	checkEmpty := same && (media || agent == "zcode") && cached["status"] == "empty"
	if same && !recheck && !backfill && !checkEmpty && !(partial && retry) {
		if partial {
			return 0, true, true, errors.New("日志仍有疑似缺口，可单独重试")
		}
		return 0, true, false, nil
	}
	if backfill && !recheck {
		// 已删除的会话、旧分卷及子任务不再对应活动归档，无需重解码其中的历史图片。
		if old, e := archived(); e != nil {
			return 0, false, false, e
		} else if old == nil {
			return 0, true, false, s.SetSourceScanMtime(path, mtime, mediaSynced)
		}
	}
	var inputs []M
	if databaseAgent(agent) {
		inputs, err = collectDatabase(agent, path, mtime)
	} else {
		input := &collectChat{path: path, id: strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)), agent: agent}
		if agent == "codex" {
			file, e := os.Open(path)
			if e != nil {
				return 0, false, false, e
			}
			defer file.Close()
			reader, header := newCodexScanner(codexReader(file, info.Size()))
			// 子任务会继承主线程的 session_id 和输入历史，不能用它覆盖主对话或重复收图。
			meta := obj(header["payload"])
			if obj(meta["source"])["subagent"] != nil && str(meta["session_id"]) != "" && str(meta["id"]) != str(meta["session_id"]) {
				if scan != nil {
					scan.skip(path, "subagent")
				}
				return 0, false, false, s.SetSourceScanMtime(path, mtime, mediaEmpty)
			}
			_, err = input.readCodex(reader)
		} else {
			var data []byte
			if agent == "omp" && strings.HasSuffix(path, ".jsonl.gz") {
				data, err = readOmpArchive(path)
			} else {
				data, err = os.ReadFile(path)
			}
			if err == nil && agent == "antigravity" && (checkEmpty || backfill) && !recheck {
				// 历史工具日志体积大。两个版本都没有用户媒体时，无需再解析所有模型回复。
				if ok, e := hasAgentMedia(path, data); e != nil {
					return 0, false, false, e
				} else if !ok {
					status := mediaSynced
					if checkEmpty {
						status = mediaEmpty
					}
					return 0, true, false, s.SetSourceScanMtime(path, mtime, status)
				}
			}
			if err == nil {
				err = input.parse(data)
				if agent == "antigravity" && scan != nil {
					key := agConversationDir(path)
					if folders, ok := scan.workspaces[key]; ok {
						input.setWorkspaces(folders)
					}
				}
			}
		}
		if err == nil && len(input.messages) > 0 {
			inputs = []M{input.record(info, mtime)}
		}
	}
	dbGap := agent == "zcode" && errors.Is(err, errLogGap)
	if err != nil && !dbGap {
		return 0, false, errors.Is(err, errLogGap), err
	}
	if agent == "deepseek_harness" {
		if end, after, e := collectStat(agent, path); e != nil || after != mtime || end.Size() != info.Size() {
			return 0, false, false, errors.New("DSH 日志在读取时发生变化，将在下次同步时重试")
		}
	}
	status := "empty"
	if agent == "zcode" {
		status = "empty-zcode-v2"
	}
	if media {
		status = mediaEmpty
	}
	if len(inputs) == 0 && prev != nil && cached["status"] != "empty" && cached["status"] != mediaEmpty {
		old, e := archived()
		if e != nil {
			return 0, false, false, e
		}
		if old != nil {
			return 0, false, true, errors.New("文件暂时无法还原会话，已保留原归档")
		}
	}
	count := 0
	for _, input := range inputs {
		status = "synced"
		if media {
			status = mediaSynced
		}
		bad := input["parseHadBadLines"] == true
		if recheck && !databaseAgent(agent) {
			if dirs := texts(input["workspaceFolders"]); agent == "antigravity" && len(dirs) > 0 {
				id := StableID(agent, str(input["externalId"]))
				err = s.Transaction(func(tx *Store) error {
					row, err := tx.One("SELECT workspace_cwd FROM conversations WHERE id=? AND source_path=?", id, path)
					if err != nil || row == nil || len(dirs) == 1 && row["workspace_cwd"] != "" {
						return err
					}
					count = 1
					return tx.saveWorkspaces(id, dirs)
				})
			} else if cwd := str(input["workspaceCwd"]); cwd != "" {
				count, err = s.FillSourceWorkspace(agent, path, cwd)
			}
		}
		if err == nil && backfill {
			var n int
			n, err = s.backfillMedia(input)
			count = max(count, n)
		} else if !recheck && !(same && partial && bad) {
			// 旧缓存已经成功处理过但本机已删除的对话只计入识别数，显式重扫才允许补录。
			if verifyCached {
				existing, e := s.One("SELECT 1 FROM conversations WHERE id=?", StableID(agent, str(input["externalId"])))
				if e != nil {
					return count, false, bad, e
				}
				if existing == nil {
					continue
				}
			}
			if scan != nil && scan.rescan {
				input["preserveSourceTitle"] = true
			}
			if databaseAgent(agent) || verifyCached || scan != nil && scan.rescan {
				sameHistory, checkErr := s.sameSourceHistory(input)
				if checkErr != nil {
					return count, false, bad, checkErr
				}
				if sameHistory {
					continue
				}
			}
			_, err = s.Upsert(input)
			if err == nil {
				count++
			}
		}
		if err != nil {
			return count, false, bad, err
		}
		if bad {
			status = "partial"
		}
	}
	if dbGap {
		status = "partial"
	}
	if scan != nil {
		scan.record(path, inputs)
	}
	if err = s.SetSourceScanMtime(path, mtime, status); err != nil {
		return count, false, false, err
	}
	if status == "partial" {
		return count, false, true, fmt.Errorf("%w，已保留可读取内容", errLogGap)
	}
	return count, false, false, nil
}
