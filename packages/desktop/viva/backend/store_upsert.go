package backend

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	gomaps "maps"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var storeExtensions = map[string]string{
	"image/png": "png", "image/jpeg": "jpg", "image/jpg": "jpg", "image/webp": "webp", "image/gif": "gif",
	"image/svg+xml": "svg", "image/avif": "avif", "application/pdf": "pdf", "text/plain": "txt", "text/markdown": "md",
}

var safeStoreExt = regexp.MustCompile(`^[a-z0-9]{1,10}$`)

func storeFirst(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// 只有从本地归档读回的记录允许复用文件路径，外部输入不能伪造内部保留标记。
type savedAttachment struct{ row M }

func mergeStorePair(old, next M, webDigests map[string]string) M {
	item := gomaps.Clone(next)
	item["thinking"] = storeFirst(str(next["thinking"]), str(old["thinking"]))
	if webDigests != nil {
		item["createdAt"] = storeFirst(str(next["createdAt"]), str(old["createdAt"]))
	}
	previous, files := maps(old["attachments"]), maps(next["attachments"])
	if len(previous) > 0 && (webDigests != nil || len(files) == 0) {
		item["attachments"], _ = mergeStoreFiles(previous, files, webDigests)
	}
	return item
}

func webImages(files []M) []M {
	var images []M
	for _, f := range files {
		if strings.HasPrefix(str(f["mimeType"]), "image/") || strings.HasPrefix(str(f["dataUrl"]), "data:image/") ||
			str(f["sourceUrl"]) != "" && strings.HasPrefix(importMime(nil, str(f["filename"]), ""), "image/") {
			images = append(images, f)
		}
	}
	return images
}

// 网页可能分批加载或重排附件。只复用同一来源的原件，没有来源时才核对文件名。
func mergeStoreFiles(previous, files []M, digests map[string]string) ([]M, bool) {
	merged := make([]M, 0, len(files)+len(previous))
	used := make([]bool, len(previous))
	for _, f := range files {
		source := str(f["sourceUrl"])
		digest := ""
		if raw := str(f["dataUrl"]); strings.HasPrefix(raw, "data:image/") {
			var ok bool
			if digest, ok = digests[raw]; !ok {
				var err error
				_, _, digest, err = storeDataURL(raw)
				if err != nil {
					// 非法原件交由入库流程报错，不能复用旧引用。
					return files, false
				}
				digests[raw] = digest
			}
		}
		for i, prev := range previous {
			if used[i] {
				continue
			}
			same := source != "" && source == prev["sourceUrl"]
			if digest != "" && str(prev["localPath"]) != "" {
				same = digest == prev["sha256"]
			} else if source == "" && str(prev["sourceUrl"]) == "" {
				// 无链接且有两份文件内容时由入库摘要判重，不能仅凭同名淘汰另一份。
				same = prev["filename"] == f["filename"] && !(truth(f["dataUrl"]) && truth(prev["localPath"]))
			}
			if same {
				used[i] = true
				f = gomaps.Clone(f)
				f["saved"] = savedAttachment{prev}
				break
			}
		}
		merged = append(merged, f)
	}
	for i, file := range previous {
		if !used[i] {
			merged = append(merged, M{"filename": file["filename"], "mimeType": file["mimeType"], "sourceUrl": file["sourceUrl"], "saved": savedAttachment{file}})
		}
	}
	// 重排和分批加载时，较少的一组能逐张匹配。两边各有不同图片时不能沿用旧回答。
	return merged, len(merged) == max(len(files), len(previous))
}

type agentMessageKey struct{ id, role, time string }

func agentKey(m M) agentMessageKey {
	return agentMessageKey{str(m["externalId"]), str(m["role"]), str(m["createdAt"])}
}

// 无时间戳的日志首次写入时使用会话时间。仅在新旧两端都能唯一对应原文时复用该时间。
func restoreAgentTimes(old, next []M) {
	type anchor struct{ id, role, content string }
	key := func(msg M) anchor {
		return anchor{str(msg["externalId"]), str(msg["role"]), str(msg["content"])}
	}
	missing := map[anchor]int{}
	for i, msg := range next {
		if str(msg["createdAt"]) != "" || str(msg["externalId"]) == "" {
			continue
		}
		k := key(msg)
		if _, dup := missing[k]; dup {
			missing[k] = -1
		} else {
			missing[k] = i
		}
	}
	if len(missing) == 0 {
		return
	}
	times := make(map[int]string, len(missing))
	for _, prev := range old {
		if i, ok := missing[key(prev)]; ok && i >= 0 {
			if _, dup := times[i]; dup {
				times[i] = ""
			} else {
				times[i] = str(prev["createdAt"])
			}
		}
	}
	for i, ts := range times {
		if ts != "" {
			next[i] = gomaps.Clone(next[i])
			next[i]["createdAt"] = ts
		}
	}
}

// 源文件被清理后，后续文本同步仍可复用本条消息已经保存的原件。
func retainAgentFiles(old, msg M) M {
	files := maps(msg["attachments"])
	if len(files) == 0 {
		return mergeStorePair(old, msg, nil)
	}
	for _, f := range files {
		if f["dataUrl"] != nil || f["saved"] != nil {
			continue
		}
		for _, prev := range maps(old["attachments"]) {
			if f["filename"] == prev["filename"] && str(prev["localPath"]) != "" {
				f["saved"] = savedAttachment{prev}
				break
			}
		}
	}
	return msg
}

func savedStoreMessage(old M) M {
	return mergeStorePair(old, M{"role": old["role"], "content": old["content"], "externalId": old["externalId"], "createdAt": old["createdAt"]}, nil)
}

// 重试时同一来源可能复用步骤号，只有重复时才需要进一步核对角色与时间。
func repeatedAgentIDs(old, next []M) map[string]bool {
	repeated := map[string]bool{}
	seen := make(map[string]bool, len(old))
	for _, messages := range [][]M{old, next} {
		clear(seen)
		for _, msg := range messages {
			id := str(msg["externalId"])
			if seen[id] {
				repeated[id] = true
			}
			seen[id] = true
		}
	}
	return repeated
}

// 仅在旧消息 ID 唯一且次序一致时回填日志缺口；没有可靠锚点时交给调用方保留完整归档。
func mergeStoreAgent(old, next []M, repeated map[string]bool) []M {
	key := func(msg M) agentMessageKey {
		id := str(msg["externalId"])
		if repeated[id] {
			return agentKey(msg)
		}
		return agentMessageKey{id: id}
	}
	positions := make(map[agentMessageKey]int, len(old))
	for i, r := range old {
		k := key(r)
		if _, dup := positions[k]; dup || k.id == "" {
			return nil
		}
		positions[k] = i
	}
	seen := map[agentMessageKey]bool{}
	cursor, start := 0, 0
	result := make([]M, 0, len(next))
	for j, r := range next {
		k := key(r)
		if k.id == "" || seen[k] {
			return nil
		}
		seen[k] = true
		i, ok := positions[k]
		if !ok {
			continue
		}
		if i < cursor || old[i]["role"] != r["role"] || !strings.HasPrefix(str(r["content"]), str(old[i]["content"])) {
			return nil
		}
		// 两个锚点之间先保留旧归档独有的消息，避免后续追加内容挤占历史位置。
		for _, prev := range old[cursor:i] {
			result = append(result, savedStoreMessage(prev))
		}
		result = append(result, next[start:j]...)
		result = append(result, mergeStorePair(old[i], r, nil))
		cursor = i + 1
		start = j + 1
	}
	if cursor == 0 {
		return nil
	}
	for _, prev := range old[cursor:] {
		result = append(result, savedStoreMessage(prev))
	}
	return append(result, next[start:]...)
}

// 旧扩展会把控件名和元素位置记录为消息编号，它们在不同页面片段间并不稳定。
var webControl = regexp.MustCompile(`(?i)^(?:conversation-turn-[0-9]+|response-(?:assistant|user)|(?:assistant|user|bot|human|ds)-message|chat-message-(?:assistant|user|bot)|(?:send|receive)_message|(?:thread|user)-query|ai-mode-(?:query|response)|model-response)$`)

func webIDs(messages []M, stored bool) []string {
	ids := make([]string, len(messages))
	for i, msg := range messages {
		id := str(msg["externalId"])
		if id != "" && !(stored && id == strconv.Itoa(i)) && !webControl.MatchString(id) {
			ids[i] = id
		}
	}
	return ids
}

type webPlacement struct {
	prepended, replacedFrom, replacedTo int
}

// 网页虚拟滚动可能只保留可见片段。优先对齐开头，再查找最长的中部或末尾重叠。
func mergeStoreWeb(old, next []M) ([]M, webPlacement) {
	if len(old) == 0 || len(next) == 0 {
		return next, webPlacement{replacedTo: len(next)}
	}
	oldIDs, newIDs := webIDs(old, true), webIDs(next, false)
	// 同一张图可能需要与多条重复提问比对，单次合并只解码一次。
	digests := make(map[string]string)
	prev := make([]string, len(old))
	body := make([]string, len(next))
	for i, r := range old {
		prev[i] = storeNorm(str(r["content"]))
	}
	for i, r := range next {
		body[i] = storeNorm(str(r["content"]))
	}
	// 库里用序号补齐的空编号和网页重复使用的控件名都不能单独定位一条原话。
	var repeated map[string]bool
	sameID := func(i, j int) bool {
		id := oldIDs[i]
		if id == "" || id != newIDs[j] {
			return false
		}
		if repeated == nil {
			repeated = repeatedAgentIDs(old, next)
		}
		return !repeated[id]
	}
	uniqueText := func(i, j int) bool {
		return !slices.Contains(prev[:i], prev[i]) && !slices.Contains(prev[i+1:], prev[i]) &&
			!slices.Contains(body[:j], body[j]) && !slices.Contains(body[j+1:], body[j])
	}
	singleAnchor := func(i, j int) bool {
		// 已经核对过正文或流式增长前缀，唯一性要按两次抓取各自的原文判断。
		return sameID(i, j) || len([]rune(prev[i])) >= 24 && uniqueText(i, j)
	}
	match := func(i, j int, growing bool) bool {
		if old[i]["role"] != next[j]["role"] {
			return false
		}
		if oldIDs[i] != "" && newIDs[j] != "" && oldIDs[i] != newIDs[j] {
			return false
		}
		a, b := prev[i], body[j]
		// 只发图片时占位文字相同。核对消息编号、图片来源或原件，避免回答沿用另一张图的标记。
		imageOnly := a == "" || a == "[图片附件]"
		if a == b && (imageOnly || old[i]["role"] == "user" && old[i]["attachments"] != nil && next[j]["attachments"] != nil) {
			before, after := maps(old[i]["attachments"]), maps(next[j]["attachments"])
			if len(before)+len(after) == 0 {
				return true
			}
			if !imageOnly {
				before, after = webImages(before), webImages(after)
			}
			if len(before) == 0 || len(after) == 0 {
				return !imageOnly || sameID(i, j)
			}
			_, compatible := mergeStoreFiles(before, after, digests)
			return compatible
		}
		return a != "" && (a == b || growing && len([]rune(a)) >= 16 && strings.HasPrefix(b, a))
	}
	m, k := len(old), len(next)
	// 同一提问换图会打断连续匹配。仅在编号或相邻原话能确定窗口位置时替换这一轮。
	type imageEdit struct{ anchor, start, length, from, to int }
	var edits []imageEdit
	checkImageEdit := func(anchor, start, from, length int) {
		if from >= length {
			return
		}
		i, j := anchor+from, start+from
		if old[i]["role"] != "user" || next[j]["role"] != "user" || prev[i] != body[j] ||
			len(webImages(maps(old[i]["attachments"]))) == 0 || len(webImages(maps(next[j]["attachments"]))) == 0 {
			return
		}
		to := from + 1
		for to < length && old[anchor+to]["role"] == "assistant" && next[start+to]["role"] == "assistant" {
			to++
		}
		// 网页还没显示新回答时，不把屏幕外的旧回答接回已换图的问题。
		if to == length && anchor+to < m && old[anchor+to]["role"] == "assistant" {
			return
		}
		located := sameID(i, j)
		for n := 0; n < length; n++ {
			if n >= from && n < to {
				continue
			}
			a, b := anchor+n, start+n
			if n >= to && !match(a, b, a == m-1) {
				return
			}
			if !located && old[a]["role"] == "user" {
				located = singleAnchor(a, b) || n+1 < length && old[a+1]["role"] == "assistant" &&
					uniqueText(a, b) && uniqueText(a+1, b+1)
			}
		}
		if located {
			edits = append(edits, imageEdit{anchor, start, length, from, to})
		}
	}
	anchor, overlap := -1, 0
	if match(0, 0, m == 1) {
		anchor = 0
		for overlap < min(m, k) && match(overlap, overlap, overlap == m-1 || k < m && overlap == k-1) {
			overlap++
		}
	}
	// 重复提问可能只在开头碰巧匹配一条，完整的连续片段优先。
	if overlap < min(m, k) {
		checkImageEdit(0, 0, overlap, min(m, k))
		for i := 1; i < m; i++ {
			n := min(m-i, k)
			if n <= overlap {
				break
			}
			j := 0
			for j < n && match(i+j, j, i+j == m-1) {
				j++
			}
			if j != n {
				checkImageEdit(i, 0, j, n)
				continue
			}
			if n >= 2 || singleAnchor(i, 0) || k < m && (i == m-1 || k == 1 || len([]rune(prev[i])) >= 8) {
				anchor, overlap = i, n
			}
		}
	}
	// 首次打开长会话可能只看到中段。上翻时用新窗口的尾部定位旧开头，不凭单条短句拼接。
	prepended := 0
	for start := 1; start < k; start++ {
		n := min(m, k-start)
		if n <= overlap {
			break
		}
		i := 0
		for i < n && match(i, start+i, i == m-1) {
			i++
		}
		if i < n {
			checkImageEdit(0, start, i, n)
		}
		if i == n && (n >= 2 || singleAnchor(0, start)) {
			anchor, overlap, prepended = 0, n, start
			break
		}
	}
	// 等长窗口只改写中间一条时，末尾连续未变的原话仍有自己的附件和标记。
	suffix := k
	if m == k && anchor <= 0 && prepended == 0 {
		for suffix > overlap && match(suffix-1, suffix-1, false) {
			suffix--
		}
		// 相同尾段前的问题已经变化，只有稳定编号能证明紧跟着的回答仍是同一条。
		for suffix < k && next[suffix]["role"] == "assistant" && !sameID(suffix, suffix) {
			suffix++
		}
		if suffix == k-1 && !singleAnchor(suffix, suffix) {
			suffix = k
		}
		if suffix < k {
			anchor = 0
		}
	}
	replaceFrom := overlap
	if len(edits) == 1 && edits[0].length > overlap {
		edit := edits[0]
		anchor, prepended, overlap = edit.anchor, edit.start, edit.length
		replaceFrom, suffix = edit.from, edit.to
	}
	if anchor < 0 {
		return next, webPlacement{replacedTo: k}
	}
	result := make([]M, 0, max(m+prepended, k+anchor))
	result = append(result, next[:prepended]...)
	for _, prev := range old[:anchor] {
		result = append(result, savedStoreMessage(prev))
	}
	for j, msg := range next[prepended:] {
		if anchor+j < m && (j < replaceFrom || j >= suffix) {
			msg = mergeStorePair(old[anchor+j], msg, digests)
			msg["externalId"] = storeFirst(newIDs[prepended+j], oldIDs[anchor+j])
		}
		result = append(result, msg)
	}
	if prepended+overlap == k && anchor+overlap < m {
		for _, prev := range old[anchor+overlap:] {
			result = append(result, savedStoreMessage(prev))
		}
	}
	offset := anchor + prepended
	return result, webPlacement{prepended: prepended, replacedFrom: offset + replaceFrom, replacedTo: offset + min(suffix, k-prepended)}
}

func storeFileExists(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func attachmentTarget(dir, name, mime, digest string) (string, string) {
	ext := storeFirst(storeExtensions[mime], strings.ToLower(strings.TrimLeft(filepath.Ext(name), ".")))
	if !safeStoreExt.MatchString(ext) {
		ext = "bin"
	}
	if filepath.Ext(name) == "" {
		name += "." + ext
	}
	return name, filepath.Join(dir, "attachments", digest+"."+ext)
}

func storeDataURL(raw string) (string, []byte, string, error) {
	header, payload, ok := strings.Cut(strings.TrimPrefix(raw, "data:"), ",")
	typ, encoded := strings.CutSuffix(header, ";base64")
	if !ok || strings.Contains(typ, ";") {
		return "", nil, "", nil
	}
	var data []byte
	var err error
	if encoded {
		payload = strings.TrimRight(strings.TrimSpace(payload), "=")
		data, err = base64.RawStdEncoding.DecodeString(payload)
	} else {
		payload, err = url.PathUnescape(payload)
		data = []byte(payload)
	}
	if err != nil {
		return "", nil, "", err
	}
	sum := sha256.Sum256(data)
	return typ, data, hex.EncodeToString(sum[:]), nil
}

func (s *Store) persistAttachment(id, msg, created string, a M, reuse map[string]M, restoring bool) (M, error) {
	name := storeFirst(str(a["filename"]), "attachment")
	mime := storeFirst(str(a["mimeType"]), "application/octet-stream")
	source := str(a["sourceUrl"])
	path, digest, savedID := "", "", ""
	size := 0
	if file, ok := a["staged"].(stagedAttachment); ok {
		path, digest, size = file.dest, file.digest, file.size
		// 同名缓存可能已损坏。仅在原件通过备份摘要校验后用完整的临时文件原子替换。
		if file.verified || !storeFileExists(path) {
			if err := os.Rename(file.temp, path); err != nil {
				return nil, err
			}
		}
	} else if raw := str(a["dataUrl"]); strings.HasPrefix(raw, "data:") {
		typ, buf, sum, err := storeDataURL(raw)
		if err != nil {
			return nil, err
		}
		if buf != nil {
			mime = storeFirst(typ, mime)
			digest = sum
			size = len(buf)
			name, path = attachmentTarget(s.Dir, name, mime, digest)
			if restoring || !storeFileExists(path) {
				if err := writeAtomic(path, buf); err != nil {
					return nil, err
				}
			}
		}
	} else {
		prior := reuse[source]
		if saved, ok := a["saved"].(savedAttachment); ok {
			prior = saved.row
		}
		if old := str(prior["localPath"]); storeFileExists(old) {
			path, digest, size = old, str(prior["sha256"]), integer(prior["sizeBytes"])
			mime = storeFirst(str(prior["mimeType"]), mime)
			name = storeFirst(str(a["filename"]), str(prior["filename"]), name)
			if prior["conversationId"] == id && prior["messageId"] == msg && prior["filename"] == name {
				savedID = str(prior["id"])
			}
		}
	}
	if digest == "" {
		digest = hash(source + ":" + name + ":" + msg)
	}
	return M{"id": storeFirst(savedID, hash(msg + ":" + digest + ":" + name)[:20]), "conversationId": id, "messageId": msg,
		"sha256": digest, "filename": name, "mimeType": mime, "sizeBytes": size, "localPath": path,
		"sourceUrl": source, "createdAt": created}, nil
}

// Pi 日志没有新增消息时只补回同一条消息、同名且摘要一致的原件，不重新写入会话。
func (s *Store) restorePiOriginals(id string, old, incoming []M) error {
	for i, msg := range incoming {
		files := maps(msg["attachments"])
		if len(files) == 0 {
			continue
		}
		index := make(map[[2]string]M)
		for _, file := range maps(old[i]["attachments"]) {
			index[[2]string{str(file["filename"]), str(file["sha256"])}] = file
		}
		for _, file := range files {
			staged, ok := file["staged"].(stagedAttachment)
			if !ok || !staged.verified {
				continue
			}
			target := index[[2]string{str(file["filename"]), staged.digest}]
			if target == nil {
				continue
			}
			saved, err := s.persistAttachment(id, str(old[i]["id"]), str(old[i]["createdAt"]), file, nil, true)
			if err != nil {
				return err
			}
			if err := s.Exec("UPDATE attachments SET local_path=?,size_bytes=? WHERE id=?", saved["localPath"], saved["sizeBytes"], target["id"]); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Store) Upsert(in M) (M, error) {
	external := strings.TrimSpace(str(in["externalId"]))
	if external == "" {
		return nil, errors.New("externalId is required")
	}
	platform := str(in["platform"])
	if platform == "" {
		return nil, errors.New("platform is required")
	}
	id := StableID(platform, external)
	result := M{"id": id, "created": false}
	incoming := maps(in["messages"])
	clean := make([]M, 0, len(incoming))
	for _, message := range incoming {
		if strings.TrimSpace(str(message["content"])) != "" || len(maps(message["attachments"])) != 0 {
			clean = append(clean, message)
		}
	}
	err := s.Transaction(func(tx *Store) error {
		existing, err := tx.One(`SELECT starred,tags_json,created_at,updated_at,title,source_path,
			EXISTS(SELECT 1 FROM manual_titles WHERE conversation_id=c.id) AS manual FROM conversations c WHERE id=?`, id)
		if err != nil {
			return err
		}
		var prior M
		var oldID string
		if prev := strings.TrimSpace(str(in["previousExternalId"])); prev != "" && prev != external {
			oldID = StableID(platform, prev)
			prior, err = tx.One("SELECT starred,tags_json,created_at FROM conversations WHERE id=?", oldID)
			if err != nil {
				return err
			}
		}
		var old []M
		if existing != nil || prior != nil {
			prevID := id
			if existing == nil {
				prevID = oldID
			}
			detail, err := tx.Conversation(prevID)
			if err != nil {
				return err
			}
			old = maps(detail["messages"])
		}
		// Pi日志只追加。旧文件或同编号的其他正文不能覆盖已经收录的新一轮对话。
		if (platform == "pi" || platform == "omp") && len(old) > 0 {
			for i, prev := range old {
				if i >= len(clean) || clean[i]["externalId"] != prev["externalId"] || clean[i]["role"] != prev["role"] || clean[i]["content"] != prev["content"] {
					if platform == "omp" {
						return errors.New("oh-my-pi 会话较旧或正文冲突，已保留原归档")
					}
					return errors.New("Pi 会话较旧或正文冲突，已保留原归档")
				}
			}
			if in["sourceKind"] == "import" {
				if len(old) == len(clean) {
					return tx.restorePiOriginals(id, old, clean)
				}
				in = gomaps.Clone(in)
				delete(in, "starred")
				delete(in, "tags")
				delete(in, "forceReplace")
				in["sourceKind"] = "agent_collector"
			}
		}
		messages := clean
		var web webPlacement
		if len(old) > 0 && !truth(in["forceReplace"]) {
			switch str(in["sourceKind"]) {
			case "agent_collector":
				restoreAgentTimes(old, messages)
				gap := len(messages) < len(old)
				for i := 0; !gap && i < len(old); i++ {
					gap = str(old[i]["externalId"]) != str(messages[i]["externalId"])
				}
				bad := truth(in["parseHadBadLines"])
				if gap || bad {
					repeated := repeatedAgentIDs(old, messages)
					if merged := mergeStoreAgent(old, messages, repeated); merged != nil {
						messages = merged
					} else if len(repeated) > 0 {
						return errors.New("重复步骤无法对应原消息，已保留原归档")
					} else if bad || len(messages) < len(old) {
						return nil
					}
				}
			case "web_dom":
				if len(messages) == 0 {
					if existing == nil {
						result["id"] = oldID
					}
					return nil
				}
				messages, web = mergeStoreWeb(old, messages)
			}
		}
		// 纯附件消息插入后序号会变化，按来源标识和时间保留原有的消息 ID。
		var previous map[agentMessageKey]M
		if existing != nil && in["sourceKind"] == "agent_collector" && !truth(in["forceReplace"]) {
			previous = make(map[agentMessageKey]M, len(old))
			for _, msg := range old {
				key := agentKey(msg)
				if _, ok := previous[key]; ok {
					previous[key] = nil
				} else {
					previous[key] = msg
				}
			}
			seen := map[agentMessageKey]bool{}
			for i, msg := range messages {
				key := agentKey(msg)
				if key.id == "" || seen[key] {
					delete(previous, key)
					continue
				}
				seen[key] = true
				prev := previous[key]
				if len(maps(prev["attachments"])) > 0 && sameAgentAttachmentBody(platform, str(in["sourcePath"]), prev, msg) {
					messages[i] = retainAgentFiles(prev, msg)
				}
			}
		}
		bySource := map[string]M{}
		reuseIDs := existing != nil && (in["sourceKind"] == "import" || in["sourceKind"] == "web_dom")
		reserved := map[string]bool{}
		var originals map[string]M
		hadOriginal := false
		if in["sourceKind"] == "import" && len(old) > 0 {
			originals = map[string]M{}
		}
		for _, msg := range old {
			if reuseIDs {
				reserved[str(msg["id"])] = true
			}
			for _, a := range maps(msg["attachments"]) {
				source := str(a["sourceUrl"])
				path := str(a["localPath"])
				if path != "" {
					hadOriginal = true
				}
				if (source != "" || originals != nil) && storeFileExists(path) {
					if source != "" {
						bySource[source] = a
					}
					if originals != nil {
						originals[str(a["sha256"])] = a
					}
				}
			}
		}
		if originals != nil && hadOriginal {
			// 只按同一会话里已登记的摘要复用原件。原包一直缺少的文件不应阻止正常重复导入。
			const missing = "导入文件缺少附件原件，已保留原对话。请导入包含原件的完整ZIP。"
			incomplete := truth(in["missingImportFiles"])
			for _, msg := range messages {
				for _, file := range maps(msg["attachments"]) {
					if digest, ok := file["backupDigest"].(string); ok {
						if originals[digest] == nil {
							return errors.New(missing)
						}
						file["saved"] = savedAttachment{originals[digest]}
					} else if staged, ok := file["staged"].(stagedAttachment); ok && incomplete {
						delete(originals, staged.digest)
					} else if digest, ok := file["extractedDigest"].(string); ok && incomplete {
						delete(originals, digest)
					}
				}
			}
			if incomplete && len(originals) > 0 {
				return errors.New(missing)
			}
		}
		var first, last M
		if len(messages) > 0 {
			first, last = messages[0], messages[len(messages)-1]
		}
		synced := now()
		created := storeFirst(str(in["createdAt"]), str(existing["created_at"]), str(prior["created_at"]), str(first["createdAt"]), synced)
		updated := storeFirst(str(in["updatedAt"]), str(last["createdAt"]), created)
		title := storeClip(strings.TrimSpace(storeFirst(str(in["title"]), "未命名对话")), 200)
		moveManualTitle := false
		if in["sourceKind"] == "web_dom" && (existing != nil || prior != nil) {
			// 临时会话并入正式编号时优先保留手动标题。旧库缺少改名记录，只有网页旧名吻合才允许覆盖。
			saved, err := tx.One(`SELECT c.id,c.title,m.conversation_id IS NOT NULL AS manual
				FROM conversations c LEFT JOIN manual_titles m ON m.conversation_id=c.id
				WHERE c.id IN (?,?) ORDER BY manual DESC,c.id=? DESC LIMIT 1`, id, oldID, id)
			if err != nil {
				return err
			}
			moveManualTitle = truth(saved["manual"]) && saved["id"] != id
			last := strings.TrimSpace(str(in["previousWebTitle"]))
			if truth(saved["manual"]) || platform == "gemini" && (last == "" || last != saved["title"] || strings.TrimSpace(str(in["title"])) == "") {
				title = str(saved["title"])
			}
		}
		// 旧版未标记自定义会话改名。正文相同且备份没有更新时，保留本机标题和时间。
		if in["sourceKind"] == "import" && platform == "custom" && existing != nil &&
			collectTime(in["updatedAt"]) <= collectTime(existing["updated_at"]) &&
			slices.EqualFunc(old, messages, func(a, b M) bool {
				return a["role"] == b["role"] && a["content"] == b["content"] && str(a["thinking"]) == str(b["thinking"])
			}) {
			title, updated = str(existing["title"]), str(existing["updated_at"])
		}
		if in["sourceKind"] == "import" && truth(existing["manual"]) {
			title = str(existing["title"])
		}
		if in["sourceKind"] == "agent_collector" && existing != nil &&
			(truth(existing["manual"]) || in["preserveSourceTitle"] == true || existing["source_path"] != in["sourcePath"] && str(existing["source_path"]) != "") {
			title = str(existing["title"])
		} else if platform == "workbuddy" && in["sourceKind"] == "agent_collector" && existing != nil {
			// 只允许重新生成自动标题，用户在本机改过的名字优先。
			saved := str(existing["title"])
			if saved != "" && saved != collectTitle(workBuddyTitle("", old), "") && !workBuddyStaleTitle(saved, old) {
				title = saved
			}
		}
		preview := storeClip(storeNorm(str(first["content"])), 180)
		if platform == "workbuddy" && workBuddyWrapped(preview) {
			preview = workBuddyPreview(messages)
		}
		tags := storeTags(prior["tags_json"])
		if in["tags"] != nil {
			tags = append(tags, texts(in["tags"])...)
		} else {
			tags = append(storeTags(existing["tags_json"]), tags...)
		}
		tags = storeUnique(tags)
		starred := truth(existing["starred"]) || truth(prior["starred"])
		if v, ok := in["starred"]; ok {
			starred = truth(v)
		}
		count := 0
		for _, msg := range messages {
			count += len(maps(msg["attachments"]))
		}
		if err := tx.Exec(upsertStatement, id, external, platform, title, str(in["url"]), str(in["model"]), str(in["workspaceCwd"]), jsonText(tags), starred, len(messages), count, preview, created, updated, synced, str(in["sourcePath"]), num(in["sourceMtimeMs"])); err != nil {
			return err
		}
		if platform == "antigravity" && in["sourceKind"] == "agent_collector" && in["workspaceFolders"] != nil {
			if err = tx.saveWorkspaces(id, texts(in["workspaceFolders"])); err != nil {
				return err
			}
		}
		if moveManualTitle {
			if err := tx.Exec("INSERT OR IGNORE INTO manual_titles(conversation_id) VALUES(?)", id); err != nil {
				return err
			}
		}
		if existing != nil {
			if err := tx.Exec("DELETE FROM messages WHERE conversation_id=?", id); err != nil {
				return err
			}
			if err := tx.Exec("DELETE FROM search_fts WHERE conversation_id=?", id); err != nil {
				return err
			}
		}
		parts := make([]string, 0, len(messages)*2)
		names := make([]string, 0, count)
		seenFiles := make(map[string]bool, count)
		var shifted map[int]M
		for i, msg := range messages {
			ex := str(msg["externalId"])
			pos := strconv.Itoa(i)
			prev := previous[agentKey(msg)]
			// 备份和网页局部同步会用序号填补空编号。只从本库同一会话的相同原文取回标记所引用的 ID。
			oldSeq := i - web.prepended
			replaced := i >= web.replacedFrom && i < web.replacedTo
			var saved M
			if reuseIDs && oldSeq >= 0 && oldSeq < len(old) {
				saved = old[oldSeq]
				if web.prepended > 0 && i >= len(clean) && ex == strconv.Itoa(oldSeq) {
					ex = ""
				}
				sameSource := saved["externalId"] == storeFirst(ex, strconv.Itoa(oldSeq))
				if in["sourceKind"] == "web_dom" && !truth(in["forceReplace"]) {
					sameSource = !replaced
				}
				if sameSource && integer(saved["seq"]) == oldSeq && saved["role"] == msg["role"] &&
					saved["content"] == str(msg["content"]) && saved["thinking"] == str(msg["thinking"]) {
					prev = saved
				}
			}
			msgID := str(prev["id"])
			if msgID == "" {
				key := id + ":" + pos + ":" + ex
				// 被替换片段即使序号和文字碰巧相同，也不能重新激活旧的项目决定。
				if replaced && saved != nil {
					key += ":" + str(saved["id"])
				}
				msgID = hash(key)[:24]
				// 没有网页编号时，补入的早期消息和已移位的原话可能使用相同的序号。
				for reserved[msgID] && msgID != saved["id"] {
					msgID = hash(msgID)[:24]
				}
			}
			at := storeFirst(str(msg["createdAt"]), updated)
			text, thought := str(msg["content"]), str(msg["thinking"])
			parts = append(parts, text)
			if thought != "" {
				parts = append(parts, thought)
			}
			if err := tx.Exec(`INSERT INTO messages(id,conversation_id,seq,external_id,role,content,thinking,created_at)
				VALUES(?,?,?,?,?,?,?,?)`, msgID, id, i, storeFirst(ex, pos), msg["role"], text, thought, at); err != nil {
				return err
			}
			if prev != nil && msgID == prev["id"] && integer(prev["seq"]) < i && prev["content"] == text && prev["role"] == msg["role"] && prev["thinking"] == thought {
				if shifted == nil {
					shifted = make(map[int]M)
				}
				shifted[i] = prev
			}
			for _, a := range maps(msg["attachments"]) {
				rec, err := tx.persistAttachment(id, msgID, at, a, bySource, in["sourceKind"] == "import")
				if err != nil {
					return err
				}
				// 同一消息里的同名同内容原件可能来自不同下载链接，保留本轮较新的链接。
				fileID := str(rec["id"])
				if seenFiles[fileID] {
					continue
				}
				seenFiles[fileID] = true
				if err := tx.Exec(`INSERT INTO attachments (id,conversation_id,message_id,sha256,filename,mime_type,size_bytes,local_path,source_url,created_at)
					VALUES(?,?,?,?,?,?,?,?,?,?)`, rec["id"], id, msgID, rec["sha256"], rec["filename"], rec["mimeType"], rec["sizeBytes"], rec["localPath"], rec["sourceUrl"], at); err != nil {
					return err
				}
				names = append(names, str(rec["filename"]))
			}
		}
		if len(names) != count {
			if err := tx.Exec("UPDATE conversations SET attachment_count=? WHERE id=?", len(names), id); err != nil {
				return err
			}
		}
		if len(shifted) > 0 {
			if err := tx.realignRelay(id, shifted); err != nil {
				return err
			}
		}
		if err := tx.insertIndex(id, title, tags, strings.Join(parts, "\n"), strings.Join(names, " ")); err != nil {
			return err
		}
		if prior != nil {
			if err := tx.Exec("DELETE FROM search_fts WHERE conversation_id=?", oldID); err != nil {
				return err
			}
			if err := tx.Exec("DELETE FROM conversations WHERE id=?", oldID); err != nil {
				return err
			}
		}
		result["created"] = existing == nil
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

const upsertStatement = `INSERT INTO conversations (
  id, external_id, platform, title, url, model, workspace_cwd,
  tags_json, starred, message_count, attachment_count, preview,
  created_at, updated_at, synced_at, source_path, source_mtime_ms
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  title = excluded.title,
  url = CASE WHEN excluded.url != '' THEN excluded.url ELSE conversations.url END,
  model = CASE WHEN excluded.model != '' THEN excluded.model ELSE conversations.model END,
  workspace_cwd = CASE WHEN excluded.workspace_cwd != '' THEN excluded.workspace_cwd ELSE conversations.workspace_cwd END,
  tags_json = excluded.tags_json,
  starred = excluded.starred,
  message_count = excluded.message_count,
  attachment_count = excluded.attachment_count,
  preview = excluded.preview,
  updated_at = excluded.updated_at,
  synced_at = excluded.synced_at,
  source_path = CASE WHEN excluded.source_path != '' THEN excluded.source_path ELSE conversations.source_path END,
  source_mtime_ms = CASE WHEN excluded.source_mtime_ms > 0 THEN excluded.source_mtime_ms ELSE conversations.source_mtime_ms END`
