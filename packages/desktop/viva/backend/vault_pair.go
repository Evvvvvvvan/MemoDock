package backend

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"os"
	"regexp"
	"strings"
	"time"

	"memodock/desktop/internal/devicelink"
)

const pairLimit = 8 << 10

var pairObjectName = regexp.MustCompile(`^mdpair-[a-f0-9]{64}\.(request|response)$`)
var errPairTimeout = errors.New("未收到网盘配对回复，请确认两端选择同一目录并保持邀请页打开")

func isPairObject(name string) bool {
	return pairObjectName.MatchString(name)
}

func readPairFile(r io.Reader) ([]byte, error) {
	raw, err := readVaultObject(io.LimitReader(r, pairLimit+1))
	if len(raw) > pairLimit {
		return nil, errVaultData
	}
	return raw, err
}

// 文件名由本机计算，只能读写配对专用的小文件。云盘目录内的链接不能指向配对目录之外。
func (v *vaultStore) pairFile(ctx context.Context, method, name string, data []byte) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if v == nil || v.PullOnly || v.PushOnly || !isPairObject(name) || len(data) > pairLimit {
		return nil, errVaultLocation
	}
	if v.Kind == "webdav" {
		raw, err := v.remote(ctx, method, name, data)
		if err != nil && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return raw, err
	}
	if v.Kind != "folder" {
		return nil, errVaultLocation
	}
	dir, err := os.OpenRoot(v.Path)
	if err != nil {
		return nil, errVaultNetwork
	}
	defer dir.Close()
	if method == "PUT" {
		f, err := dir.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return nil, errVaultNetwork
		}
		_, err = f.Write(data)
		if errors.Join(err, f.Close()) != nil {
			if err := dir.Remove(name); err != nil {
				log.Print("网盘配对临时密文未完全清理")
			}
			return nil, errVaultNetwork
		}
		return nil, nil
	}
	st, err := dir.Lstat(name)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil || !st.Mode().IsRegular() || st.Size() > pairLimit {
		return nil, errVaultLocation
	}
	switch method {
	case "DELETE":
		if err := dir.Remove(name); err != nil && !os.IsNotExist(err) {
			return nil, errVaultNetwork
		}
		return nil, nil
	case "GET":
		f, err := dir.Open(name)
		if os.IsNotExist(err) {
			return nil, nil
		}
		if err != nil {
			return nil, errVaultNetwork
		}
		defer f.Close()
		return readPairFile(f)
	default:
		return nil, errVaultLocation
	}
}

func (v *vaultStore) clearPair(ctx context.Context, request, response string, payload []byte) {
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 4*time.Second)
	defer cancel()
	// 不清理其他申请者的文件，也不因网盘暂时无法删除密文而丢弃已核验的配对。
	raw, err := v.pairFile(cleanup, "GET", request, nil)
	if err == nil && bytes.Equal(raw, payload) {
		_, err = v.pairFile(cleanup, "DELETE", request, nil)
	}
	if _, e := v.pairFile(cleanup, "DELETE", response, nil); e != nil || err != nil {
		log.Print("网盘配对临时密文未完全清理")
	}
}

func cloudJoin(ctx context.Context, store *vaultStore, name, invite string) (*devicelink.Config, []byte, error) {
	invite = strings.TrimSpace(invite)
	pair, err := devicelink.NewCloudPair(invite)
	if err != nil {
		return nil, nil, err
	}
	raw, err := pair.Request(name)
	if err != nil {
		return nil, nil, err
	}
	request := "mdpair-" + vaultDigest([]byte(invite)) + ".request"
	response := "mdpair-" + vaultDigest(raw) + ".response"
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	if _, err := store.pairFile(ctx, "PUT", request, raw); err != nil {
		return nil, nil, err
	}
	defer store.clearPair(ctx, request, response, raw)
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return nil, nil, errPairTimeout
			}
			return nil, nil, ctx.Err()
		case <-tick.C:
			reply, err := store.pairFile(ctx, "GET", response, nil)
			if err != nil {
				return nil, nil, err
			}
			if len(reply) > 0 {
				return pair.Complete(reply)
			}
		}
	}
}

// 仅在用户打开邀请页且主动授权了网盘后轮询。先确认回信能够落盘，否则撤销该次登记。
func cloudAccept(ctx context.Context, store *vaultStore, hub *devicelink.Hub, invite string) (bool, error) {
	invite = strings.TrimSpace(invite)
	if hub == nil || hub.InvitationExpiry().IsZero() {
		return false, devicelink.ErrInvitation
	}
	name := "mdpair-" + vaultDigest([]byte(invite)) + ".request"
	raw, err := store.pairFile(ctx, "GET", name, nil)
	if err != nil || len(raw) == 0 {
		return false, err
	}
	pair, err := devicelink.NewCloudPair(invite)
	if err != nil {
		return false, err
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	reply, id, err := pair.Answer(hub, raw)
	if err != nil {
		return false, err
	}
	if _, err = store.pairFile(ctx, "PUT", "mdpair-"+vaultDigest(raw)+".response", reply); err != nil {
		return false, errors.Join(err, hub.Revoke(id))
	}
	return true, nil
}
