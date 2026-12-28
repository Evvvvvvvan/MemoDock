package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"memodock/desktop/backend"
	"memodock/desktop/internal/devicelink"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

type deviceScreen struct {
	*model
	driver *app.Driver
	click  func(string)
	wait   func()
	run    func(string)
}

func startDeviceScreen(t *testing.T, send bool) deviceScreen {
	var titles []string
	if send {
		titles = []string{"Atlas"}
	}
	s := newDeviceScreen(t, titles...)
	s.openView("relay", "")
	s.wait()
	s.run("设备互联")
	return s
}

// 每个窗口独立启动原生服务和临时归档；邀请仅在回环上生效，剪贴板由离屏驱动隔离。
func newDeviceScreen(t *testing.T, titles ...string) deviceScreen {
	return newDeviceScreenAt(t, t.TempDir(), titles...)
}

func newDeviceScreenAt(t *testing.T, dir string, titles ...string) deviceScreen {
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	s, err := backend.OpenStore(dir)
	check(err)
	_, err = s.SaveConfig(backend.M{"autoSyncAgents": false, "requirePairingToken": true})
	check(err)
	for _, title := range titles {
		_, err = s.Upsert(backend.M{"workspaceCwd": t.TempDir(), "platform": "codex", "title": title, "externalId": title, "messages": []backend.M{{"role": "user", "content": "本项目使用 LakeDB。"}}})
		check(err)
	}
	check(s.Close())
	m := &model{ctx: t.Context(), requests: make(chan []byte, 8), pending: map[int64]callback{}}
	replies := make(chan packet, 8)
	done := make(chan error, 1)
	go func() {
		defer close(done)
		done <- backend.Run(m.ctx, dir, "app", 20, m.requests, replies)
	}()
	t.Cleanup(func() {
		close(m.requests)
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	wait := func() {
		t.Helper()
		timeout := time.After(10 * time.Second)
		for len(m.pending) > 0 {
			select {
			case reply := <-replies:
				m.dispatch(reply)
				if reply.Error != "" {
					t.Fatal(reply.Error)
				}
			case err := <-done:
				t.Fatal("原生服务意外关闭", err)
			case <-timeout:
				t.Fatal("未收到原生服务响应")
			}
		}
	}
	page := ui.NewPage(ui.PageConfig{View: func() {
		switch m.pane {
		case "relay":
			ui.Row().Fill().Children(m.relayPage)
		case "device":
			ui.Row().Fill().Children(m.devicePage)
		}
	}})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 760, Height: 570}), nil)
	check(err)
	t.Cleanup(driver.Close)
	click := func(label string) {
		t.Helper()
		for _, delta := range []float32{0, 5000, -5000} {
			if delta != 0 {
				check(driver.Scroll(gfx.ScrollEvent{X: 365, Y: 300, DeltaY: delta, Precise: true}))
			}
			check(driver.Paint())
			for _, h := range driver.Snapshot().Hits {
				if h.IsLabel || h.Backdrop || h.Label != label {
					continue
				}
				b := h.Bounds
				if b.Y < 0 || b.Y+b.Height > 571 {
					continue
				}
				if b.Width < 1 || b.Height < 1 || b.X < 0 || b.X+b.Width > 761 {
					t.Fatal("控件越界", label, b)
				}
				check(driver.Click(b.X+b.Width/2, b.Y+b.Height/2))
				return
			}
		}
		t.Fatal("找不到控件", label)
	}
	run := func(label string) {
		t.Helper()
		click(tr(label))
		wait()
	}
	return deviceScreen{m, driver, click, wait, run}
}

func TestDevicePage(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer useEnglish.Store(useEnglish.Load())
	for _, english := range []bool{false, true} {
		useEnglish.Store(english)
		b := newDeviceScreen(t)
		b.openView("device", "")
		b.wait()
		receiver := b.relayState.device
		if receiver == nil || receiver.route != "我的设备组" || b.nextID != 1 {
			t.Fatal("空归档未直接打开设备组")
		}
		b.run("高级设置")
		address := deviceLoopback(t)
		receiver.group.name, receiver.group.listen, receiver.group.endpoint = "Hub", address, address
		b.run("建立并启动中心")
		b.run("邀请设备")
		b.click(tr("复制邀请"))
		a := newDeviceScreen(t, "Atlas", "Orbit")
		a.project, a.panel, a.errorText = "original", "review", "saved"
		a.hasDraft, a.draftBase, a.draft = true, "base", "edited"
		a.openView("device", "")
		a.wait()
		d := a.relayState.device
		a.run("高级设置")
		a.run("加入设备组")
		d.group.name = "Member"
		a.driver.SetClipboard(b.driver.Clipboard())
		a.click(tr("粘贴"))
		a.run("确认加入")
		a.run("组内发送")
		if d.group.Role != "member" || d.group.tab != "组内发送" || len(d.source.Projects) != 2 {
			t.Fatal("未从独立页进入组内发送或加载本机项目")
		}
		d.group.selected[receiver.group.ID] = true
		a.click("codex · " + d.source.Conversations[0].Title)
		a.click(tr("包含项目记忆"))
		a.run("局域网直连")
		a.run("我的设备组")
		if len(d.group.recipients()) != 0 || len(d.selected) != 0 || d.memories {
			t.Fatal("切换发送方式后仍保留收件人或发送内容")
		}
		b.run("自动同步与备份")
		if !receiver.vault.loaded || receiver.vault.Enabled || b.driver.Clipboard() != "" {
			t.Fatal("未独立读取同步状态或擅自开启同步")
		}
		b.run("局域网直连")
		b.run("发送")
		if receiver.mode != "发送" || receiver.source.Project != "" || receiver.errorText != "" {
			t.Fatal("空归档未显示发送指引")
		}
		b.run("接收")
		a.openView("device", "局域网直连")
		a.run("发送")
		if len(d.source.Projects) != 2 || len(d.source.Conversations) != 1 || len(d.source.Entries) != 0 {
			t.Fatal("发送页的项目和可选对话不符")
		}
		second := d.source.Projects[1].Key
		old := d.source.Conversations[0]
		a.click("codex · " + old.Title)
		a.click(tr("包含项目记忆"))
		if !d.selected[old.ID] || !d.memories {
			t.Fatal("发送前无法勾选对话和记忆")
		}
		d.query = "no matching conversation"
		a.click(tr("清除筛选"))
		if d.query != "" || !d.selected[old.ID] {
			t.Fatal("未能查看筛选外的发送内容")
		}
		a.click(tr("发送项目"))
		a.click(filepath.Base(second) + "   " + filepath.Dir(second))
		a.wait()
		if d.source.Project != second || len(d.source.Conversations) != 1 || d.source.Conversations[0].ID == old.ID || len(d.selected) != 0 || d.memories {
			t.Fatal("切换项目后仍带有旧项目的发送内容")
		}
		d.Addresses, d.address = []string{"127.0.0.1"}, "127.0.0.1"
		a.click("codex · " + d.source.Conversations[0].Title)
		a.run("创建邀请")
		a.click(tr("复制邀请"))
		a.openView("device", "")
		if a.relayState.device != d || d.State != "offering" || d.Invite == "" || a.driver.Clipboard() != d.Invite {
			t.Fatal("重复点击设备互联中断了有效邀请")
		}
		a.menuAction(2)
		a.menuAction(11)
		if a.pane != "device" || a.relayState.device != d || d.State != "offering" || d.Invite == "" || a.driver.Clipboard() != d.Invite {
			t.Fatal("取消快速命令中断了有效邀请")
		}
		receiver.target = t.TempDir()
		b.driver.SetClipboard(d.Invite)
		b.click(tr("粘贴"))
		b.run("连接并预览")
		if receiver.State != "preview" || len(receiver.Titles) != 1 || receiver.Titles[0] != d.source.Conversations[0].Title || receiver.Memories != 0 {
			t.Fatal("预览与切换后的项目不符")
		}
		b.menuAction(2)
		b.menuAction(11)
		if b.device != receiver || receiver.State != "preview" {
			t.Fatal("取消快速命令丢失了接收预览")
		}
		b.run("放弃预览")
		if b.pane != "device" || b.device == receiver || b.device.target != receiver.target || b.device.State != "" || b.device.route != "局域网直连" {
			t.Fatal("放弃预览应留在接收页并保留目标目录")
		}
		b.openView("import", "")
		b.wait()
		a.menuAction(2)
		a.runCommand("import")
		a.wait()
		if a.pane != "import" || b.pane != "import" || a.relayState.device != nil || b.relayState.device != nil || a.driver.Clipboard() != "" || d.Invite != "" {
			t.Fatal("离开设备页后仍保留邀请或预览")
		}
		a.openView("device", "局域网直连")
		a.menuAction(2)
		a.goBack()
		if a.pane != "device" || a.relayState.device == d || a.relayState.device.route != "局域网直连" || a.relayState.device.State != "" {
			t.Fatal("返回未恢复原标签或复用了旧会话")
		}
		a.goBack()
		if a.project != "original" || a.panel != "review" || a.errorText != "saved" || a.draft != "edited" || !a.editedDraft() {
			t.Fatal("独立设备页改动了项目接力的编辑状态")
		}
	}
}

func TestOneClickDeviceSync(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer useEnglish.Store(useEnglish.Load())
	for _, english := range []bool{false, true} {
		useEnglish.Store(english)
		host := newDeviceScreen(t, "Atlas")
		guestDir := t.TempDir()
		guest := newDeviceScreenAt(t, guestDir)
		for _, s := range []deviceScreen{host, guest} {
			s.openView("device", "")
			s.wait()
			if err := s.driver.Paint(); err != nil {
				t.Fatal(err)
			}
			visible := map[string]bool{}
			for _, h := range s.driver.Snapshot().Hits {
				if h.Bounds.Y >= 0 && h.Bounds.Y+h.Bounds.Height <= 570 && !h.Backdrop {
					visible[h.Label] = true
				}
			}
			if !visible[tr("一键开启同步")] || !visible[tr("我有邀请")] || visible[tr("连接地址")] || visible[tr("本机名称")] {
				t.Fatal("首次打开时应能直接开启或加入，无需滚动或填写网络配置")
			}
		}
		waitForLibrary := func(s deviceScreen) {
			t.Helper()
			for until := time.Now().Add(10 * time.Second); time.Now().Before(until); {
				s.groupRequest("group", "")
				s.wait()
				g := s.device.group
				if g.SyncProblem != "" || g.Problem != "" {
					t.Fatal("设备同步失败", g.SyncProblem, g.Problem)
				}
				if g.SyncEnabled && !g.SyncRunning && g.SyncLast != "" {
					return
				}
				time.Sleep(20 * time.Millisecond)
			}
			t.Fatal("等待首次同步超时")
		}
		// 常规测试只在回环地址建组，自动选网和空闲端口另由后端测试覆盖。
		host.run("高级设置")
		g := &host.device.group
		address := deviceLoopback(t)
		g.name, g.listen, g.endpoint = "Atlas", address, address
		host.click(tr("在本机托管组内加密备份"))
		host.run("建立并启动中心")
		host.run("自动同步与备份")
		host.run("设备组中心")
		host.run("生成恢复码")
		host.click(tr("我已妥善保存这份恢复码"))
		host.run("保存并开始同步")
		host.run("我的设备组")
		waitForLibrary(host)
		host.run("添加同步设备")
		host.click(tr("复制同步邀请"))
		invite := host.driver.Clipboard()
		if !strings.HasPrefix(invite, "MD3/") || !host.driver.ClipboardSensitive() {
			t.Fatal("同步邀请未复制到敏感剪贴板")
		}
		guest.run("我有邀请")
		guest.device.busy = "join"
		guest.goBack()
		if guest.device == nil || guest.device.group.setup != "我有邀请" {
			t.Fatal("配对尚未完成时不能退出加入页")
		}
		guest.device.busy = ""
		// 用未监听的回环端口触发真实连接失败，备用网盘应在用户选择并授权后才启用。
		fields := strings.Split(invite, "/")
		fields[1] = base64.RawURLEncoding.EncodeToString([]byte(deviceLoopback(t)))
		guest.driver.SetClipboard(strings.Join(fields, "/"))
		guest.click(tr("粘贴"))
		guest.run("加入并同步")
		gd := guest.device
		if !gd.group.showCloud || gd.group.Role != "" || gd.group.SyncEnabled || gd.group.CloudKind != "" || gd.errorText == "" {
			t.Fatal("直连失败后未提示网盘授权，或未经授权已加入设备组")
		}
		for _, file := range []string{"device-group.json", "device-sync.json"} {
			if _, err := os.Stat(filepath.Join(guestDir, file)); !os.IsNotExist(err) {
				t.Fatal("用户授权前不应写入配对或同步配置", file, err)
			}
		}
		guest.run("WebDAV")
		v := &gd.group.standby
		if v.kind != "webdav" {
			t.Fatal("未切换到备用网盘授权表单")
		}
		v.path, v.user, v.password = "https://example.invalid/dav", "atlas", "sample"
		guest.driver.SetClipboard(invite)
		guest.click(tr("粘贴"))
		if gd.code != invite || gd.group.showCloud || gd.errorText != "" || v.path != "" || v.user != "" || v.password != "" {
			t.Fatal("更换邀请后仍沿用旧网盘授权表单或连接错误")
		}
		guest.run("加入并同步")
		if guest.device.code != "" || guest.device.group.Role != "member" || guest.device.group.Name == "" || !guest.device.group.SyncEnabled {
			t.Fatal("加入后未自动启用同步或仍显示邀请")
		}
		waitForLibrary(guest)
		g.capacity = 1 << 30
		host.run("刷新")
		if g.capacity != 1<<30 {
			t.Fatal("刷新覆盖了编辑中的托管上限")
		}
		if len(g.Peers) != 2 || g.Invite != "" || host.driver.Clipboard() != "" {
			t.Fatal("领取后未更新设备列表或未清除邀请")
		}
		guest.run("管理同步")
		if v := guest.device.vault; !v.Enabled || v.Kind != "group" || v.Pulled != 1 || v.key != "" || v.PullOnly || v.PushOnly {
			t.Fatal("新设备未接收示例对话，或回显了恢复码")
		}
		guest.openView("relay", "")
		guest.wait()
		if len(guest.board.Conversations) != 1 || guest.board.Conversations[0].Title != "Atlas" {
			t.Fatal("无法在新设备的项目里读回已同步对话")
		}
		host.run("添加同步设备")
		host.run("撤销邀请")
		if g.Invite != "" {
			t.Fatal("未撤销后续同步邀请")
		}
		checkDeviceInternetStop(t, waitForLibrary)
	}
}

func checkDeviceInternetStop(t *testing.T, waitForLibrary func(deviceScreen)) {
	t.Helper()
	// 载入仅监听回环的自动中心，切换公网授权不会触发真实网卡绑定或网关映射。
	dir := t.TempDir()
	addr := deviceLoopback(t)
	cfg, err := devicelink.Create("Atlas", addr, addr)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Auto, cfg.StorageLimit = true, devicelink.DefaultVaultLimit
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "device-group.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	s := newDeviceScreenAt(t, dir)
	s.openView("device", "")
	s.wait()
	s.run("自动同步与备份")
	s.run("设备组中心")
	s.run("生成恢复码")
	s.click(tr("我已妥善保存这份恢复码"))
	s.run("保存并开始同步")
	s.run("我的设备组")
	waitForLibrary(s)
	s.groupRequest("internet", "on")
	s.wait()
	s.click(tr("复制同步邀请"))
	g := &s.device.group
	if !g.Internet || g.Invite == "" || g.Invite != s.driver.Clipboard() {
		t.Fatal("开启跨网后未获得同步邀请")
	}
	s.run("停止公网访问")
	s.run("刷新")
	if g.Internet || g.Invite != "" || g.Expires != "" || s.driver.Clipboard() != "" || !g.SyncEnabled {
		t.Fatal("停止公网访问后仍有公开授权或邀请，或误停组内同步")
	}
	s.groupRequest("internet", "on")
	s.wait()
	s.run("管理同步")
	s.vaultRequest("vaultStop")
	s.wait()
	s.run("我的设备组")
	if g.Internet || g.SyncEnabled || g.Expires != "" || g.Role != "host" {
		t.Fatal("停止组内同步后应保留本机设备组，并关闭公网访问和同步邀请")
	}
}

func TestDevicePanel(t *testing.T) {
	defer useEnglish.Store(useEnglish.Load())
	for _, english := range []bool{false, true} {
		t.Run(fmt.Sprint(english), func(t *testing.T) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			useEnglish.Store(english)
			a, b := startDeviceScreen(t, true), startDeviceScreen(t, false)
			checkDeviceDirect(t, a, b)
			c := checkDeviceGroup(t, a, b)
			checkDeviceVault(t, a, b, c)
		})
	}
}

func checkDeviceDirect(t *testing.T, a, b deviceScreen) {
	sender, receiver := a.relayState.device, b.relayState.device
	if sender == nil || receiver == nil || sender.mode != "发送" || receiver.mode != "接收" {
		t.Fatal("已有项目和空归档未显示预期操作")
	}
	sender.Addresses, sender.address = []string{"127.0.0.1"}, "127.0.0.1"
	a.hasDraft, a.draftBase, a.draft = true, "base", "edited"
	a.click(tr("我的设备组"))
	a.wait()
	if sender.route != "我的设备组" || sender.group.Role != "" {
		t.Fatal("未切换模式或未经明确发送已传输")
	}
	a.click(tr("局域网直连"))
	if sender.route != "局域网直连" {
		t.Fatal("未切回局域网直连")
	}
	a.click("codex · Atlas")
	a.click(tr("包含项目记忆"))
	a.click(tr("创建邀请"))
	a.wait()
	if sender.State != "offering" || sender.Chats != 1 || sender.Memories != 1 {
		t.Fatal("邀请没有同时包含所选对话和记忆")
	}
	a.click(tr("复制邀请"))
	if !a.driver.ClipboardSensitive() || a.driver.Clipboard() != sender.Invite || sender.Invite == "" {
		t.Fatal("复制邀请未使用敏感剪贴板")
	}
	receiver.target = t.TempDir()
	b.driver.SetClipboard(a.driver.Clipboard())
	b.click(tr("粘贴"))
	b.click(tr("连接并预览"))
	b.wait()
	if receiver.State != "preview" || receiver.code != "" || receiver.Chats != 1 || receiver.Memories != 1 || len(receiver.Titles) != 1 || receiver.Titles[0] != "Atlas" {
		t.Fatal("预览与发送范围不符或邀请未清除")
	}
	for until := time.Now().Add(3 * time.Second); sender.State == "offering" && time.Now().Before(until); {
		a.deviceRequest("status")
		a.wait()
	}
	if sender.State != "sent" || sender.Invite != "" || a.driver.Clipboard() != "" {
		t.Fatal("接收后未关闭邀请")
	}
	a.click(tr("完成"))
	if a.draft != "edited" || !a.editedDraft() {
		t.Fatal("设备互联影响了原有手写稿")
	}
	// 请求已经发出、界面尚未收到邀请时立即离开，回包也要触发撤销。
	a.click(tr("设备互联"))
	a.wait()
	sender = a.relayState.device
	sender.Addresses, sender.address = []string{"127.0.0.1"}, "127.0.0.1"
	a.click("codex · Atlas")
	a.click(tr("创建邀请"))
	offerID := a.nextID
	a.click(tr("返回"))
	a.wait()
	if a.nextID != offerID+1 || a.relayState.device != nil || sender.Invite != "" {
		t.Fatal("离开面板后未撤销晚到的邀请")
	}
	b.click(tr("确认融合"))
	b.wait()
	if receiver.State != "merged" || receiver.Added != 1 || receiver.Pending != 1 {
		t.Fatal("未显示融合结果")
	}
	b.click(tr("完成"))
	b.wait()
	if b.project != receiver.target || len(b.board.Proposals) != 1 || len(b.board.Conversations) != 2 {
		t.Fatal("返回后未读到接收项目、原文和待审核记忆")
	}
	for _, c := range b.board.Conversations {
		if !c.Imported {
			t.Fatal("接收内容可再次转发")
		}
	}
}

func deviceLoopback(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	return address
}

func checkDeviceGroup(t *testing.T, a, b deviceScreen) deviceScreen {
	// 三台设备共用私有中心，一端接收重复记录，另一端先放弃预览再重新领取。
	a.run("设备互联")
	b.run("设备互联")
	c := startDeviceScreen(t, false)
	for _, client := range []deviceScreen{a, b, c} {
		client.run("我的设备组")
		client.run("高级设置")
	}
	address := deviceLoopback(t)
	hub := &a.relayState.device.group
	hub.name, hub.listen, hub.endpoint = "Atlas hub", address, address
	if hub.hostStorage || hub.capacity != devicelink.DefaultVaultLimit {
		t.Fatal("中心创建前未默认关闭备份托管或容量缺失")
	}
	a.click(tr("在本机托管组内加密备份"))
	if !hub.hostStorage {
		t.Fatal("无法显式选择备份托管")
	}
	a.click(tr("在本机托管组内加密备份"))
	a.run("建立并启动中心")
	if hub.Role != "host" || hub.ID == "" || hub.Problem != "" || hub.StorageEnabled || hub.StorageLimit != 0 {
		t.Fatal("中心未启动", hub.Problem)
	}
	a.run("邀请设备")
	old := hub.Invite
	a.run("刷新")
	if hub.Invite == "" || hub.Invite != old {
		t.Fatal("刷新丢失仍在有效期内的邀请")
	}
	a.run("撤销邀请")
	if hub.Invite != "" {
		t.Fatal("撤销后仍显示邀请")
	}
	a.run("邀请设备")
	old = hub.Invite
	a.run("组内发送")
	if _, err := devicelink.Join(t.Context(), "old", old); err == nil || hub.Invite != "" {
		t.Fatal("离开管理页仍可使用邀请")
	}
	a.run("管理设备")
	for i, member := range []deviceScreen{b, c} {
		a.run("邀请设备")
		a.click(tr("复制邀请"))
		member.click(tr("加入设备组"))
		g := &member.relayState.device.group
		g.name = fmt.Sprintf("Atlas-%d", i)
		member.driver.SetClipboard(a.driver.Clipboard())
		member.click(tr("粘贴"))
		member.run("确认加入")
		if g.Role != "member" || g.Problem != "" || member.relayState.device.code != "" {
			t.Fatal("设备未加入中心或未清除邀请", g.Problem)
		}
		a.run("刷新")
	}
	if len(hub.Peers) != 3 {
		t.Fatal("设备列表与注册数量不符")
	}
	a.click(tr("组内发送"))
	for _, p := range hub.Peers {
		if p.ID != hub.ID {
			a.click(p.Name + " · " + short(p.ID, 8))
		}
	}
	a.click("codex · Atlas")
	a.click(tr("包含项目记忆"))
	a.run(fmt.Sprintf(tr("发送到 %d 台设备"), 2))
	if a.relayState.device.State != "offering" {
		t.Fatal("未创建组内传输")
	}
	for _, member := range []deviceScreen{b, c} {
		member.run("刷新")
		member.click(tr("收件箱"))
		d := member.relayState.device
		if len(d.group.Inbox) != 1 {
			t.Fatal("收件箱缺少传输")
		}
		expires, err := time.Parse(time.RFC3339Nano, d.group.Inbox[0].Expires)
		if err != nil || a.relayState.device.Expires != expires.UTC().Format("2006-01-02T15:04:05.000Z") {
			t.Fatal("发送端与中心的撤回截止时间不一致")
		}
		if member.model == c.model {
			d.target = t.TempDir()
			member.run("预览")
			member.run("放弃预览")
			member.run("设备互联")
			member.run("我的设备组")
			member.click(tr("收件箱"))
			d = member.relayState.device
			d.target = t.TempDir()
		}
		member.run("预览")
		member.run("确认融合")
		if d.State != "merged" || d.Problem != "" || member.model == b.model && d.Duplicates != 2 || member.model == c.model && (d.Added != 1 || d.Pending != 1) {
			t.Fatal("组内融合未按本机已有内容去重", d.Problem)
		}
		member.run("完成")
	}
	a.deviceRequest("status")
	a.wait()
	if a.relayState.device.State != "sent" {
		t.Fatal("未读回全部成员处理结果")
	}
	a.run("完成")

	// 预览期间撤回后，收件端不能再次提交失效的确认。
	for _, client := range []deviceScreen{a, b} {
		client.run("设备互联")
		client.run("我的设备组")
	}
	a.run("组内发送")
	target := &b.relayState.device.group
	a.click(target.Name + " · " + short(target.ID, 8))
	a.click("codex · Atlas")
	a.run("发送到 1 台设备")
	b.run("刷新")
	b.run("收件箱")
	b.run("预览")
	a.run("取消发送")
	b.run("确认融合")
	if d := b.relayState.device; d.State != "closed" || d.Problem == "" {
		t.Fatal("已撤回的预览未关闭或缺少原因")
	}
	b.run("完成")
	return c
}

func checkDeviceVault(t *testing.T, a, b, c deviceScreen) {
	waitForSync := func(s deviceScreen) {
		t.Helper()
		v := &s.relayState.device.vault
		for until := time.Now().Add(10 * time.Second); v.Running && time.Now().Before(until); {
			time.Sleep(20 * time.Millisecond)
			s.vaultRequest("vault")
			s.wait()
		}
		if !v.Enabled || v.Problem != "" || v.Running || v.Last == "" || v.key != "" || v.password != "" {
			t.Fatal("同步未完成或恢复码未清理", v.Problem)
		}
	}
	a.run("设备互联")
	a.run("我的设备组")
	a.run("开启托管")
	hub := &a.relayState.device.group
	if !hub.StorageEnabled || hub.StorageLimit != devicelink.DefaultVaultLimit {
		t.Fatal("手动开启托管失败")
	}
	hub.capacity = 1 << 30
	a.run("保存上限")
	if hub.StorageLimit != hub.capacity || hub.StorageLimit != 1<<30 {
		t.Fatal("未保存托管上限")
	}
	a.run("自动同步与备份")
	a.click("WebDAV")
	source := &a.relayState.device.vault
	if source.kind != "webdav" {
		t.Fatal("无法选择WebDAV")
	}
	a.click(tr("加密链接"))
	if source.kind != "url" {
		t.Fatal("无法选择加密链接")
	}
	a.click(tr("同步文件夹"))
	root := t.TempDir()
	source.path = root
	a.click(tr("仅备份"))
	a.run("生成恢复码")
	a.click(tr("复制恢复码"))
	key := a.driver.Clipboard()
	if len(key) != 43 || !a.driver.ClipboardSensitive() {
		t.Fatal("恢复码复制异常")
	}
	a.click(tr("我已妥善保存这份恢复码"))
	a.run("保存并开始同步")
	waitForSync(a)
	a.run("刷新")
	if !source.PushOnly || source.Pushed != 1 || a.driver.Clipboard() != "" {
		t.Fatal("本机未生成首份加密备份，或恢复码仍在剪贴板")
	}
	other := startDeviceScreen(t, false)
	other.run("自动同步与备份")
	target := &other.relayState.device.vault
	target.path = root
	other.click(tr("仅拉取"))
	other.click(tr("恢复码"))
	if err := other.driver.Type(key); err != nil {
		t.Fatal(err)
	}
	other.click(tr("我已妥善保存这份恢复码"))
	other.run("保存并开始同步")
	waitForSync(other)
	if !target.PullOnly || target.Pulled != 1 {
		t.Fatal("新设备未接收归档")
	}
	other.run("立即同步")
	waitForSync(other)
	if target.Pulled != 0 || target.Pushed != 0 {
		t.Fatal("重复同步再次写入")
	}
	other.run("返回")
	other.relayEnter()
	other.wait()
	if len(other.board.Conversations) != 1 || other.board.Conversations[0].Title != "Atlas" {
		t.Fatal("项目接力未读回加密同步的对话")
	}

	// 中心只负责存储密文；两台成员分别写入自己的索引，再读取另一台的归档。
	for _, member := range []deviceScreen{b, c} {
		member.run("设备互联")
		member.run("自动同步与备份")
		member.click(tr("设备组中心"))
		member.relayState.device.vault.key = key
		member.click(tr("我已妥善保存这份恢复码"))
		member.run("保存并开始同步")
		waitForSync(member)
		if member.relayState.device.vault.Pushed != 2 {
			t.Fatal("双向同步未上传两段独立归档")
		}
	}
	b.run("立即同步")
	waitForSync(b)
	if b.relayState.device.vault.Pulled != 2 || c.relayState.device.vault.Pulled != 2 {
		t.Fatal("成员未完成双向拉取")
	}
	c.run("立即同步")
	waitForSync(c)
	if v := c.relayState.device.vault; v.Pushed != 0 || v.Pulled != 0 {
		t.Fatalf("重复同步没有收敛，上传%d段、拉取%d段", v.Pushed, v.Pulled)
	}
	a.run("我的设备组")
	if hub.StorageBytes <= 0 || hub.StorageLimit != 1<<30 {
		t.Fatal("中心未显示组内密文占用")
	}
	a.groupRequest("storage", "")
	a.wait()
	if hub.StorageEnabled || len(hub.Peers) != 3 {
		t.Fatal("停止托管未生效或影响了设备注册")
	}
}
