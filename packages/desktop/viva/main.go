package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"memodock/desktop/backend"
	"memodock/desktop/internal/filelock"
	"memodock/desktop/internal/update"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/vivaui/viva/app"
)

func init() { runtime.LockOSThread() }

type preferences struct {
	AutoSyncAgents bool
	Theme          string
}

type serviceInfo struct {
	preferences
	APIBaseURL, AuthToken, DataDir, Version string
	Port                                    int
}

type packet = backend.Reply

// 兼容既有客户端保存的入口，只能转交本应用内固定的 Stdio 服务。
func stdioMode(args []string, resources string) bool {
	return len(args) >= 2 && (args[1] == "--stdio" || filepath.Clean(args[1]) == filepath.Join(resources, "mcp", "index.cjs"))
}

// 默认安装卷可能忽略文件名大小写，只有命令行链接才转到短命令入口。
func agentCLIEntry(args []string) bool {
	if !strings.EqualFold(filepath.Base(args[0]), "memodock") ||
		len(args) > 1 && (args[1] == "--project" || args[1] == "--stdio") {
		return false
	}
	path, err := exec.LookPath(args[0])
	if err != nil {
		return false
	}
	_, err = os.Readlink(path)
	return err == nil
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--agent-cli" {
		os.Exit(backend.AgentCLI(os.Args[2:], os.Stdin, os.Stdout, os.Stderr))
	}
	if runtime.GOOS == "windows" && len(os.Args) == 2 && os.Args[1] == "--remove-agent-cli" {
		if err := uninstallCLI(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	// Mac入口直接链接桌面程序，原位升级时只需原有主程序的执行权限。
	if runtime.GOOS == "darwin" && agentCLIEntry(os.Args) {
		os.Exit(backend.AgentCLI(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
	}
	if len(os.Args) == 2 && os.Args[1] == backend.PDFReaderFlag {
		os.Exit(backend.PDFReader())
	}
	// 由Trae的本机钩子启动时不初始化窗口、后台服务或HTTP监听。
	if len(os.Args) == 2 && os.Args[1] == backend.TraeHookFlag {
		exe, err := os.Executable()
		if err == nil {
			err = backend.CaptureTrae(exe, os.Stdin)
		}
		if errors.Is(err, os.ErrPermission) {
			fmt.Fprintln(os.Stderr, "MemoDock 收录被拒，请检查 ~/.trae-cn/memodock 的沙箱写入权限。Permission denied. Check sandbox write access to ~/.trae-cn/memodock.")
		} else if err != nil {
			fmt.Fprintln(os.Stderr, "MemoDock could not archive the local Trae event.")
		}
		return
	}
	if err := run(); err != nil {
		if errors.Is(err, context.Canceled) {
			return
		}
		fmt.Fprintln(os.Stderr, err)
		if os.Getenv("MEMODOCK_UPDATE_STATUS") == "" && (len(os.Args) < 2 || (os.Args[1] != "--stdio" && os.Args[1] != "--project" && os.Args[1] != update.Mode && filepath.Base(os.Args[1]) != "index.cjs")) {
			alert(err.Error())
		}
		os.Exit(1)
	}
}

func run() (runErr error) {
	if len(os.Args) == 3 && os.Args[1] == "--project" && os.Args[2] == "--help" {
		return backend.ProjectCLI("", "", os.Args[2:], os.Stdin, os.Stdout)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	contents := filepath.Dir(exe)
	if runtime.GOOS == "darwin" {
		contents = filepath.Dir(contents)
	}
	resources := filepath.Join(contents, "Resources")
	assets := filepath.Join(resources, "assets")
	if runtime.GOOS == "darwin" && filepath.Base(filepath.Dir(exe)) == "dist" {
		resources = filepath.Dir(exe)
		assets = filepath.Join(resources, "native-assets")
	}
	location, err := backend.OpenLocation()
	if err != nil {
		return err
	}
	defer location.Close()
	dir := location.Directory
	if len(os.Args) >= 2 && os.Args[1] == "--project" {
		return backend.ProjectCLI(dir, exe, os.Args[2:], os.Stdin, os.Stdout)
	}
	updateStatus := os.Getenv("MEMODOCK_UPDATE_STATUS")
	if updateStatus == update.Probe {
		if err := update.CheckProbe(exe, dir); err != nil {
			return err
		}
	} else if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if stdioMode(os.Args, resources) {
		return backend.Stdio(dir, exe, os.Stdin, os.Stdout)
	}
	if len(os.Args) == 2 && os.Args[1] == update.Mode {
		return update.Apply(exe, dir, os.Stdin)
	}
	if runtime.GOOS == "windows" && updateStatus != "" {
		go update.CleanupAssistant(exe)
	}
	if updateStatus == "" {
		guard, err := filelock.Open(filepath.Join(dir, "update.lock"))
		if err != nil {
			return err
		}
		available, err := filelock.Try(guard)
		guard.Close()
		if err != nil || !available {
			return err
		}
	}
	lock, err := filelock.Open(filepath.Join(dir, "desktop.lock"))
	if err != nil {
		return err
	}
	defer lock.Close()
	acquired, err := filelock.Try(lock)
	if err != nil {
		return err
	}
	if !acquired {
		var pid int
		if _, err := fmt.Fscan(lock, &pid); err == nil && pid > 0 {
			raise(pid)
		}
		return nil
	}
	if err := lock.Truncate(0); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(lock, os.Getpid()); err != nil {
		return err
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	m := &model{assets: assets, pending: make(map[int64]callback), ctx: ctx, connected: make(chan struct{}), client: &http.Client{
		Transport:     &http.Transport{ResponseHeaderTimeout: 5 * time.Minute},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	preferred := app.PreferredLanguages()
	m.preferredLanguages = preferred
	if updateStatus != update.Probe {
		m.location = location
	}
	m.applyLanguage()
	layoutErr := m.loadLayout(dir)
	m.applyLanguage()
	m.requests = make(chan []byte, 64)
	stopped := make(chan struct{})
	messages := make(chan packet, 8)
	go func() {
		defer close(stopped)
		defer close(messages)
		if err := backend.Run(ctx, dir, exe, pageSize, m.requests, messages); err != nil {
			fmt.Fprintln(os.Stderr, tr("本地服务退出"), err)
		}
	}()
	defer func() {
		cancel()
		m.client.CloseIdleConnections()
		<-stopped
		if runErr == nil && m.moveTo != "" {
			// 迁移触发的是正常启动，不能继承上一次升级的探测和回退状态。
			if err := errors.Join(os.Unsetenv("MEMODOCK_UPDATE_STATUS"), os.Unsetenv("MEMODOCK_UPDATE_FOLDER")); err != nil {
				runErr = err
				return
			}
			if err := location.Move(m.moveTo); err != nil {
				runErr = fmt.Errorf("%s\n%w", tr("目录迁移未完成，原库保留。"), err)
				return
			}
			restart := exec.Command(exe)
			if err := restart.Start(); err != nil {
				runErr = fmt.Errorf("%s\n%w", tr("迁移已完成，请手动重新打开记忆坞。"), err)
				return
			}
			runErr = restart.Process.Release()
		}
	}()

	// 应用图标解析与本地库就绪并行进行，渲染仍在主线程上执行。
	if err := m.loadAssets(); err != nil {
		return err
	}
	waitReady := func() (packet, error) {
		select {
		case msg, ok := <-messages:
			if ctx.Err() != nil {
				return packet{}, ctx.Err()
			}
			if ok {
				return msg, nil
			}
			return msg, errors.New(tr("本地服务未能启动，请检查数据目录权限及其他正在运行的版本。"))
		case <-time.After(45 * time.Second):
			return packet{}, errors.New(tr("本地服务启动超时，请检查数据目录。"))
		}
	}
	initial, err := waitReady()
	if err != nil {
		return err
	}
	preview := initial.Event == "initial"
	if preview {
		var data struct {
			preferences
			Stats         stats
			Conversation  detail
			Total, Offset int
			IDs           []string
			Items         []summary
		}
		if err := json.Unmarshal(initial.Data, &data); err != nil {
			return err
		}
		m.service.preferences = data.preferences
		m.service.DataDir = dir
		m.stats, m.reader, m.selected = data.Stats, data.Conversation, data.Conversation.ID
		m.total, m.rows = data.Total, data.Items
		if data.IDs != nil {
			m.chatView.ids, m.chatView.start = data.IDs, data.Offset
		}
	} else if err := m.connect(initial); err != nil {
		return err
	}
	m.adminState.settings.readOnlyApp = update.ReadOnlyLocation(exe)
	m.applyLayout()
	defer func() {
		if err := m.flushLayout(); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	}()
	return app.RunApplication(func(application *app.Application) error {
		m.application = application
		m.delivery = application.Delivery()
		if err := m.open(); err != nil {
			return err
		}
		m.fail(layoutErr)
		if layoutErr == nil && updateStatus == "" && m.adminState.settings.readOnlyApp {
			m.notice(readOnlyHint(true))
		}
		if updateStatus != "" {
			go func() {
				select {
				case <-ctx.Done():
					return
				case <-m.connected:
					m.post(func() {
						if updateStatus == update.Probe {
							ready := update.ReadyPath(dir, os.Getpid())
							file, err := os.OpenFile(ready, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
							if err == nil {
								_, err = file.WriteString(m.service.Version)
								err = errors.Join(err, file.Close())
							}
							if err != nil {
								application.Quit()
								return
							}
							go m.awaitUpgrade(ready, location)
						} else {
							m.notice(tr(update.RollbackMessage(updateStatus)))
						}
					})
				}
			}()
		}
		go func() {
			if preview {
				msg, err := waitReady()
				m.post(func() {
					if err == nil {
						err = m.connect(msg)
					}
					if err != nil {
						if errors.Is(err, context.Canceled) {
							return
						}
						if updateStatus == "" {
							alert(err.Error())
						}
						application.Quit()
					}
				})
				if msg.Event != "ready" {
					return
				}
			}
			for msg := range messages {
				m.post(func() { m.handle(msg) })
			}
			if ctx.Err() == nil {
				m.post(func() {
					alert(tr("本地服务意外退出，请重新打开MemoDock。"))
					application.Quit()
				})
			}
		}()
		go func() {
			<-ctx.Done()
			m.post(func() { application.Quit() })
		}()
		go m.watch()
		return nil
	})
}

func (m *model) connect(msg packet) error {
	var info serviceInfo
	if msg.Event != "ready" || json.Unmarshal(msg.Data, &info) != nil || info.Port < 1 || info.Port > 65535 ||
		info.APIBaseURL != "http://127.0.0.1:"+strconv.Itoa(info.Port) || info.AuthToken == "" {
		return errors.New(tr("本地服务未能启动，请检查数据目录权限及其他正在运行的版本。"))
	}
	m.service = info
	if os.Getenv("MEMODOCK_UPDATE_STATUS") == "" {
		m.recordRelease(false)
	}
	close(m.connected)
	return nil
}

func (m *model) post(fn func()) {
	m.delivery.Post(func() {
		fn()
		m.wake.Invalidate()
	})
}

func (m *model) send(raw []byte) bool {
	select {
	case m.requests <- raw:
		return true
	default:
		return false
	}
}

func (m *model) invoke(id int, method string, args ...any) {
	if args == nil {
		args = []any{}
	}
	data, _ := json.Marshal(map[string]any{"id": id, "method": method, "args": args})
	if !m.send(data) {
		m.syncing = false
		m.status = tr("服务繁忙，请稍后重试")
	}
}

func (m *model) handle(p packet) {
	if p.ID > 0 {
		m.dispatch(p)
		return
	}
	if p.ID == -1 {
		m.syncing = false
	}
	if p.Error != "" {
		m.notice(p.Error)
		return
	}
	switch p.Event {
	case "vaultChanged":
		var event struct {
			Pulled int
			Alert  bool
		}
		if json.Unmarshal(p.Data, &event) == nil {
			if event.Pulled > 0 {
				m.refreshSoon()
			}
			if event.Alert {
				m.notice(tr("跨设备同步未完成，请在设备互联中查看详情"))
			}
			if d := m.relayState.device; d != nil && d.route == "自动同步与备份" && d.vault.Enabled {
				m.vaultRequest("vault")
			} else if d != nil && d.route == "我的设备组" && d.State == "" && d.group.SyncEnabled && d.group.tab == "管理设备" {
				m.groupRequest("group", "")
			}
		}
	case "syncCompleted":
		var summary struct {
			TotalSynced int
			Results     []struct{ Errors []string }
		}
		if json.Unmarshal(p.Data, &summary) == nil {
			m.status = tr("暂无新对话")
			if summary.TotalSynced > 0 {
				m.status = fmt.Sprintf(tr("已同步 %d 条对话"), summary.TotalSynced)
			}
			failed := 0
			for _, source := range summary.Results {
				if len(source.Errors) > 0 {
					failed++
				}
			}
			if failed > 0 {
				m.status = fmt.Sprintf(tr("%d 个来源异常，请查看「导入与同步 → 本地同步」"), failed)
			}
		}
		m.refreshSoon()
	case "configChanged":
		m.applyConfig(p.Data)
	}
}

func (m *model) get(ctx context.Context, method, path string) (*http.Response, error) {
	return m.fetch(ctx, method, path, nil)
}

func (m *model) request(ctx context.Context, method, path string, target any) error {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	res, err := m.get(ctx, method, path)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	return json.NewDecoder(res.Body).Decode(target)
}

func (m *model) watch() {
	reconnect := false
	for m.ctx.Err() == nil {
		res, err := m.get(m.ctx, "GET", "/api/events")
		if err == nil {
			if reconnect {
				m.post(func() { m.refreshConfig(); m.refreshSoon() })
			}
			reader := bufio.NewReader(res.Body)
			for {
				line, err := reader.ReadString('\n')
				if err != nil {
					break
				}
				data, ok := strings.CutPrefix(line, "data: ")
				if !ok {
					continue
				}
				var update struct{ Type string }
				if json.Unmarshal([]byte(data), &update) != nil {
					continue
				}
				m.post(func() {
					m.adminChanged(update.Type)
					switch update.Type {
					case "config_changed":
						m.refreshConfig()
					case "backup_restored":
						m.refreshConfig()
						fallthrough
					case "sync_completed", "conversation_upserted", "conversation_deleted":
						m.refreshSoon()
						m.relayChanged()
					}
				})
			}
			res.Body.Close()
		}
		reconnect = true
		select {
		case <-m.ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
	}
}
