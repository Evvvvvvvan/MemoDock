package backend

import (
	"bytes"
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
	Epoch  string   `json:"epoch,omitempty"`
	Digest string   `json:"digest"`
	Parts  []string `json:"parts"`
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
		if !memoryMatch(`^[0-9a-f]{24}$`, id) || !zipDigest.MatchString(record.Digest) || len(record.Parts) == 0 || len(record.Parts) > 64 {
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
	others := []vaultIndex{}
	known := map[string]bool{}
	for _, name := range names {
		idx, e := v.index(ctx, box, name)
		if e != nil {
			return 0, 0, e
		}
		if idx.Device == v.ID && !v.PullOnly {
			mine = idx
			if len(epoch) > 0 {
				previous := vaultIndex{Device: idx.Device, Records: map[string]vaultRecord{}}
				for id, rec := range idx.Records {
					if rec.Epoch != string(epoch) {
						previous.Records[id] = rec
					}
				}
				others = append(others, previous)
			}
		} else {
			others = append(others, idx)
		}
		// 包内含原始会话和项目，同一份内容在本机可能因冲突另分了编号。
		for _, rec := range idx.Records {
			known[rec.Digest] = true
		}
	}
	// 先接收其他设备的新版本，避免本机保留的旧副本被当作新增归档再次上传。
	if !v.PushOnly {
		// 网盘可能先同步清单，稍后才收到分块。只记录已成功合入的版本，缺件下次重试。
		var first error
		for _, idx := range others {
			for id, rec := range idx.Records {
				if err := ctx.Err(); err != nil {
					return pushed, pulled, err
				}
				key := idx.Device + "/" + id
				if seen[key] == rec.Digest {
					continue
				}
				data, err := v.readRecord(ctx, box, idx.Device, id, rec)
				if err == nil {
					var changed bool
					changed, err = db.mergeRecord(ctx, id, data)
					if err == nil {
						seen[key] = rec.Digest
						if changed {
							pulled++
						}
					}
				}
				if err != nil && first == nil {
					first = err
				}
			}
		}
		if first != nil {
			return 0, pulled, first
		}
	}
	if !v.PullOnly {
		changed := 0
		err = db.archiveRecords(ctx, func(id string, raw []byte) error {
			digest := vaultDigest(raw)
			if len(epoch) > 0 {
				id = StableID(string(epoch), id)
			}
			if known[digest] {
				// 立即同步还要读回本机发布的块。缺失或被改写时从原件重新加密，最后再切换索引。
				rec := mine.Records[id]
				if v.incremental || rec.Digest != digest {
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
					return nil
				}
			}
			if len(raw) == 0 || len(raw) > archiveRecordLimit || !memoryMatch(`^[0-9a-f]{24}$`, id) {
				return errors.New("单段归档超过512 MiB或编号无效")
			}
			next := vaultRecord{Digest: digest, Epoch: string(epoch)}
			for chunk := range slices.Chunk(raw, vaultChunk) {
				sealed := sealVault(box, v.ID+"/"+id, chunk)
				part := vaultDigest(sealed)
				if e := v.put(ctx, v.ID+"-"+part+".mdv", sealed); e != nil {
					return e
				}
				next.Parts = append(next.Parts, part)
			}
			mine.Records[id] = next
			changed++
			return nil
		})
		if err != nil {
			return 0, pulled, err
		}
		if changed > 0 {
			raw, err := json.Marshal(mine)
			if err != nil {
				return 0, pulled, err
			}
			if err := v.put(ctx, v.ID+".index", sealVault(box, "index", raw)); err != nil {
				return 0, pulled, err
			}
			pushed = changed
		}
	}
	return pushed, pulled, nil
}
