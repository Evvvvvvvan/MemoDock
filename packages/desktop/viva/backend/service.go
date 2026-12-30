package backend

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"memodock/desktop/internal/bundle"
	"memodock/desktop/internal/filelock"
)

// 发布构建从桌面包清单注入完整版本，便于区分同一版本的不同预览包。
var version = "dev"

type syncRun struct {
	done    chan struct{}
	summary M
	err     error
}
type service struct {
	*Store
	work       workSessions
	group      deviceGroup
	vault      vaultState
	deviceMu   sync.Mutex
	device     deviceSession
	webMu      sync.Mutex
	webDraft   *webHandoff
	memory     *Memory
	exe, token string
	port       int
	ctx        context.Context
	notify     func(string, any)
	changed    chan struct{}
	handlers   sync.RWMutex
	projectMu  sync.RWMutex
	eventsMu   sync.Mutex
	clients    map[chan string]bool
	syncMu     sync.Mutex
	syncs      map[string]*syncRun
	lastSync   M
	pairMu     sync.Mutex
	code       string
	expires    time.Time
	failures   int
	installMu  sync.Mutex
	importMu   sync.Mutex
}
type Reply struct {
	ID                    int64
	Event, Error          string
	Data, Result, Preview json.RawMessage
}

func newService(ctx context.Context, s *Store, exe string) *service {
	return &service{Store: s, memory: NewMemory(s), exe: exe, ctx: ctx, changed: make(chan struct{}, 1), clients: map[chan string]bool{}, syncs: map[string]*syncRun{}}
}

func tokenFor(dir string) (string, error) {
	path := filepath.Join(dir, "auth-token")
	raw, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	if token := strings.TrimSpace(string(raw)); regexp.MustCompile(`^[a-fA-F0-9]{32,128}$`).MatchString(token) {
		return token, nil
	}
	var v [32]byte
	rand.Read(v[:])
	token := hex.EncodeToString(v[:])
	return token, writeAtomic(path, []byte(token+"\n"))
}

func (s *service) runtime() M {
	cfg := s.Config()
	dir := filepath.Dir(s.exe)
	packaged := bundle.Embedded || filepath.Base(dir) == "MacOS"
	if runtime.GOOS == "windows" && !bundle.Embedded {
		st, err := os.Stat(filepath.Join(dir, "Resources", "assets"))
		packaged = err == nil && st.IsDir()
	}
	return M{"apiBaseUrl": fmt.Sprintf("http://127.0.0.1:%d", s.port), "port": s.port, "authToken": s.token, "version": version, "dataDir": s.Dir, "platform": runtime.GOOS, "isPackaged": packaged, "autoSyncAgents": cfg["autoSyncAgents"], "theme": cfg["theme"]}
}
func (s *service) listen() (net.Listener, error) {
	var err error
	s.token, err = tokenFor(s.Dir)
	if err != nil {
		return nil, err
	}
	port := integer(s.Config()["port"])
	if port < 1024 || port > 65535 {
		port = 43127
	}
	last := min(65535, port+10)
	if port >= 43127 && port <= 43137 {
		last = 43137
	}
	for ; port <= last; port++ {
		ln, e := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(port))
		if e == nil {
			s.port = port
			info := M{"port": port, "pid": os.Getpid(), "startedAt": now(), "version": version, "dataDir": s.Dir}
			if err := writeAtomic(filepath.Join(s.Dir, "runtime.json"), []byte(jsonText(info))); err != nil {
				ln.Close()
				return nil, err
			}
			return ln, nil
		}
		if !errors.Is(e, addressInUse) {
			return nil, e
		}
		err = e
	}
	return nil, err
}
func (s *service) clearRuntime() {
	path := filepath.Join(s.Dir, "runtime.json")
	data, err := os.ReadFile(path)
	var v M
	if err == nil && json.Unmarshal(data, &v) == nil && integer(v["pid"]) == os.Getpid() && integer(v["port"]) == s.port {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			fmt.Fprintln(os.Stderr, err)
		}
	}
}

// 与未筛选对话列表的排序一致。同一时间的消息按入库顺序定位。
func (s *Store) conversationPosition(id string) (int, error) {
	row, err := s.One(`SELECT (SELECT count(*) FROM conversations c
		WHERE c.updated_at>saved.updated_at OR (c.updated_at=saved.updated_at AND c.rowid<saved.rowid)) AS position
		FROM conversations saved WHERE saved.id=?`, id)
	if err != nil || row == nil {
		return -1, err
	}
	return integer(row["position"]), nil
}

// 首屏读取完立即释放只读连接，主库随后独立执行完整性检查及迁移。
func firstPage(dir string, limit int) M {
	s, err := OpenStartupSnapshot(dir)
	if err != nil {
		return nil
	}
	defer s.Close()
	// 按当前的更新时间排序定位到上次阅读的会话，避免新增记录使旧页码失效。
	var resume struct {
		ConversationID string
		ChatList       struct {
			ID    string
			Index int
			Inset float32
		}
	}
	params := M{"window": limit}
	selected := ""
	if data, e := os.ReadFile(filepath.Join(dir, "desktop-layout.json")); e == nil && json.Unmarshal(data, &resume) == nil {
		selected = resume.ConversationID
		// 旧布局只有选中会话，首屏也要按完整顺序定位，不能把窗口内的首行当作列表开头。
		if resume.ChatList.ID == "" {
			params["anchor"] = selected
		} else if resume.ChatList.Index != 0 || resume.ChatList.Inset > 0 {
			params["anchor"], params["index"] = resume.ChatList.ID, resume.ChatList.Index
		}
	}
	list, err := s.queryConversations(params, true)
	if err != nil {
		return nil
	}
	ids := texts(list["ids"])
	if len(ids) == 0 {
		return nil
	}
	// 用户可以留在列表深处，同时阅读屏幕外选中的会话。
	if !slices.Contains(ids, selected) {
		selected = ids[0]
	}
	conv, err := s.Conversation(selected)
	if err != nil || conv == nil {
		return nil
	}
	stats, err := s.Stats()
	if err != nil {
		return nil
	}
	cfg := s.Config()
	list["conversation"] = conv
	list["stats"] = stats
	list["theme"] = cfg["theme"]
	list["autoSyncAgents"] = cfg["autoSyncAgents"]
	return list
}

func Run(ctx context.Context, dir, exe string, limit int, requests <-chan []byte, replies chan<- Reply) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	send := func(r Reply) {
		select {
		case replies <- r:
		case <-ctx.Done():
		}
	}
	event := func(key string, data any) {
		raw, err := json.Marshal(data)
		if err != nil {
			send(Reply{Event: key, Error: err.Error()})
			return
		}
		send(Reply{Event: key, Data: raw})
	}
	if list := firstPage(dir, limit); list != nil {
		event("initial", list)
	}
	db, err := OpenStore(dir)
	if err != nil {
		return err
	}
	defer db.Close()
	s := newService(ctx, db, exe)
	s.notify = event
	ln, err := s.listen()
	if err != nil {
		return err
	}
	defer s.clearRuntime()
	server := http.Server{Handler: s, ReadHeaderTimeout: 8 * time.Second, IdleTimeout: 65 * time.Second, BaseContext: func(net.Listener) context.Context { return ctx }}
	stop := make(chan error, 1)
	go func() { stop <- server.Serve(ln) }()
	var work sync.WaitGroup
	event("ready", s.runtime())
	if _, err := s.readConfig(); err != nil {
		send(Reply{Error: err.Error()})
	}
	work.Go(s.schedule)
	awaitingUpgrade := os.Getenv("MEMODOCK_UPDATE_STATUS") == "probe"
	startDevices := func() {
		s.loadGroup()
		s.loadVault()
		work.Go(func() { s.workSchedule("") })
		work.Go(s.deviceSchedule)
		work.Go(s.vaultSchedule)
	}
	if !awaitingUpgrade {
		startDevices()
	}
	defer func() {
		cancel()
		// 客户端可能停在半个上传请求上。先停止接入，超时断开网络，再等已有写入安全结束。
		grace, stopWaiting := context.WithTimeout(context.Background(), time.Second)
		defer stopWaiting()
		if err := server.Shutdown(grace); err != nil {
			if !errors.Is(err, context.DeadlineExceeded) {
				fmt.Fprintln(os.Stderr, err)
			}
			if err := server.Close(); err != nil {
				fmt.Fprintln(os.Stderr, err)
			}
		}
		s.handlers.Lock()
		s.handlers.Unlock()
		s.work.jobs.Wait()
		work.Wait()
		s.memory.Reset()
	}()
	var readID int64
	var cancelRead context.CancelFunc
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-stop:
			return err
		case raw, ok := <-requests:
			if !ok {
				return nil
			}
			var req struct {
				ID     int64
				Method string
				Args   []any
			}
			if err := json.Unmarshal(raw, &req); err != nil {
				send(Reply{ID: req.ID, Error: err.Error()})
				continue
			}
			task := ctx
			switch req.Method {
			case "resumeDevices":
				if awaitingUpgrade {
					awaitingUpgrade = false
					startDevices()
				}
				send(Reply{ID: req.ID, Result: json.RawMessage("true")})
				continue
			case "device":
				if awaitingUpgrade {
					send(Reply{ID: req.ID, Error: "升级确认中，请稍后再试"})
					continue
				}
			case "cancelRelaySearch":
				if cancelRead != nil && len(req.Args) > 0 && int64(integer(req.Args[0])) == readID {
					cancelRead()
					cancelRead = nil
				}
				continue
			case "relay":
				if cancelRead != nil {
					cancelRead()
					cancelRead = nil
				}
				if len(req.Args) > 0 && obj(req.Args[0])["type"] == "read" {
					readID = req.ID
					readCtx, stopRead := context.WithCancel(ctx)
					task, cancelRead = readCtx, stopRead
				}
			}
			finishRead := cancelRead
			work.Go(func() {
				if req.Method == "relay" && finishRead != nil {
					defer finishRead()
				}
				result, e := s.invoke(task, req.Method, req.Args, func(v M) {
					if raw, err := json.Marshal(v); err == nil && task.Err() == nil {
						send(Reply{ID: req.ID, Preview: raw})
					}
				})
				if e != nil {
					send(Reply{ID: req.ID, Error: e.Error()})
					return
				}
				raw, err := json.Marshal(result)
				if err != nil {
					send(Reply{ID: req.ID, Error: err.Error()})
					return
				}
				send(Reply{ID: req.ID, Result: raw})
			})
		}
	}
}
func (s *service) invoke(ctx context.Context, method string, args []any, preview func(M)) (any, error) {
	var arg any
	if len(args) > 0 {
		arg = args[0]
	}
	switch method {
	case "importLocalZip":
		if len(args) != 2 {
			return nil, errors.New("请选择本机 ZIP 文件")
		}
		return s.importLocalZip(ctx, str(arg), str(args[1]))
	case "traeCapture", "traePermission":
		var enabled *bool
		if len(args) > 0 {
			next, ok := arg.(bool)
			if !ok || method == "traePermission" && len(args) != 1 {
				return nil, errTraeHooks
			}
			enabled = &next
		}
		if method == "traePermission" {
			return s.traePermission(enabled)
		}
		return traeHookConfig(s.exe, enabled)
	case "traePreview", "piPreview", "ompPreview", "doubaoPreview":
		if len(args) != 2 {
			return nil, errors.New("缺少文档")
		}
		return s.agentPreview(method, str(arg), str(args[1]))
	case "documentPreview":
		if len(args) != 2 {
			return nil, errors.New("缺少文档")
		}
		return s.documentPreview(str(arg), str(args[1]))
	case "getRuntime":
		return s.runtime(), nil
	case "device":
		return s.deviceAction(ctx, obj(arg))
	case "contextPanel":
		return s.contextPanel(ctx, obj(arg))
	case "projectWorkspace":
		return s.workURL(str(arg))
	case "relayNative":
		return s.memory.Native(obj(arg))
	case "relay":
		if str(obj(arg)["type"]) == "" {
			return nil, errors.New("缺少项目接力请求")
		}
		return s.memory.Relay(ctx, obj(arg), preview)
	case "searchAttachments":
		return s.queryAttachments(obj(arg), true)
	case "conversationProjects":
		return s.Query("SELECT "+conversationProjectSQL+" AS directory,COUNT(*) AS count FROM conversations c GROUP BY directory ORDER BY MAX(c.updated_at) DESC,directory")
	case "searchConversations":
		return s.queryConversations(obj(arg), true)
	case "recoverAttachment":
		return s.withSyncLock(func() (M, error) {
			return s.recoverSelectedAttachment(str(obj(arg)["id"]), str(obj(arg)["path"]))
		})
	case "transferInfo":
		return s.transferInfo(obj(arg))
	case "claudeTransfer":
		return s.claudeTransfer(obj(arg))
	case "claudeDesktopReady":
		return claudeDesktopReady(str(obj(arg)["id"]), str(obj(arg)["cli"]))
	case "dshTransfer":
		return s.dshTransfer(obj(arg))
	case "grokBotDraft", "traeDraft":
		return s.handoffText(obj(arg))
	case "sendToWeb":
		return s.sendToWeb(ctx, obj(arg), preview)
	case "cancelWeb":
		return s.finishWeb(str(arg), "cancelled")
	case "importSession":
		return s.importSession(ctx, obj(arg))
	case "importCodex":
		return s.importCodex(ctx, obj(arg))
	case "readerContinuation":
		return s.continueReader(obj(arg))
	case "conversationPosition":
		return s.conversationPosition(str(arg))
	case "getSourceHealth":
		return s.SourceHealth()
	case "triggerSyncFromTray":
		return s.syncAgents("")
	case "setSourceFolders":
		return s.withSyncLock(func() (M, error) {
			return s.configure(M{"extraSourceDirs": arg})
		})
	case "setAutoSync":
		return s.configure(M{"autoSyncAgents": arg})
	}
	return nil, errors.New("未知的桌面请求")
}

// 同步跨越扫描、解析、入库和记录文件时间，恢复期间不能有另一轮扫描按旧状态回写。
// 只协调桌面和Stdio的同步与恢复，普通查询和归档写入仍由SQLite管理。
func (s *service) withSyncLock(fn func() (M, error)) (M, error) {
	f, err := filelock.Open(filepath.Join(s.Dir, "sync.lock"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	for {
		locked, err := filelock.Try(f)
		if err != nil {
			return nil, err
		}
		if locked {
			break
		}
		select {
		case <-s.ctx.Done():
			return nil, s.ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
	if err = s.ctx.Err(); err != nil {
		return nil, err
	}
	return fn()
}

func (s *service) syncAgents(agent string) (M, error) {
	return s.runAgentSync(agent, false)
}

func (s *service) runAgentSync(agent string, rescan bool) (M, error) {
	key := agent
	if rescan {
		key = "rescan:" + agent
	}
	s.syncMu.Lock()
	if run := s.syncs[key]; run != nil {
		s.syncMu.Unlock()
		<-run.done
		return run.summary, run.err
	}
	run := &syncRun{done: make(chan struct{})}
	s.syncs[key] = run
	s.syncMu.Unlock()
	defer func() { s.syncMu.Lock(); delete(s.syncs, key); close(run.done); s.syncMu.Unlock() }()
	run.summary, run.err = s.withSyncLock(func() (M, error) {
		cfg, err := s.readConfig()
		if err != nil {
			return nil, err
		}
		return s.syncSources(agent, cfg, rescan)
	})
	if run.err == nil {
		s.syncMu.Lock()
		s.lastSync = run.summary
		s.syncMu.Unlock()
		ev := M{"type": "sync_completed", "totalSynced": run.summary["totalSynced"]}
		if agent != "" {
			ev["agent"] = agent
		} else if s.notify != nil {
			s.notify("syncCompleted", run.summary)
		}
		s.broadcast(ev)
	}
	return run.summary, run.err
}
func (s *service) schedule() {
	delay := 1200 * time.Millisecond
	// 升级时先让新窗口和服务通过启动检查，避免在回退观察期内主动同步。
	if os.Getenv("MEMODOCK_UPDATE_STATUS") == "probe" {
		delay = 15 * time.Second
	}
	boot := time.NewTimer(delay)
	defer boot.Stop()
	var timer *time.Ticker
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	var tick <-chan time.Time
	for {
		cfg := s.Config()
		if timer != nil {
			timer.Stop()
			tick = nil
		}
		if truth(cfg["autoSyncAgents"]) {
			timer = time.NewTicker(time.Duration(max(15, integer(cfg["syncIntervalSec"]))) * time.Second)
			tick = timer.C
		}
		select {
		case <-s.ctx.Done():
			return
		case <-s.changed:
			continue
		case <-boot.C:
		case <-tick:
		}
		if s.ctx.Err() == nil && truth(s.Config()["autoSyncAgents"]) {
			if _, err := s.syncAgents(""); err != nil {
				fmt.Fprintln(os.Stderr, "同步失败", err)
			}
		}
	}
}
