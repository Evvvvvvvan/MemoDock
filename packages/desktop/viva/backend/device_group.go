package backend

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"memodock/desktop/internal/devicelink"
)

type deviceGroup struct {
	mu             sync.Mutex
	cfg            *devicelink.Config
	hub            *devicelink.Hub
	stop           func()
	problem        error
	storageProblem error
	network        groupNetwork
	cloudCancel    context.CancelFunc
	cloudIssue     string
	savedRoutes    []string
	saveIssue      string
	joinMu         sync.Mutex
	cancelJoin     context.CancelFunc
}

var errGroup = errors.New("请先建立或加入设备组")

func (g *deviceGroup) current() *devicelink.Config {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.cfg
}

func (s *service) groupPath() string {
	return filepath.Join(s.Dir, "device-group.json")
}

func (s *service) groupVault(id string) string {
	return filepath.Join(s.Dir, "device-vault", id)
}

func (s *service) startGroup(c *devicelink.Config) error {
	g := &s.group
	if c.Listen != "" {
		hub, stop, err := c.Start(func(members []devicelink.Member, limit int64) error {
			// 由中心串行提交。运行中的客户端配置不可变，避免成员入组与心跳互相等待。
			next := *c
			next.Members = members
			next.StorageLimit = limit
			return writeAtomic(s.groupPath(), []byte(jsonText(next)))
		})
		if err != nil {
			return err
		}
		// 备份目录暂时不可用时，注册、撤销与临时收发仍可继续。
		g.storageProblem = nil
		if c.StorageLimit > 0 {
			g.storageProblem = hub.ConfigureVault(s.groupVault(c.ID), c.StorageLimit)
		}
		g.hub = hub
		g.stop = func() {
			g.network.reset()
			g.stopCloudPairing()
			stop()
		}
	}
	g.cfg = c
	g.savedRoutes = append([]string{c.Endpoint}, c.Extra...)
	g.saveIssue = ""
	s.refreshRoutes()
	return nil
}

func (s *service) loadGroup() {
	g := &s.group
	g.mu.Lock()
	defer g.mu.Unlock()
	raw, err := os.ReadFile(s.groupPath())
	if os.IsNotExist(err) {
		return
	}
	var c devicelink.Config
	if err != nil || json.Unmarshal(raw, &c) != nil || !memoryMatch(`^[A-Z2-7]{26}$`, c.ID) || !devicelink.ValidName(c.Name) || len(c.Token) < 22 || len(c.Pin) != 32 {
		g.problem = errors.New("无法读取设备组配置，请检查本机配置文件")
		return
	}
	g.cfg = &c
	g.problem = s.restartGroup(&c)
}

func (s *service) deviceSchedule() {
	tick := time.NewTicker(20 * time.Second)
	defer tick.Stop()
	defer func() {
		g := &s.group
		g.mu.Lock()
		defer g.mu.Unlock()
		if g.stop != nil {
			g.stop()
		}
	}()
	for {
		g := &s.group
		g.mu.Lock()
		s.retryGroupListener()
		s.refreshRoutes()
		c := g.cfg
		g.mu.Unlock()
		if c != nil && c.Listen == "" {
			// 离线后下一次心跳自动重连，界面刷新时显示实际连接结果。
			if _, err := c.List(s.ctx); err == nil {
				s.saveMemberRoutes(c)
			}
		}
		select {
		case <-s.ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// 启动时网络未就绪或端口临时占用，只重试已配对的地址，避免其他设备的邀请和配置失效。
func (s *service) retryGroupListener() {
	g := &s.group
	if g.problem != nil && g.cfg != nil && g.cfg.Listen != "" && g.hub == nil && g.stop == nil && s.ctx.Err() == nil {
		g.problem = s.restartGroup(g.cfg)
	}
}

func groupDeviceName() string {
	platform := "MemoDock"
	switch runtime.GOOS {
	case "darwin":
		platform = "Mac"
	case "windows":
		platform = "Windows"
	}
	return platform + "-" + rand.Text()[:6]
}

func (s *service) setupGroup(ctx context.Context, req M, limit int64, address func() string) (string, error) {
	g := &s.group
	if g.cfg != nil || g.problem != nil {
		return "", errors.New("已有设备组配置，请先退出")
	}
	if _, err := s.readConfig(); err != nil {
		return "", err
	}
	automatic, host := req["automatic"] == true, req["type"] == "host"
	save := writeAtomic
	if automatic {
		// 在消耗邀请前检查同步设置，配对期间若出现其他配置，落盘时也不覆盖。
		s.vault.mu.Lock()
		defer s.vault.mu.Unlock()
		if err := s.checkNewVault(); err != nil {
			return "", err
		}
		save = publishSession
	}
	name := strings.TrimSpace(str(req["name"]))
	if automatic || !host && req["autoName"] == true {
		name = groupDeviceName()
	}
	var c *devicelink.Config
	var key []byte
	syncConfig := &vaultConfig{Kind: "group"}
	var err error
	switch {
	case automatic && host:
		ip := address()
		public := req["internet"] == true
		if public && ip == "" {
			if ips := groupAddresses(true); len(ips) > 0 {
				ip = ips[0]
			}
		}
		if ip == "" {
			return "", errors.New("未找到可用的局域网地址，请连接 Wi-Fi 或有线网络后重试")
		}
		if public {
			c, err = devicelink.CreatePublicAuto(name, ip)
			g.network.public = err == nil
		} else {
			c, err = devicelink.CreateAuto(name, ip)
		}
		limit = devicelink.DefaultVaultLimit
		key = make([]byte, 32)
		rand.Read(key)
	case automatic:
		code := str(req["invite"])
		c, key, err = devicelink.JoinSync(ctx, name, code)
		if devicelink.IsUnreachable(err) && truth(req["cloudKind"]) {
			if err = syncConfig.setStandby(s.Dir, req); err != nil {
				return "", err
			}
			store, e := syncConfig.pairStore(s.Dir)
			if e != nil {
				return "", e
			}
			c, key, err = cloudJoin(ctx, store, name, code)
		}
	case host:
		c, err = devicelink.Create(name, str(req["listen"]), str(req["endpoint"]))
	default:
		c, err = devicelink.Join(ctx, name, str(req["invite"]))
	}
	if err != nil {
		return "", err
	}
	c.StorageLimit = limit
	if err = s.startGroup(c); err != nil {
		g.network.reset()
		return "", err
	}
	var invite string
	if automatic && host {
		if g.storageProblem != nil {
			err = errors.New("备份托管未启动，请检查目录权限和磁盘空间后重新开启")
		} else {
			invite, err = c.SyncInvitation(g.hub, key)
		}
	}
	if err == nil {
		err = save(s.groupPath(), []byte(jsonText(c)))
	}
	if err == nil && automatic {
		syncConfig.Key = key
		if err = s.saveVault(syncConfig, save); err != nil {
			err = errors.Join(err, os.Remove(s.groupPath()))
		}
	}
	if err != nil {
		if g.stop != nil {
			g.stop()
		} else {
			_, leaveErr := c.Action(context.WithoutCancel(ctx), "leave", "")
			err = errors.Join(err, leaveErr)
		}
		g.stop, g.cfg, g.hub, g.storageProblem = nil, nil, nil, nil
		return "", err
	}
	return invite, nil
}

func (s *service) groupSyncState(result M) {
	v := &s.vault
	v.mu.Lock()
	defer v.mu.Unlock()
	enabled := v.groupSync(s.group.cfg)
	result["syncEnabled"], result["syncRunning"] = enabled, enabled && v.running
	result["otherSync"] = !enabled && (v.cfg != nil || v.problem != "")
	result["syncLast"], result["syncProblem"] = "", ""
	if enabled {
		result["cloudKind"] = v.cfg.CloudKind
		result["viaCloud"] = v.viaCloud
		result["syncLast"] = v.success
		if v.problem == errStandbyWaiting.Error() && result["unreachable"] == true {
			result["problem"] = nil
			result["syncProblem"] = v.problem
		} else if v.problem != "" {
			result["syncProblem"] = "上次同步未完成，请在自动同步与备份中检查"
		} else if v.viaCloud && result["unreachable"] == true {
			result["problem"] = nil
			result["storageEnabled"] = true
		} else if result["storageEnabled"] == false {
			result["syncProblem"] = "中心未开启备份托管，请在中心的管理设备页开启"
		} else if result["problem"] != nil {
			result["syncProblem"] = "无法连接设备中心，请检查地址、证书和网络"
		}
	}
}

func (s *service) syncInvitation() (string, error) {
	v := &s.vault
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.groupSync(s.group.cfg) {
		return "", errors.New("请先开启设备组双向同步")
	}
	// 单条归档缺附件等错误仍在同步状态中提示，不阻断已启用托管的中心邀请其他设备。
	g := &s.group
	invite, err := g.cfg.SyncInvitation(g.hub, v.cfg.Key)
	if err == nil {
		g.stopCloudPairing()
		if v.cfg.CloudKind != "" {
			s.waitCloudInvite(invite, *v.cfg)
		}
	}
	return invite, err
}

func (s *service) groupAction(ctx context.Context, req M) (M, error) {
	switch req["type"] {
	case "host":
		if req["automatic"] == true && req["internet"] == true {
			result, err := s.manageGroup(ctx, req, localGroupAddress)
			if err != nil {
				return nil, err
			}
			if result["publicRoute"] == true {
				return result, nil
			}
			return s.changeInternet(ctx, true)
		}
	case "internet":
		return s.changeInternet(ctx, req["enabled"] == true)
	case "standby":
		if err := s.setStandby(req); err != nil {
			return nil, err
		}
		return s.groupAction(ctx, M{"type": "group"})
	case "cancelJoin":
		g := &s.group
		g.joinMu.Lock()
		defer g.joinMu.Unlock()
		if g.cancelJoin != nil {
			g.cancelJoin()
		}
		return M{}, nil
	case "join":
		g := &s.group
		g.joinMu.Lock()
		if g.cancelJoin != nil {
			g.joinMu.Unlock()
			return nil, errors.New("正在连接设备，请稍候")
		}
		var cancel context.CancelFunc
		ctx, cancel = context.WithCancel(ctx)
		g.cancelJoin = cancel
		g.joinMu.Unlock()
		defer func() {
			cancel()
			g.joinMu.Lock()
			g.cancelJoin = nil
			g.joinMu.Unlock()
		}()
	}
	return s.manageGroup(ctx, req, localGroupAddress)
}

func (s *service) manageGroup(ctx context.Context, req M, address func() string) (M, error) {
	g := &s.group
	g.mu.Lock()
	defer g.mu.Unlock()
	action := str(req["type"])
	result := M{}
	var limit int64
	if (action == "host" && req["automatic"] != true || action == "storage") && req["storageEnabled"] == true {
		limit = int64(integer(req["storageLimit"]))
		if !slices.Contains(devicelink.VaultLimits, limit) {
			return nil, errors.New("请选择备份托管上限")
		}
	}
	switch action {
	case "host", "join":
		invite, err := s.setupGroup(ctx, req, limit, address)
		if err != nil {
			if action == "join" && req["automatic"] == true && devicelink.IsUnreachable(err) {
				if req["autoName"] == true {
					return M{"needsCloud": true}, nil
				}
				return nil, errDirectUnavailable
			}
			if errors.Is(err, context.Canceled) {
				return nil, errors.New("已取消配对")
			}
			return nil, err
		}
		if invite != "" {
			result["invite"] = invite
		}
	case "leave":
		if g.cfg == nil {
			return nil, errGroup
		}
		if s.vaultUsesGroup() {
			return nil, errors.New("请先停用设备组的自动同步与备份")
		}
		if g.stop != nil {
			g.stop()
		} else if g.cfg.Listen == "" {
			if _, err := g.cfg.Action(ctx, "leave", ""); err != nil {
				result["problem"] = "已退出本机，请在中心确认撤销此设备"
			}
		}
		if err := os.Remove(s.groupPath()); err != nil && !os.IsNotExist(err) {
			g.problem = err
			return nil, err
		}
		g.stop, g.cfg, g.hub, g.problem, g.storageProblem = nil, nil, nil, nil, nil
	case "invite", "uninvite", "revoke", "storage":
		if g.hub == nil {
			return nil, errGroup
		}
		switch action {
		case "storage":
			dir := ""
			if limit > 0 {
				dir = s.groupVault(g.cfg.ID)
			}
			if err := g.hub.ConfigureVault(dir, limit); err != nil {
				return nil, err
			}
			g.storageProblem = nil
			if limit == 0 {
				g.stopInternet()
				g.stopCloudPairing()
			}
			s.refreshCloudRoster()
		case "invite":
			if req["automatic"] == true {
				invite, err := s.syncInvitation()
				if err != nil {
					return nil, err
				}
				result["invite"] = invite
			} else {
				g.stopCloudPairing()
				result["invite"] = g.cfg.Invitation(g.hub)
			}
		case "uninvite":
			result["revoked"] = g.hub.RevokeInvite(str(req["invite"]))
			if result["revoked"] == true {
				g.stopCloudPairing()
			}
		case "revoke":
			if err := g.hub.Revoke(str(req["id"])); err != nil {
				return nil, err
			}
			s.refreshCloudRoster()
		}
	case "discard":
		if g.cfg == nil {
			return nil, errGroup
		}
		if _, err := g.cfg.Action(ctx, "ack", str(req["id"])); err != nil {
			return nil, err
		}
	case "group":
		s.retryGroupListener()
	default:
		return nil, errors.New("未知的设备组操作")
	}
	c := g.cfg
	if c == nil {
		s.groupSyncState(result)
		return result, g.problem
	}
	result["role"] = "member"
	result["cloudIssue"] = g.saveIssue
	if g.cloudIssue != "" {
		result["cloudIssue"] = g.cloudIssue
	}
	if c.Listen != "" {
		result["role"] = "host"
		result["auto"] = canSelectRoutes(c)
		result["internet"] = g.network.public
		routes := c.Routes()
		result["routes"] = len(routes)
		result["publicRoute"] = slices.ContainsFunc(routes, publicGroupEndpoint)
		if g.hub != nil {
			result["storageBytes"], result["storageLimit"] = g.hub.VaultUsage()
			if until := g.hub.InvitationExpiry(); !until.IsZero() {
				result["expires"] = iso(until)
			}
		}
		if g.storageProblem != nil {
			result["problem"] = "备份托管未启动，请检查目录权限和磁盘空间后重新开启"
		}
	}
	result["id"], result["name"], result["endpoint"], result["listen"] = c.ID, c.Name, c.Endpoint, c.Listen
	if g.problem != nil {
		result["problem"] = g.problem.Error()
	} else if roster, err := c.List(ctx); err != nil {
		result["problem"] = err.Error()
		result["unreachable"] = devicelink.IsUnreachable(err)
	} else {
		result["peers"], result["inbox"] = roster.Peers, roster.Inbox
		result["storageEnabled"] = roster.StorageEnabled
	}
	result["endpoint"] = c.ActiveEndpoint()
	result["connection"] = groupConnection(c.ActiveEndpoint())
	s.groupSyncState(result)
	return result, nil
}
