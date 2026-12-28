package backend

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"memodock/desktop/internal/devicelink"
)

var errDirectUnavailable = errors.New("暂时无法直连。可在两台电脑上选择同一网盘目录，用这份邀请继续。")
var errStandbyWaiting = errors.New("等待中心向网盘发布资料，稍后会自动重试")

const standbyStopWarning = "本机已停用，旧网盘授权可能仍有效，请在网盘中撤销共享权限"

var errStandby = errors.New("无法确认网盘中的设备组，请检查两端是否使用同一目录，中心是否在线")

func (g *deviceGroup) stopCloudPairing() {
	if g.cloudCancel != nil {
		g.cloudCancel()
		g.cloudCancel = nil
	}
	g.cloudIssue = ""
}

// 配对前只有邀请，没有恢复码。只借用原有存储位置校验和文件读写，不执行归档。
func (cfg vaultConfig) pairStore(dir string) (*vaultStore, error) {
	cfg.Kind = cfg.CloudKind
	cfg.CloudKind = ""
	if cfg.Kind != "folder" && cfg.Kind != "webdav" {
		return nil, errVaultLocation
	}
	if cfg.ID == "" {
		cfg.ID = strings.Repeat("A", 26)
		cfg.Key = make([]byte, 32)
	}
	return cfg.storage(dir, nil)
}

func (cfg *vaultConfig) setStandby(dir string, req M) error {
	cfg.CloudKind = str(req["cloudKind"])
	cfg.Path = strings.TrimSpace(str(req["path"]))
	cfg.User, cfg.Password = "", ""
	if cfg.CloudKind == "webdav" {
		cfg.User, cfg.Password = str(req["user"]), str(req["password"])
	}
	store, err := cfg.pairStore(dir)
	if err != nil {
		return err
	}
	cfg.Path = store.Path
	return nil
}

// 本机已停用后，尽快向原目录提交空的签名名单。网盘离线时也必须允许停止本机同步。
func (s *service) closeStandby(ctx context.Context, cfg vaultConfig, c *devicelink.Config) string {
	if cfg.CloudKind == "" || cfg.Kind != "group" || c == nil {
		return ""
	}
	if cfg.ID != c.ID || len(c.Pin) != sha256.Size || c.Listen != "" && len(c.Key) != ed25519.PrivateKeySize {
		return standbyStopWarning
	}
	store, err := cfg.pairStore(s.Dir)
	if err != nil {
		return standbyStopWarning
	}
	box, err := standbyBox(cfg.Key)
	if err != nil {
		return standbyStopWarning
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	base := "mdsync-" + vaultDigest(c.Pin)
	if c.Listen == "" {
		// 停用成员只撤回本机的需求，不能覆盖中心名单或其他设备的请求。
		name := standbyRequestName(base, c.ID)
		raw, e := store.get(ctx, name)
		if e != nil {
			return standbyStopWarning
		}
		if len(raw) > 0 {
			err = store.requestStandby(ctx, box, base, 0)
		}
	} else {
		err = store.publishRoutes(ctx, c, box, base, false)
	}
	if err != nil {
		return standbyStopWarning
	}
	return ""
}

func (s *service) setStandby(req M) error {
	g, v := &s.group, &s.vault
	g.mu.Lock()
	defer g.mu.Unlock()
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.groupSync(g.cfg) {
		return errGroup
	}
	if v.running {
		return errors.New("请等待当前同步结束")
	}
	cfg := *v.cfg
	if req["cloudKind"] == "" {
		cfg.CloudKind, cfg.Path, cfg.User, cfg.Password = "", "", "", ""
	} else {
		if cfg.CloudKind != "" {
			return errors.New("请先停用已有同步设置")
		}
		if err := cfg.setStandby(s.Dir, req); err != nil {
			return err
		}
	}
	if err := writeAtomic(s.vaultPath(), []byte(jsonText(cfg))); err != nil {
		return err
	}
	g.stopCloudPairing()
	if g.hub != nil {
		code := str(req["invite"])
		if cfg.CloudKind != "" && g.hub.CurrentSyncInvite(code) {
			s.waitCloudInvite(code, cfg)
		} else {
			g.hub.RevokeSyncInvite()
		}
	}
	if cfg.CloudKind == "" {
		g.cloudIssue = s.closeStandby(s.ctx, *v.cfg, g.cfg)
	}
	v.cfg = &cfg
	v.cloudSeen, v.pendingCloud, v.viaCloud, v.pendingRoster = nil, false, false, false
	v.run()
	return nil
}

// 成员撤销和托管切换发生在设备组锁内，排队更新名单，不能因此主动上传资料。
func (s *service) refreshCloudRoster() {
	v := &s.vault
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.groupSync(s.group.cfg) && v.cfg.CloudKind != "" && s.group.hub != nil {
		v.pendingRoster = true
		v.run()
	}
}

func (s *service) waitCloudInvite(invite string, cfg vaultConfig) {
	g := &s.group
	hub := g.hub
	until := hub.InvitationExpiry()
	ctx, cancel := context.WithDeadline(s.ctx, until)
	g.cloudCancel = cancel
	go func() {
		defer cancel()
		tick := time.NewTicker(2 * time.Second)
		defer tick.Stop()
		for {
			if ctx.Err() != nil || !hub.InvitationExpiry().Equal(until) {
				return
			}
			store, err := cfg.pairStore(s.Dir)
			var joined bool
			if err == nil {
				joined, err = cloudAccept(ctx, store, hub, invite)
			}
			g.mu.Lock()
			if g.hub != hub || ctx.Err() != nil {
				g.mu.Unlock()
				return
			}
			if joined {
				v := &s.vault
				v.mu.Lock()
				if v.groupSync(g.cfg) && v.cfg.CloudKind == cfg.CloudKind && v.cfg.Path == cfg.Path {
					v.pendingCloud = true
					v.run()
				}
				v.mu.Unlock()
				g.mu.Unlock()
				return
			}
			if !hub.InvitationExpiry().Equal(until) {
				g.mu.Unlock()
				return
			}
			g.cloudIssue = ""
			if err != nil {
				g.cloudIssue = errStandby.Error()
			}
			g.mu.Unlock()
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
		}
	}()
}

type standbyRoutes struct {
	At                 int64
	Endpoints, Members []string
	Ready, HostIndex   bool
}

type standbyNotice struct {
	Cert, Body, Signature []byte
}

func standbyBox(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

// 只有中心能签发地址和成员名单。网盘服务仅接触密文，地址变化不能改变设备原有的信任身份。
func (v *vaultStore) publishRoutes(ctx context.Context, c *devicelink.Config, box cipher.AEAD, base string, ready bool) error {
	msg := standbyRoutes{At: time.Now().Unix(), Endpoints: c.Routes(), Members: v.members, Ready: ready, HostIndex: v.hostIndex}
	raw, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	signed, err := json.Marshal(standbyNotice{c.DER, raw, ed25519.Sign(c.Key, raw)})
	if err != nil {
		return err
	}
	return v.put(ctx, base+".routes", sealVault(box, base+".routes", signed))
}

func (v *vaultStore) readRoutes(ctx context.Context, c *devicelink.Config, box cipher.AEAD, base string) (standbyRoutes, error) {
	var msg standbyRoutes
	data, err := v.get(ctx, base+".routes")
	if err != nil || len(data) > 32<<10 {
		return msg, errStandby
	}
	raw, err := openVault(box, base+".routes", data)
	var packet standbyNotice
	if err != nil || json.Unmarshal(raw, &packet) != nil || sha256.Sum256(packet.Cert) != [32]byte(c.Pin) {
		return msg, errStandby
	}
	cert, err := x509.ParseCertificate(packet.Cert)
	if err != nil {
		return msg, errStandby
	}
	pub, ok := cert.PublicKey.(ed25519.PublicKey)
	if !ok || !ed25519.Verify(pub, packet.Body, packet.Signature) || json.Unmarshal(packet.Body, &msg) != nil {
		return msg, errStandby
	}
	age := time.Since(time.Unix(msg.At, 0))
	if age < -5*time.Minute || age > 24*time.Hour || !slices.Contains(msg.Members, c.ID) {
		return msg, errStandby
	}
	return msg, nil
}

type standbyDemand struct {
	ID string
	At int64
}

// 每台设备独立发布需求，避免其他成员恢复直连时覆盖仍在使用的请求。
func standbyRequestName(base, id string) string {
	return "mdsync-" + vaultDigest([]byte(base+"/"+id)) + ".need"
}

func (v *vaultStore) requestStandby(ctx context.Context, box cipher.AEAD, base string, at int64) error {
	name := standbyRequestName(base, v.ID)
	data, err := json.Marshal(standbyDemand{v.ID, at})
	if err != nil {
		return err
	}
	return v.put(ctx, name, sealVault(box, name, data))
}

// 优先从网盘目录筛选仍未直连的成员，只读取实际存在的请求。
func (v *vaultStore) requested(ctx context.Context, box cipher.AEAD, base string, roster devicelink.Roster) (bool, error) {
	offline := make(map[string]string)
	for _, p := range roster.Peers {
		if p.ID != v.ID && !p.Online {
			offline[standbyRequestName(base, p.ID)] = p.ID
		}
	}
	if len(offline) == 0 {
		return false, nil
	}
	names, err := v.cloudNames(ctx, func(name string) bool { return offline[name] != "" })
	if err != nil {
		return false, err
	}
	var problem error
	for _, name := range names {
		id, ok := offline[name]
		if !ok {
			continue
		}
		delete(offline, name)
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		raw, e := v.get(ctx, name)
		if e != nil {
			problem = e
			continue
		}
		if len(raw) == 0 {
			continue
		}
		data, e := openVault(box, name, raw)
		var req standbyDemand
		if e != nil || json.Unmarshal(data, &req) != nil || req.ID != id {
			problem = errStandby
			continue
		}
		age := time.Since(time.Unix(req.At, 0))
		if age >= -5*time.Minute && age < 15*time.Minute {
			return true, nil
		}
	}
	return false, problem
}

// 直连正常时只发布加密的寻址信息。仅当有已配对成员请求备用同步，中心才向用户网盘写入资料。
func (v *vaultStore) syncStandby(ctx context.Context, db *Store, seen map[string]string, group *devicelink.Config, force, first bool) (bool, int, int, error) {
	box, err := standbyBox(v.Key)
	if err != nil || len(group.Pin) != 32 {
		return false, 0, 0, errStandby
	}
	base := "mdsync-" + vaultDigest(group.Pin)
	if group.Listen != "" {
		roster, err := group.List(ctx)
		if err != nil {
			return false, 0, 0, err
		}
		v.members = []string{}
		if roster.StorageEnabled {
			for _, p := range roster.Peers {
				v.members = append(v.members, p.ID)
			}
			if !force {
				force, err = v.requested(ctx, box, base, roster)
			}
		} else {
			force, err = false, errStandby
		}
		up, down := 0, 0
		if force && err == nil {
			up, down, err = v.sync(ctx, db, seen)
			v.hostIndex = v.hostIndex || up > 0
		}
		// 即使某个附件暂时不可用也要更新签名名单，其他完整的记录仍可同步。
		publishErr := v.publishRoutes(ctx, group, box, base, force && (err == nil || v.hostIndex))
		return force, up, down, errors.Join(err, publishErr)
	}
	// 网盘客户端可能先同步名单，再同步清单和分块。首次加入时仅在后台短时补拉。
	until := time.Now().Add(45 * time.Second)
	var pushed, pulled int
	requested := false
	for {
		routes, e := v.readRoutes(ctx, group, box, base)
		if e == nil {
			v.members = routes.Members
			if !slices.Equal(group.Routes(), routes.Endpoints) && group.UpdateRoutes(routes.Endpoints) == nil {
				if _, err = group.List(ctx); err == nil {
					return false, pushed, pulled, nil
				}
				if !devicelink.IsUnreachable(err) {
					return false, pushed, pulled, err
				}
			}
			if !requested {
				if err = v.requestStandby(ctx, box, base, time.Now().Unix()); err != nil {
					return false, pushed, pulled, err
				}
				requested = true
			}
			if routes.Ready {
				v.waitHostIndex = routes.HostIndex
				up, down, syncErr := v.sync(ctx, db, seen)
				pushed += up
				pulled += down
				e = syncErr
				if e == nil || !errors.Is(e, errVaultData) && !errors.Is(e, errVaultNetwork) && !errors.Is(e, errStandbyWaiting) {
					return true, pushed, pulled, e
				}
			} else {
				e = errStandbyWaiting
			}
		}
		if !first || time.Now().After(until) {
			return requested, pushed, pulled, e
		}
		select {
		case <-ctx.Done():
			return requested, pushed, pulled, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}
