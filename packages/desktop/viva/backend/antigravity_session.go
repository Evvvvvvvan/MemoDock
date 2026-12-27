package backend

import (
	"bytes"
	"encoding/binary"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"time"
)

var agProjectID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

func agAppDataDir(root string) string {
	name := filepath.Base(filepath.Dir(root))
	if name == "" || name == "." || name == string(filepath.Separator) {
		return "antigravity"
	}
	return name
}

// Antigravity v1 轨迹库将可见消息保存在 protobuf 步骤内。只写文本、角色与工作区，省略执行器、工具调用及权限。
type agRecord []byte

func (b agRecord) number(field, v int) agRecord {
	return binary.AppendUvarint(binary.AppendUvarint(b, uint64(field<<3)), uint64(v))
}

func (b agRecord) field(field int, v []byte) agRecord {
	b = binary.AppendUvarint(b, uint64(field<<3|2))
	b = binary.AppendUvarint(b, uint64(len(v)))
	return append(b, v...)
}

func (b agRecord) text(field int, v string) agRecord { return b.field(field, []byte(v)) }

func agTime(ms int64) agRecord {
	return agRecord{}.number(1, int(ms/1000)).number(2, int(ms%1000)*1000000)
}

func (e localSession) agStep(i int, trajectory string) (int, agRecord, agRecord) {
	line := e.lines[i]
	kind, source, tag := 14, 4, 19
	payload := agRecord{}
	if line.role == "user" {
		payload = payload.text(2, line.text).field(3, agRecord{}.text(1, line.text)).text(19, sessionUUID(e.id+"/input/"+collectID(i)))
	} else {
		kind, source, tag = 15, 2, 20
		payload = payload.text(1, line.text).text(8, line.text).number(12, 2)
	}
	ref := agRecord{}.text(1, trajectory).number(2, i).text(4, e.id)
	stamp := agTime(sessionTime(line.stamp))
	meta := agRecord{}.field(1, stamp).number(3, source).text(12, sessionUUID(e.id+"/step/"+collectID(i))).field(20, ref)
	return kind, meta, agRecord{}.number(1, kind).number(4, 3).field(5, meta).field(tag, payload)
}

func (e localSession) writeTrajectory(db *Store, traj string, meta agRecord) error {
	for _, sql := range []string{
		"PRAGMA user_version=1",
		"CREATE TABLE trajectory_meta(trajectory_id TEXT PRIMARY KEY,cascade_id TEXT,trajectory_type INTEGER,source INTEGER)",
		"CREATE TABLE steps(idx INTEGER PRIMARY KEY,step_type INTEGER NOT NULL DEFAULT 0,status INTEGER NOT NULL DEFAULT 0,has_subtrajectory NUMERIC NOT NULL DEFAULT false,metadata BLOB,error_details BLOB,permissions BLOB,task_details BLOB,render_info BLOB,step_payload BLOB,step_format INTEGER NOT NULL DEFAULT 0)",
		"CREATE INDEX idx_steps_status ON steps(status)",
		"CREATE INDEX idx_steps_step_type ON steps(step_type)",
		"CREATE TABLE gen_metadata(idx INTEGER PRIMARY KEY,data BLOB,size INTEGER NOT NULL DEFAULT 0)",
		"CREATE TABLE executor_metadata(idx INTEGER PRIMARY KEY,data BLOB)",
		"CREATE TABLE parent_references(idx INTEGER PRIMARY KEY,data BLOB)",
		"CREATE TABLE trajectory_metadata_blob(id TEXT PRIMARY KEY DEFAULT 'main',data BLOB)",
		"CREATE TABLE battle_mode_infos(idx INTEGER PRIMARY KEY,data BLOB)",
	} {
		if err := db.Exec(sql); err != nil {
			return err
		}
	}
	if err := db.Exec("INSERT INTO trajectory_meta VALUES(?,?,4,1)", traj, e.id); err != nil {
		return err
	}
	if err := db.Exec("INSERT INTO trajectory_metadata_blob(data) VALUES(?)", []byte(meta)); err != nil {
		return err
	}
	for i := range e.lines {
		kind, info, payload := e.agStep(i, traj)
		if err := db.Exec("INSERT INTO steps(idx,step_type,status,metadata,step_payload) VALUES(?,?,3,?,?)", i, kind, []byte(info), []byte(payload)); err != nil {
			return err
		}
	}
	return nil
}

func (e localSession) verifyTrajectory(path, traj string) error {
	db, err := OpenSourceDB(path)
	if err != nil {
		return err
	}
	defer db.Close()
	row, err := db.One("SELECT cascade_id FROM trajectory_meta WHERE trajectory_id=?", traj)
	if err != nil {
		return err
	}
	if row["cascade_id"] != e.id {
		return errSessionMismatch
	}
	for i := range e.lines {
		kind, _, payload := e.agStep(i, traj)
		row, err = db.One("SELECT step_type,step_payload FROM steps WHERE idx=?", i)
		if err != nil {
			return err
		}
		data, _ := row["step_payload"].([]byte)
		if integer(row["step_type"]) != kind || !bytes.Equal(data, payload) {
			return errSessionMismatch
		}
	}
	return nil
}

func sessionURI(cwd string) string {
	path := filepath.ToSlash(cwd)
	if runtime.GOOS == "windows" {
		path = "/" + path
	}
	uri := (&url.URL{Scheme: "file", Path: path}).String()
	return uri
}

func (e localSession) antigravityProject(db *Store, uri string) (string, error) {
	dir := filepath.Join(filepath.Dir(e.root), "conversations")
	workspaces := jsonText([]string{uri})
	appDir := agAppDataDir(e.root)
	// 仅接受已有项目的单工作区归属，不移植原会话的执行状态和账号信息。
	prior, err := db.One("SELECT conversation_id,project_id FROM conversation_summaries WHERE workspace_uris=? AND app_data_dir=? AND project_id<>'' AND conversation_id<>? ORDER BY last_modified_time DESC LIMIT 1", workspaces, appDir, e.id)
	if err != nil {
		return "", err
	}
	project := str(prior["project_id"])
	if !agProjectID.MatchString(project) || !threadUUID.MatchString(str(prior["conversation_id"])) {
		return "", errProjectSession
	}
	sample, err := OpenSourceDB(filepath.Join(dir, str(prior["conversation_id"])+".db"))
	if err != nil {
		return "", err
	}
	v, err := sample.One("PRAGMA user_version")
	if err == nil && integer(v["user_version"]) == 1 {
		v, err = sample.One("SELECT step_format FROM steps WHERE step_type=14 ORDER BY idx LIMIT 1")
	} else {
		v = nil
	}
	sample.Close()
	if err != nil || v["step_format"] != int64(0) {
		return "", errSessionLayout
	}

	return project, nil
}

func (e localSession) installAntigravity() (M, error) {
	dir := filepath.Join(filepath.Dir(e.root), "conversations")
	if !localTransferDirectory(dir) {
		return nil, errSessionLayout
	}
	db, err := sessionDatabase(e.root)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	uri := sessionURI(e.cwd)
	workspaces := jsonText([]string{uri})
	project, err := e.antigravityProject(db, uri)
	if err != nil {
		return nil, err
	}
	dest := filepath.Join(dir, e.id+".db")
	traj := sessionUUID("trajectory/" + e.id)
	if st, err := os.Lstat(dest); err == nil {
		if !st.Mode().IsRegular() {
			return nil, errSessionLayout
		}
		row, err := db.One("SELECT project_id FROM conversation_summaries WHERE conversation_id=?", e.id)
		if err != nil {
			return nil, err
		}
		if row["project_id"] != project {
			return nil, errSessionMismatch
		}
		if err = e.verifyTrajectory(dest, traj); err != nil {
			return nil, err
		}
		return e.receipt(dest, true), nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	workspace := agRecord{}.text(1, uri).text(2, uri)
	stamp := time.Now().UTC()
	ts := agTime(stamp.UnixMilli())
	meta := agRecord{}.field(1, workspace).field(2, ts).text(3, importUUID()).text(6, e.id).text(7, uri).text(18, project)
	temp, err := os.CreateTemp(dir, ".memodock-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(temp.Name())
	if err = temp.Close(); err != nil {
		return nil, err
	}
	file, err := sessionDatabase(temp.Name())
	if err != nil {
		return nil, err
	}
	err = file.Transaction(func(tx *Store) error { return e.writeTrajectory(tx, traj, meta) })
	if err = errors.Join(err, file.Close()); err != nil {
		return nil, err
	}
	if err = e.verifyTrajectory(temp.Name(), traj); err != nil {
		return nil, err
	}
	last := len(e.lines) - 1
	for e.lines[last].role != "user" {
		last--
	}
	summary := agRecord{}.text(1, e.title).number(2, len(e.lines)).field(3, ts).text(4, traj).number(5, 1).field(7, ts).field(9, workspace).field(10, ts).field(15, agRecord{}.text(1, e.title).field(7, ts)).number(16, last).field(17, meta).number(22, 4).number(28, 4)
	created := stamp.Format("2006-01-02 15:04:05.000000-07:00")
	if err = os.Link(temp.Name(), dest); err != nil {
		return nil, err
	}
	appDir := agAppDataDir(e.root)
	err = db.Transaction(func(tx *Store) error {
		if err := tx.Exec("INSERT INTO conversation_summaries(conversation_id,title,preview,step_count,last_modified_time,workspace_uris,status,project_id,last_user_input_time,last_user_input_step_index,app_data_dir,raw_summary) VALUES(?,?,?,?,?,?,'CASCADE_RUN_STATUS_IDLE',?,?,?,?,?)",
			e.id, e.title, storeClip(e.lastQuestion, 160), len(e.lines), created, workspaces, project, created, last, appDir, []byte(summary)); err != nil {
			return err
		}
		item, err := tx.One("SELECT step_count,project_id FROM conversation_summaries WHERE conversation_id=?", e.id)
		if err != nil {
			return err
		}
		if integer(item["step_count"]) != len(e.lines) || item["project_id"] != project {
			return errSessionMismatch
		}
		return nil
	})
	if err != nil {
		return nil, errors.Join(err, os.Remove(dest))
	}
	return e.receipt(dest, false), nil
}
