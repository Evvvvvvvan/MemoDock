package backend

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// 先从一致性快照备份原库，不运行新版本的迁移或自动恢复。升级和回退都不覆盖用户数据。
func BackupForUpgrade(dir string) error {
	if st, e := os.Lstat(filepath.Join(dir, "memodock.db")); e != nil || !st.Mode().IsRegular() {
		return errors.New("未找到原归档")
	}
	src, e := OpenStartupSnapshot(dir)
	if e != nil {
		return e
	}
	defer src.Close()
	backups := filepath.Join(dir, "backups")
	if e = os.MkdirAll(backups, 0700); e != nil {
		return e
	}
	tmp, e := os.MkdirTemp(backups, ".upgrade-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(tmp)
	db := filepath.Join(tmp, "memodock.db")
	dst, e := openSQLite(tmp, db, false)
	if e != nil {
		return e
	}
	copyErr := dst.copyDatabaseFrom(src)
	if e = errors.Join(copyErr, dst.Close()); e != nil {
		return e
	}
	snapshot, e := OpenSnapshot(tmp)
	if e != nil {
		return e
	}
	check, checkErr := snapshot.One("PRAGMA quick_check")
	if e = errors.Join(checkErr, snapshot.Close()); e != nil {
		return e
	}
	if check["quick_check"] != "ok" {
		return errors.New("数据库备份未通过完整性检查")
	}
	files := filepath.Join(tmp, "files")
	if e = os.Mkdir(files, 0700); e != nil {
		return e
	}
	if e = os.Mkdir(filepath.Join(files, "attachments"), 0700); e != nil {
		return e
	}
	for _, name := range []string{"config.json", "desktop-layout.json"} {
		if _, e = os.Lstat(filepath.Join(dir, name)); os.IsNotExist(e) {
			continue
		}
		if e = copyUpgradeFile(filepath.Join(dir, name), filepath.Join(files, name), ""); e != nil {
			return e
		}
	}
	rows, e := src.Query("SELECT DISTINCT local_path,sha256 FROM attachments WHERE local_path!=''")
	if e != nil {
		return e
	}
	for _, row := range rows {
		path := str(row["local_path"])
		if filepath.Dir(path) != filepath.Join(dir, "attachments") {
			return errors.New("附件路径不属于本机归档")
		}
		if e = copyUpgradeFile(path, filepath.Join(files, "attachments", filepath.Base(path)), str(row["sha256"])); e != nil {
			return e
		}
	}
	stem := filepath.Join(backups, "memodock-"+filepath.Base(tmp)[1:])
	if e = os.Rename(files, stem+".files"); e != nil {
		return e
	}
	return os.Rename(db, stem+".db")
}

func copyUpgradeFile(path, to, digest string) error {
	st, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() {
		return errors.New("备份仅支持本地普通文件")
	}
	src, err := os.Open(path)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(dst, sum), src)
	if err = errors.Join(err, dst.Sync(), dst.Close()); err != nil {
		return err
	}
	if n != st.Size() || digest != "" && fmt.Sprintf("%x", sum.Sum(nil)) != digest {
		return errors.New("附件原件校验不一致")
	}
	return nil
}
