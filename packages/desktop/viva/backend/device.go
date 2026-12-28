package backend

import (
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"strings"
	"time"

	"memodock/desktop/internal/devicelink"
)

const deviceLifetime = 5 * time.Minute

type deviceSession struct {
	id, state, project, scope string
	cancel                    context.CancelFunc
	expires                   time.Time
	raw                       []byte
	group                     *devicelink.Config
	delivery                  string
}

func (d *deviceSession) finish(state string) {
	if d.cancel != nil {
		d.cancel()
	}
	*d = deviceSession{id: d.id, state: state}
}

func (s *service) deviceAction(ctx context.Context, req M) (M, error) {
	action, project := str(req["type"]), str(req["project"])
	if strings.HasPrefix(action, "vault") {
		return s.vaultAction(ctx, req)
	}
	switch action {
	case "host", "group", "join", "invite", "uninvite", "leave", "discard", "revoke", "storage", "internet", "standby", "cancelJoin":
		return s.groupAction(ctx, req)
	case "addresses":
		addresses, err := devicelink.Addresses()
		return M{"addresses": addresses}, err
	case "projects":
		// 发送页只读取项目范围和对话标题，不加载原文或替换项目接力的编辑快照。
		var result M
		err := s.View(func(tx *Store) error {
			scope, err := loadRelayScope(tx, M{"project": project})
			if err != nil {
				return err
			}
			chats := make([]M, 0, len(scope.conversations))
			for _, c := range scope.conversations {
				if !truth(c["imported"]) {
					chats = append(chats, M{"id": c["id"], "title": c["title"], "platform": c["platform"]})
				}
			}
			result = M{"project": scope.project, "projects": scope.projects, "folderScope": scope.folders.scope(scope.project), "conversations": chats}
			return nil
		})
		return result, err
	}
	// 每台设备同时只保留一次授权或一份预览。旧窗口的回调不能确认、取消另一批内容。
	s.deviceMu.Lock()
	defer s.deviceMu.Unlock()
	d := &s.device
	switch action {
	case "offer", "receive":
		if d.cancel != nil {
			return nil, errors.New("请先结束当前传输")
		}
		delivery := str(req["delivery"])
		var group *devicelink.Config
		if req["address"] == "group" || delivery != "" {
			group = s.group.current()
			if group == nil {
				return nil, errGroup
			}
		}
		if !contextProject(project) {
			return nil, errContextProject
		}
		if _, err := s.readConfig(); err != nil {
			return nil, err
		}
		var raw []byte
		var err error
		scope := str(req["scope"])
		if action == "offer" {
			raw, err = s.deviceExport(ctx, project, scope, texts(req["ids"]), truth(req["memories"]))
		} else {
			folders, e := loadProjectFolders(s.Store)
			if e != nil {
				return nil, e
			}
			if folders.root(project) != project {
				return nil, errFolderConflict
			}
			scope = folders.scope(project)
			if group != nil {
				raw, err = group.Get(ctx, delivery)
			} else {
				raw, err = devicelink.Receive(ctx, str(req["invite"]), deviceLimit)
				if err != nil {
					return nil, errors.New("无法接收，请检查邀请、局域网和防火墙，必要时重新创建邀请")
				}
			}
		}
		if err != nil {
			return nil, err
		}
		result, err := devicePreview(raw)
		if err != nil {
			return nil, err
		}
		life, cancel := context.WithTimeout(s.ctx, deviceLifetime)
		until, _ := life.Deadline()
		id := rand.Text()
		var done <-chan error
		if action == "offer" {
			if group != nil {
				sent, err := group.Send(life, texts(req["targets"]), raw)
				if err != nil {
					cancel()
					return nil, err
				}
				delivery = sent.ID
				// 中心在收齐整批内容后开始计时，慢速上传不应缩短撤回窗口。
				if end, e := time.Parse(time.RFC3339Nano, sent.Expires); e == nil {
					cancel()
					until = end
					life, cancel = context.WithDeadline(s.ctx, until)
				}
			} else {
				invite, ch, err := devicelink.Offer(life, str(req["address"]), raw)
				if err != nil {
					cancel()
					return nil, errors.New("无法在此地址创建邀请，请刷新本机地址后重试")
				}
				done = ch
				result["invite"] = invite
			}
			*d = deviceSession{id: id, state: "offering", expires: until, cancel: cancel}
		} else {
			*d = deviceSession{id: id, state: "preview", project: project, scope: scope, expires: until, raw: raw, cancel: cancel}
		}
		d.group, d.delivery = group, delivery
		go func() {
			state := "expired"
			select {
			case err := <-done:
				state = "sent"
				if err != nil {
					state = "closed"
				}
			case <-life.Done():
			}
			s.deviceMu.Lock()
			defer s.deviceMu.Unlock()
			if d.id == id && d.cancel != nil {
				if errors.Is(life.Err(), context.DeadlineExceeded) {
					state = "expired"
				}
				d.finish(state)
			}
		}()
		result["state"], result["session"], result["expires"] = d.state, id, iso(until)
		return result, nil
	case "status", "cancel", "accept":
		if d.id == "" || d.id != req["session"] {
			return nil, errors.New("设备会话已失效，请重新配对")
		}
		if d.cancel != nil && !time.Now().Before(d.expires) {
			d.finish("expired")
		}
		switch action {
		case "status":
			if d.group != nil && d.state == "offering" {
				code, err := d.group.Action(ctx, "status", d.delivery)
				switch code {
				case 204:
					d.finish("sent")
				case 401, 403, 404:
					d.finish("closed")
				default:
					if err != nil {
						return nil, err
					}
				}
			}
		case "cancel":
			if d.group != nil && d.state == "offering" {
				code, err := d.group.Action(ctx, "cancel", d.delivery)
				d.finish("closed")
				if err != nil && code != 404 {
					return nil, errors.New("无法确认撤回，内容可能在中心保留至到期")
				}
			}
			d.finish("closed")
		case "accept":
			if d.state != "preview" {
				return nil, errors.New("预览已失效，请重新配对")
			}
			if d.group != nil {
				roster, err := d.group.List(ctx)
				if err != nil {
					return nil, err
				}
				if !slices.ContainsFunc(roster.Inbox, func(item devicelink.Delivery) bool { return item.ID == d.delivery }) {
					d.finish("closed")
					return M{"session": d.id, "state": d.state, "problem": "收件已撤回或到期，请刷新收件箱"}, nil
				}
			}
			result, err := s.deviceImport(d.project, d.scope, d.raw)
			if err != nil {
				return nil, err
			}
			if d.group != nil && integer(result["remaining"]) == 0 {
				if _, err := d.group.Action(ctx, "ack", d.delivery); err != nil {
					result["problem"] = "本机已融合，中心未确认，请刷新收件箱"
				}
			}
			d.finish("merged")
			result["session"], result["state"] = d.id, d.state
			s.broadcast(M{"type": "sync_completed", "totalSynced": integer(result["added"]) + integer(result["extended"]) + integer(result["forks"])})
			return result, nil
		}
		return M{"state": d.state, "session": d.id}, nil
	}
	return nil, errors.New("未知的设备操作")
}
