package backend

import (
	"bytes"
	"cmp"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
)

const vaultHeader = "MDVAULT1"

type vaultRecord struct {
	Epoch   string   `json:"epoch,omitempty"`
	Version uint64   `json:"version,omitempty"`
	Parent  string   `json:"parent,omitempty"`
	Digest  string   `json:"digest"`
	Parts   []string `json:"parts"`
}

type vaultIndex struct {
	Device  string                 `json:"device"`
	Records map[string]vaultRecord `json:"records"`
}

func vaultDigest(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func sealVault(box cipher.AEAD, purpose string, data []byte) []byte {
	return box.Seal([]byte(vaultHeader), nil, data, []byte(purpose))
}

func openVault(box cipher.AEAD, purpose string, data []byte) ([]byte, error) {
	if !bytes.HasPrefix(data, []byte(vaultHeader)) || len(data) > vaultObjectLimit {
		return nil, errVaultData
	}
	plain, err := box.Open(nil, nil, data[len(vaultHeader):], []byte(purpose))
	if err != nil {
		return nil, errVaultData
	}
	return plain, nil
}

func (v *vaultStore) index(ctx context.Context, box cipher.AEAD, name string) (vaultIndex, error) {
	var index vaultIndex
	raw, err := v.get(ctx, name)
	if err != nil {
		return index, err
	}
	plain, err := openVault(box, "index", raw)
	if err != nil || json.Unmarshal(plain, &index) != nil || index.Records == nil || !vaultIndexName.MatchString(index.Device+".index") ||
		name != "" && index.Device+".index" != name {
		return index, errVaultData
	}
	for id, record := range index.Records {
		if !memoryMatch(`^[0-9a-f]{24}$`, id) || !zipDigest.MatchString(record.Digest) ||
			record.Parent != "" && !zipDigest.MatchString(record.Parent) || len(record.Parts) == 0 || len(record.Parts) > 64 {
			return index, errVaultData
		}
		for _, part := range record.Parts {
			if !zipDigest.MatchString(part) {
				return index, errVaultData
			}
		}
	}
	return index, nil
}

func (v *vaultStore) readRecord(ctx context.Context, box cipher.AEAD, owner, id string, rec vaultRecord) ([]byte, error) {
	var buf bytes.Buffer
	for _, hash := range rec.Parts {
		sealed, err := v.get(ctx, owner+"-"+hash+".mdv")
		if err != nil {
			return nil, err
		}
		if vaultDigest(sealed) != hash {
			return nil, errVaultData
		}
		data, err := openVault(box, owner+"/"+id, sealed)
		if err != nil || len(data) > vaultChunk {
			return nil, errVaultData
		}
		buf.Write(data)
	}
	if vaultDigest(buf.Bytes()) != rec.Digest {
		return nil, errVaultData
	}
	return buf.Bytes(), nil
}

// 索引提交前只在本机暂存密文分块的摘要。中断后先读回确认，避免同一内容反复占用远端配额。
func (v *vaultStore) uploadRecord(ctx context.Context, box cipher.AEAD, dir, id string, raw []byte, next *vaultRecord) (string, error) {
	name := filepath.Join(dir, ".device-upload-"+v.ID+"-"+id)
	label := v.ID + "/" + id
	var pending vaultRecord
	if data, err := os.ReadFile(name); err == nil {
		body, e := openVault(box, "pending/"+label, data)
		if e != nil || json.Unmarshal(body, &pending) != nil || pending.Digest != next.Digest {
			pending = vaultRecord{}
		}
	} else if !os.IsNotExist(err) {
		return "", err
	}
	for chunk := range slices.Chunk(raw, vaultChunk) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		i := len(next.Parts)
		if i < len(pending.Parts) {
			part := pending.Parts[i]
			if zipDigest.MatchString(part) {
				if data, e := v.get(ctx, v.ID+"-"+part+".mdv"); e == nil && vaultDigest(data) == part {
					next.Parts = append(next.Parts, part)
					continue
				}
			}
		}
		// 读回期间可能已取消，不能用尚未传出的分块替换上次的断点。
		if err := ctx.Err(); err != nil {
			return "", err
		}
		sealed := sealVault(box, label, chunk)
		part := vaultDigest(sealed)
		next.Parts = append(next.Parts, part)
		if err := writeAtomic(name, sealVault(box, "pending/"+label, []byte(jsonText(next)))); err != nil {
			return "", err
		}
		if err := v.put(ctx, v.ID+"-"+part+".mdv", sealed); err != nil {
			return "", err
		}
	}
	return name, nil
}

// 每台设备独立提交自己的清单。先传不可变分块，再发布清单，另一台并发写入时不会覆盖本机的版本。
func (v *vaultStore) sync(ctx context.Context, db *Store, seen map[string]string) (pushed, pulled int, err error) {
	key, err := aes.NewCipher(v.Key)
	if err != nil {
		return 0, 0, errVaultData
	}
	box, err := cipher.NewGCMWithRandomNonce(key)
	if err != nil {
		return 0, 0, err
	}
	epoch, err := os.ReadFile(filepath.Join(db.Dir, "device-restore-id"))
	if err != nil && !os.IsNotExist(err) {
		return 0, 0, err
	}
	if v.Kind == "url" {
		resp, err := v.openLink(ctx)
		if err != nil {
			return 0, 0, err
		}
		defer resp()
	}
	names, err := v.list(ctx)
	if err != nil {
		return 0, 0, err
	}
	mine := vaultIndex{Device: v.ID, Records: map[string]vaultRecord{}}
	type incoming struct {
		owner, id string
		record    vaultRecord
	}
	var others []incoming
	var version uint64
	known := map[string]bool{}
	previous := map[string]string{}
	parents := map[string]uint64{}
	var first error
	valid, canPublish := 0, !v.PullOnly
	for _, name := range names {
		idx, e := v.index(ctx, box, name)
		if e != nil {
			// 不改写无法核对的本机清单。其他设备的独立清单仍能恢复。
			if name == v.ID+".index" {
				canPublish = false
			}
			if first == nil {
				first = e
			}
			continue
		}
		valid++
		local := idx.Device == v.ID && !v.PullOnly
		if local {
			mine = idx
		}
		// 包内含原始会话和项目，同一份内容在本机可能因冲突另分了编号。
		for id, rec := range idx.Records {
			known[rec.Digest] = true
			version = max(version, rec.Version)
			if local {
				if len(epoch) == 0 || rec.Epoch == string(epoch) {
					continue
				}
				previous[rec.Digest] = id
			}
			if !v.PushOnly {
				others = append(others, incoming{idx.Device, id, rec})
				if rec.Parent != "" {
					parents[rec.Parent] = max(parents[rec.Parent], rec.Version)
				}
			}
		}
	}
	// 各端沿用已见过的最大版本递增，旧清单按版本零读取。已知有后继的记录留作回退。
	slices.SortFunc(others, func(a, b incoming) int {
		left := a.record.Version < parents[a.record.Digest]
		right := b.record.Version < parents[b.record.Digest]
		if left != right {
			if left {
				return 1
			}
			return -1
		}
		order := cmp.Compare(a.record.Version, b.record.Version)
		if left {
			order = -order
		}
		return cmp.Or(order, cmp.Compare(a.id, b.id), cmp.Compare(a.owner, b.owner))
	})
	if valid == 0 && first != nil {
		return 0, 0, first
	}
	broken := map[string]bool{}
	covered := map[string]uint64{}
	missing := map[string]bool{}
	repair := map[string]error{}
	updated := map[string]bool{}
	for i, item := range others {
		if err := ctx.Err(); err != nil {
			return pushed, pulled, err
		}
		v.report("pull", i, len(others))
		id, rec := item.id, item.record
		key := item.owner + "/" + id
		// 后继成功落库才可跳过来源。若网盘只同步了新清单，仍能恢复较早的完整原件。
		if rec.Version < covered[rec.Digest] || seen[key] == rec.Digest && !updated[id] {
			if rec.Parent != "" {
				covered[rec.Parent] = max(covered[rec.Parent], rec.Version)
			}
			continue
		}
		data, e := v.readRecord(ctx, box, item.owner, id, rec)
		if e != nil {
			broken[rec.Digest] = true
		}
		if e != nil && item.owner == v.ID && !v.PullOnly {
			// 旧快照仍有原件时，可用原编号修复恢复前的清单。
			repair[id] = e
			continue
		}
		if e == nil {
			var changed bool
			changed, e = db.mergeRecordVersion(ctx, id, data, known, rec.Parent)
			if e == nil {
				seen[key] = rec.Digest
				if rec.Parent != "" {
					covered[rec.Parent] = max(covered[rec.Parent], rec.Version)
				}
				if changed {
					updated[id] = true
					pulled++
				}
			}
		}
		if e != nil {
			missing[id] = true
			if first == nil {
				first = e
			}
		}
	}
	if len(others) > 0 {
		v.report("pull", len(others), len(others))
	}
	if canPublish && (!v.skipPush || len(repair) > 0 || len(mine.Records) == 0 || len(broken) > 0) {
		var pending []string
		v.report("push", 0, 0)
		err = db.walkArchiveRecords(ctx, func(id string, source M, raw []byte) error {
			digest := vaultDigest(raw)
			if len(epoch) > 0 {
				id = StableID(string(epoch), id)
			}
			rec, published := mine.Records[id]
			if !published {
				// 对方的新版本尚未到齐时，本机暂存的原样副本不能反向发布。
				if source["received"] == digest && !broken[digest] && (valid < len(names) || missing[str(source["record_id"])] || missing[str(source["origin"])]) {
					return nil
				}
				if old, ok := previous[digest]; ok {
					id, rec = old, mine.Records[old]
				} else if known[digest] && !broken[digest] && !v.PushOnly {
					return nil
				}
			}
			if rec.Digest == digest {
				// 立即同步还要读回本机发布的块。缺失或被改写时从原件重新加密，最后再切换索引。
				if v.incremental && repair[id] == nil {
					return nil
				}
				intact := true
				for _, part := range rec.Parts {
					ciphertext, e := v.get(ctx, v.ID+"-"+part+".mdv")
					if e != nil || vaultDigest(ciphertext) != part {
						intact = false
						break
					}
				}
				if intact {
					delete(repair, id)
					return nil
				}
			}
			if len(raw) == 0 || len(raw) > archiveRecordLimit || !memoryMatch(`^[0-9a-f]{24}$`, id) {
				return errors.New("单段归档超过512 MiB或编号无效")
			}
			next := vaultRecord{Digest: digest, Epoch: string(epoch), Version: version + 1}
			if rec.Digest == digest {
				next.Epoch, next.Version, next.Parent = rec.Epoch, rec.Version, rec.Parent
			} else if parent := str(source["received"]); parent != digest && known[parent] {
				next.Parent = parent
			}
			name, e := v.uploadRecord(ctx, box, db.Dir, id, raw, &next)
			if e != nil {
				return e
			}
			pending = append(pending, name)
			mine.Records[id] = next
			delete(repair, id)
			return nil
		}, func(done, total int) {
			v.report("push", done, total)
		})
		// 缺块和单段归档失败不应阻断其他原件的备份。清单提交成功才计入上传数量。
		if len(pending) > 0 {
			raw, err := json.Marshal(mine)
			if err != nil {
				return 0, pulled, err
			}
			if err := v.put(ctx, v.ID+".index", sealVault(box, "index", raw)); err != nil {
				return 0, pulled, err
			}
			pushed = len(pending)
			for _, name := range pending {
				if e := os.Remove(name); e != nil && !os.IsNotExist(e) && first == nil {
					first = e
				}
			}
		}
	}
	for _, e := range repair {
		if first == nil {
			first = e
		}
		break
	}
	return pushed, pulled, errors.Join(first, err)
}
