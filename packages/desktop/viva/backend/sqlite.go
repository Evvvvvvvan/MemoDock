package backend

/*
#cgo LDFLAGS: -lsqlite3
#cgo darwin LDFLAGS: -framework CoreFoundation
#include <stdlib.h>
#ifdef __APPLE__
#include <CoreFoundation/CoreFoundation.h>
#include <fcntl.h>
#include <sys/clonefile.h>
#elif defined(_WIN32)
#include "text_windows.h"
#endif
#include <sqlite3.h>

static int md_session_triggers(sqlite3 *db, int enabled) {
	return sqlite3_db_config(db, SQLITE_DBCONFIG_ENABLE_TRIGGER, enabled, NULL);
}
static int md_clone(int fd, const char *target) {
#ifdef __APPLE__
	return fclonefileat(fd, AT_FDCWD, target, 0);
#else
	return -1;
#endif
}
static int md_tag_order(const char *a, int na, const char *b, int nb) {
#ifdef __APPLE__
	CFStringRef first = CFStringCreateWithBytes(NULL, (const UInt8 *)a, na, kCFStringEncodingUTF8, false);
	CFStringRef second = CFStringCreateWithBytes(NULL, (const UInt8 *)b, nb, kCFStringEncodingUTF8, false);
	CFLocaleRef locale = CFLocaleCreate(NULL, CFSTR("zh_CN"));
	int order = 0;
	if (first && second && locale) {
		order = CFStringCompareWithOptionsAndLocale(first, second, CFRangeMake(0, CFStringGetLength(first)), kCFCompareLocalized, locale);
	}
	if (locale) CFRelease(locale);
	if (first) CFRelease(first);
	if (second) CFRelease(second);
	return order;
#elif defined(_WIN32)
	int n1, n2;
	WCHAR *first = md_wide(a, na, &n1);
	WCHAR *second = md_wide(b, nb, &n2);
	int order = 0;
	if (first && second) {
		order = CompareStringEx(L"zh-CN", 0, first, n1, second, n2, NULL, NULL, 0);
	}
	free(first);
	free(second);
	return order ? order - CSTR_EQUAL : 0;
#else
	return 0;
#endif
}
static int md_text(sqlite3_stmt *st, int index, const char *text, int len) {
	return sqlite3_bind_text(st, index, text ? text : "", len, SQLITE_TRANSIENT);
}
static int md_blob(sqlite3_stmt *st, int index, const void *data, int len) {
	return sqlite3_bind_blob(st, index, data ? data : "", len, SQLITE_TRANSIENT);
}
*/
import "C"

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"
)

type sqliteConn struct {
	mu        sync.Mutex
	db        *C.sqlite3
	integrity string
	temporary string
	source    *sourceAccess
}

// 一个连接同一时刻只归一个操作使用，事务中的方法共享已持锁的连接。
// 只读快照独立打开，使长时间的召回与导出不阻塞当前连接。
type Store struct {
	Dir          string
	Readonly     bool
	conn         *sqliteConn
	locked, inTx bool
}

type sqliteError struct {
	code    int
	message string
}

func (e *sqliteError) Error() string { return fmt.Sprintf("SQLite (%d): %s", e.code, e.message) }

func (s *Store) sqlError(code C.int) error {
	if code == C.SQLITE_OK {
		return nil
	}
	return &sqliteError{int(code) & 255, C.GoString(C.sqlite3_errmsg(s.conn.db))}
}

func sqliteCode(err error) int {
	var e *sqliteError
	if errors.As(err, &e) {
		return e.code
	}
	return -1
}

func openSQLite(dir, path string, readonly bool) (*Store, error) {
	flags := C.int(C.SQLITE_OPEN_READWRITE | C.SQLITE_OPEN_CREATE)
	if readonly {
		flags = C.SQLITE_OPEN_READONLY
	}
	return openSQLFlags(dir, path, flags)
}

const sqliteBusyMillis = 8000

type sourceAccess struct {
	file   os.FileInfo
	write  bool
	closed chan struct{}
}

var sourceAccessMu sync.Mutex
var sourceFiles = make(map[*sourceAccess]struct{})

func (a *sourceAccess) release() {
	sourceAccessMu.Lock()
	delete(sourceFiles, a)
	close(a.closed)
	sourceAccessMu.Unlock()
}

// 同一进程内的 SQLite 连接会共用文件的首个 WAL 映射。外部库只读扫描和会话导入
// 不能共用这份映射，按文件身份排队，其他文件和并行读取仍可继续。
func openClientDatabase(path string, info os.FileInfo, write bool) (*Store, error) {
	access := &sourceAccess{file: info, write: write, closed: make(chan struct{})}
	var wait []<-chan struct{}
	sourceAccessMu.Lock()
	for current := range sourceFiles {
		if (write || current.write) && os.SameFile(info, current.file) {
			wait = append(wait, current.closed)
		}
	}
	sourceFiles[access] = struct{}{}
	sourceAccessMu.Unlock()
	if len(wait) > 0 {
		timeout := time.After(sqliteBusyMillis * time.Millisecond)
		for _, closed := range wait {
			select {
			case <-closed:
			case <-timeout:
				access.release()
				return nil, &sqliteError{int(C.SQLITE_BUSY), "会话库正在使用，请稍后重试"}
			}
		}
		// 等待期间客户端可能替换了数据库，写入前必须保持原来的文件身份。
		if now, err := os.Lstat(path); err != nil || !os.SameFile(info, now) {
			access.release()
			if err != nil {
				return nil, err
			}
			return nil, errors.New("会话库已变化，请重试")
		}
	}
	var db *Store
	var err error
	if write {
		db, err = openSQLFlags(filepath.Dir(path), path, C.SQLITE_OPEN_READWRITE)
	} else {
		db, err = openSourceSnapshot(path)
	}
	if err != nil || db.conn.temporary != "" {
		access.release()
	} else {
		db.conn.source = access
	}
	return db, err
}

// 只允许向已存在的客户端会话库追加，不能在错误路径建空库或执行本应用的迁移。
func sessionDatabase(path string) (*Store, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errSessionLayout
	}
	db, err := openClientDatabase(path, info, true)
	if err != nil {
		return nil, err
	}
	for _, sql := range []string{"PRAGMA trusted_schema=OFF", "PRAGMA foreign_keys=ON"} {
		if err = db.Exec(sql); err != nil {
			return nil, errors.Join(err, db.Close())
		}
	}
	return db, nil
}

// 仅用于已独占的会话写事务，开关只影响该次导入创建的连接。
func (s *Store) sessionTriggers(enabled bool) error {
	if !s.locked || !s.inTx || s.Readonly {
		return errSessionLayout
	}
	var flag C.int
	if enabled {
		flag = 1
	}
	return s.sqlError(C.md_session_triggers(s.conn.db, flag))
}

func openSQLFlags(dir, path string, flags C.int) (*Store, error) {
	if path == "" || strings.IndexByte(path, 0) >= 0 {
		return nil, errors.New("无效数据库路径")
	}
	name := C.CString(path)
	defer C.free(unsafe.Pointer(name))
	flags |= C.SQLITE_OPEN_FULLMUTEX
	s := &Store{Dir: dir, Readonly: flags&C.SQLITE_OPEN_READONLY != 0, conn: &sqliteConn{integrity: "ok"}}
	var handle *C.sqlite3
	rc := C.sqlite3_open_v2(name, &handle, flags, nil)
	s.conn.db = handle
	if rc == C.SQLITE_OK {
		rc = C.sqlite3_busy_timeout(handle, sqliteBusyMillis)
	}
	if err := s.sqlError(rc); err != nil {
		return nil, errors.Join(err, s.Close())
	}
	return s, nil
}

func OpenSnapshot(dir string) (*Store, error) {
	path := filepath.Join(dir, "memodock.db")
	if runtime.GOOS == "windows" {
		// 冷读通过私有副本避免创建日志，不能在快照存续期间禁止桌面写入。
		s, err := OpenSourceDB(path)
		if err == nil {
			s.Dir = dir
		}
		return s, err
	}
	s, err := beginSnapshot(path, C.SQLITE_OPEN_READONLY)
	if sqliteCode(err) == int(C.SQLITE_CANTOPEN) {
		return coldSnapshot(path)
	}
	return s, err
}

// 本应用的首屏快照只读取现有归档，不建库、不迁移。系统 SQLite 在 WAL 已干净
// 关闭时需要为既有文件建立锁和空日志，因此只给本应用归档保留这项权限。
func OpenStartupSnapshot(dir string) (*Store, error) {
	return beginSnapshot(filepath.Join(dir, "memodock.db"), C.SQLITE_OPEN_READWRITE)
}

func beginSnapshot(path string, flags C.int) (*Store, error) {
	dir := filepath.Dir(path)
	if flags&C.SQLITE_OPEN_URI != 0 {
		// 只读连接仍可能写入共享索引，外部来源必须同时限制共享内存的打开方式。
		path = "file:" + url.PathEscape(path) + "?readonly_shm=1"
	}
	s, err := openSQLFlags(dir, path, flags)
	if err != nil {
		return nil, err
	}
	s.Readonly = true
	if err = s.Exec("PRAGMA query_only=ON; PRAGMA trusted_schema=OFF; BEGIN; SELECT count(*) FROM sqlite_schema"); err != nil {
		return nil, errors.Join(err, s.Close())
	}
	s.inTx = true
	return s, nil
}

// 外部库始终以严格只读模式打开。系统 SQLite 无法为冷关闭的 WAL 库打开只读
// 连接时，仅复制没有日志且复制期间未变化的主文件，禁止在原始目录生成侧文件。
func OpenSourceDB(path string) (*Store, error) {
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	return openClientDatabase(path, info, false)
}

func openSourceSnapshot(path string) (*Store, error) {
	wal, err := os.Lstat(path + "-wal")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if wal != nil && !wal.Mode().IsRegular() {
		return nil, errors.New("来源日志不是普通文件")
	}
	if wal != nil {
		shm, e := os.Lstat(path + "-shm")
		if e != nil && !errors.Is(e, os.ErrNotExist) {
			return nil, e
		}
		// Windows共享索引按32 KiB分页，截断的页不能证明日志已完整映射。
		if shm != nil && shm.Mode().IsRegular() && shm.Size() > 0 && (runtime.GOOS != "windows" || shm.Size()%32768 == 0) {
			return beginSnapshot(path, C.SQLITE_OPEN_READONLY|C.SQLITE_OPEN_URI)
		}
		if wal.Size() > 0 {
			return nil, errors.New("来源有未写回的日志，无法读取共享索引，请稍后重试")
		}
	}

	// SQLite 打开干净关闭的 WAL 库时也可能在原目录创建空日志。
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	var header [20]byte
	_, err = io.ReadFull(file, header[:])
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		err = nil
	}
	if err = errors.Join(err, file.Close()); err != nil {
		return nil, err
	}
	if string(header[:16]) == "SQLite format 3\x00" && (header[18] == 2 || header[19] == 2) {
		return coldSnapshot(path)
	}
	return beginSnapshot(path, C.SQLITE_OPEN_READONLY|C.SQLITE_OPEN_URI)
}

func coldSnapshot(path string) (*Store, error) {
	return copySourceSnapshot(path, io.Copy)
}

func copySourceSnapshot(path string, copyData func(io.Writer, io.Reader) (int64, error)) (_ *Store, resultErr error) {
	defer func() {
		if errors.Is(resultErr, diskFull) || sqliteCode(resultErr) == int(C.SQLITE_FULL) {
			resultErr = fmt.Errorf("创建只读快照的临时空间不足：%w", resultErr)
		}
	}()
	source, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer source.Close()
	initial, e := source.Stat()
	if e != nil {
		return nil, e
	}
	if !initial.Mode().IsRegular() {
		return nil, errors.New("来源数据库不是普通文件")
	}
	// 硬链接共享主文件，无法从一个名字推断另一个名字旁是否存在未写回的WAL。
	linked, e := sourceHasLinks(path, initial)
	if e != nil {
		return nil, e
	}
	if linked {
		return nil, errors.New("数据库有多个硬链接，无法确认最新记录。请改用客户端写入的原路径或独立副本。")
	}
	clean := func() bool {
		for _, suffix := range []string{"-wal", "-journal"} {
			info, problem := os.Lstat(path + suffix)
			if errors.Is(problem, os.ErrNotExist) {
				continue
			}
			if problem != nil || !info.Mode().IsRegular() || info.Size() != 0 {
				return false
			}
		}
		return true
	}
	if !clean() {
		return nil, errors.New("读取时源库已变化，请重试")
	}
	dir, e := os.MkdirTemp("", "memodock-snapshot-*")
	if e != nil {
		return nil, e
	}
	keep := false
	defer func() {
		if !keep {
			resultErr = errors.Join(resultErr, os.RemoveAll(dir))
		}
	}()
	copyPath := filepath.Join(dir, "snapshot.db")
	// APFS 共享未改动的数据页，跨卷或不支持克隆的文件系统才复制字节。
	target := C.CString(copyPath)
	cloned := C.md_clone(C.int(source.Fd()), target) == 0
	C.free(unsafe.Pointer(target))
	n := initial.Size()
	if cloned {
		if e := os.Chmod(copyPath, 0600); e != nil {
			return nil, e
		}
	} else {
		f, e := os.OpenFile(copyPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			return nil, e
		}
		n, e = copyData(f, source)
		if e = errors.Join(e, f.Close()); e != nil {
			return nil, e
		}
	}
	current, e := os.Stat(path)
	if e != nil || !os.SameFile(initial, current) || !initial.ModTime().Equal(current.ModTime()) || initial.Size() != n || current.Size() != n || !clean() {
		return nil, errors.New("读取时源库已变化，请重试")
	}
	s, e := beginSnapshot(copyPath, C.SQLITE_OPEN_READWRITE)
	if e != nil {
		return nil, e
	}
	s.conn.temporary = dir
	s.Dir = filepath.Dir(path)
	keep = true
	return s, nil
}

func (s *Store) Close() error {
	if s == nil || s.conn == nil {
		return nil
	}
	if s.locked {
		return errors.New("不能在事务内关闭数据库")
	}
	c := s.conn
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.db == nil {
		return nil
	}
	if err := s.sqlError(C.sqlite3_close(c.db)); err != nil {
		return err
	}
	c.db = nil
	if c.source != nil {
		c.source.release()
		c.source = nil
	}
	if c.temporary != "" {
		return os.RemoveAll(c.temporary)
	}
	return nil
}

func (s *Store) withConn(fn func(*Store) error) error {
	if s == nil || s.conn == nil {
		return errors.New("数据库未连接")
	}
	if s.locked {
		return fn(s)
	}
	s.conn.mu.Lock()
	defer s.conn.mu.Unlock()
	if s.conn.db == nil {
		return errors.New("数据库已关闭")
	}
	tx := *s
	tx.locked = true
	return fn(&tx)
}

func (s *Store) Transaction(fn func(*Store) error) error { return s.transaction(true, fn) }
func (s *Store) View(fn func(*Store) error) error        { return s.transaction(false, fn) }

func (s *Store) transaction(write bool, fn func(*Store) error) error {
	if write && s.Readonly {
		return errors.New("数据库只读")
	}
	return s.withConn(func(tx *Store) (err error) {
		if tx.inTx && !write {
			return fn(tx)
		}
		begin, commit, rollback := "BEGIN", "COMMIT", "ROLLBACK"
		if write {
			begin = "BEGIN IMMEDIATE"
		}
		if tx.inTx {
			begin = "SAVEPOINT md_inner"
			commit = "RELEASE md_inner"
			rollback = "ROLLBACK TO md_inner; RELEASE md_inner"
		}
		if err = tx.Exec(begin); err != nil {
			return err
		}
		nested := *tx
		nested.inTx = true
		finished := false
		defer func() {
			if !finished && C.sqlite3_get_autocommit(tx.conn.db) == 0 {
				err = errors.Join(err, tx.Exec(rollback))
			}
		}()
		if err = fn(&nested); err != nil {
			return err
		}
		err = tx.Exec(commit)
		finished = err == nil
		return err
	})
}

func bindSQLite(st *C.sqlite3_stmt, i C.int, a any) (C.int, error) {
	switch v := a.(type) {
	case nil:
		return C.sqlite3_bind_null(st, i), nil
	case bool:
		if v {
			return C.sqlite3_bind_int(st, i, 1), nil
		}
		return C.sqlite3_bind_int(st, i, 0), nil
	case int:
		return C.sqlite3_bind_int64(st, i, C.sqlite3_int64(v)), nil
	case int64:
		return C.sqlite3_bind_int64(st, i, C.sqlite3_int64(v)), nil
	case uint64:
		if v > math.MaxInt64 {
			return 0, errors.New("SQLite 整数越界")
		}
		return C.sqlite3_bind_int64(st, i, C.sqlite3_int64(v)), nil
	case int32:
		return C.sqlite3_bind_int(st, i, C.int(v)), nil
	case float32:
		return C.sqlite3_bind_double(st, i, C.double(v)), nil
	case float64:
		return C.sqlite3_bind_double(st, i, C.double(v)), nil
	case json.Number:
		if n, err := v.Int64(); err == nil {
			return bindSQLite(st, i, n)
		}
		n, err := v.Float64()
		if err != nil {
			return 0, err
		}
		return bindSQLite(st, i, n)
	case string:
		if len(v) > math.MaxInt32 {
			return 0, errors.New("文本过长")
		}
		return C.md_text(st, i, (*C.char)(unsafe.Pointer(unsafe.StringData(v))), C.int(len(v))), nil
	case []byte:
		if len(v) > math.MaxInt32 {
			return 0, errors.New("附件过大")
		}
		return C.md_blob(st, i, unsafe.Pointer(unsafe.SliceData(v)), C.int(len(v))), nil
	default:
		return 0, fmt.Errorf("不支持的 SQLite 参数类型 %T", a)
	}
}

func (s *Store) prepare(sql string, args []any) (*C.sqlite3_stmt, error) {
	if strings.IndexByte(sql, 0) >= 0 {
		return nil, errors.New("无效 SQL")
	}
	query := C.CString(sql)
	defer C.free(unsafe.Pointer(query))
	var st *C.sqlite3_stmt
	if err := s.sqlError(C.sqlite3_prepare_v2(s.conn.db, query, -1, &st, nil)); err != nil {
		return nil, err
	}
	if st == nil {
		return nil, errors.New("缺少 SQL 语句")
	}
	if n := int(C.sqlite3_bind_parameter_count(st)); n != len(args) {
		C.sqlite3_finalize(st)
		return nil, fmt.Errorf("SQL 参数个数不匹配，需 %d，收到 %d", n, len(args))
	}
	for i, arg := range args {
		rc, err := bindSQLite(st, C.int(i+1), arg)
		if err == nil {
			err = s.sqlError(rc)
		}
		if err != nil {
			C.sqlite3_finalize(st)
			return nil, err
		}
	}
	return st, nil
}

func (s *Store) exec(sql string, args []any) error {
	if len(args) == 0 {
		if strings.IndexByte(sql, 0) >= 0 {
			return errors.New("无效 SQL")
		}
		query := C.CString(sql)
		defer C.free(unsafe.Pointer(query))
		return s.sqlError(C.sqlite3_exec(s.conn.db, query, nil, nil, nil))
	}
	st, err := s.prepare(sql, args)
	if err != nil {
		return err
	}
	defer C.sqlite3_finalize(st)
	for {
		switch rc := C.sqlite3_step(st); rc {
		case C.SQLITE_ROW:
			continue
		case C.SQLITE_DONE:
			return nil
		default:
			return s.sqlError(rc)
		}
	}
}

func (s *Store) Exec(sql string, args ...any) error {
	return s.withConn(func(tx *Store) error { return tx.exec(sql, args) })
}

func (s *Store) Changes(sql string, args ...any) (int, error) {
	var n int
	err := s.withConn(func(tx *Store) error {
		if err := tx.exec(sql, args); err != nil {
			return err
		}
		n = int(C.sqlite3_changes(tx.conn.db))
		return nil
	})
	return n, err
}

func (s *Store) rows(sql string, args []any, first bool) ([]M, error) {
	rows := []M{}
	err := s.eachRow(sql, args, func(row M) (bool, error) {
		rows = append(rows, row)
		return first, nil
	})
	return rows, err
}

// 逐条消费结果，调用方在收集到足够的有效记录后可提前停止。
func (s *Store) eachRow(sql string, args []any, visit func(M) (stop bool, err error)) error {
	return s.withConn(func(tx *Store) error {
		st, err := tx.prepare(sql, args)
		if err != nil {
			return err
		}
		defer C.sqlite3_finalize(st)
		names := make([]string, int(C.sqlite3_column_count(st)))
		for i := range names {
			names[i] = C.GoString(C.sqlite3_column_name(st, C.int(i)))
		}
		for {
			rc := C.sqlite3_step(st)
			if rc == C.SQLITE_DONE {
				return nil
			}
			if rc != C.SQLITE_ROW {
				return tx.sqlError(rc)
			}
			row := make(M, len(names))
			for col, name := range names {
				i := C.int(col)
				switch C.sqlite3_column_type(st, i) {
				case C.SQLITE_INTEGER:
					row[name] = int64(C.sqlite3_column_int64(st, i))
				case C.SQLITE_FLOAT:
					row[name] = float64(C.sqlite3_column_double(st, i))
				case C.SQLITE_TEXT:
					v := C.sqlite3_column_text(st, i)
					row[name] = C.GoStringN((*C.char)(unsafe.Pointer(v)), C.sqlite3_column_bytes(st, i))
				case C.SQLITE_BLOB:
					v := C.sqlite3_column_blob(st, i)
					row[name] = C.GoBytes(v, C.sqlite3_column_bytes(st, i))
				default:
					row[name] = nil
				}
			}
			if stop, err := visit(row); stop || err != nil {
				return err
			}
		}
	})
}

func (s *Store) Query(sql string, args ...any) ([]M, error) { return s.rows(sql, args, false) }
func (s *Store) One(sql string, args ...any) (M, error) {
	rows, err := s.rows(sql, args, true)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return rows[0], nil
}

// SQLite 的备份事务让恢复结果对其他连接一次性可见，失败时保留目标库原有页面。
// 调用方独占源和目标连接，目标连接不能处于读写事务内。
func (s *Store) copyDatabaseFrom(source *Store) error {
	if s.Readonly || s.inTx {
		return errors.New("当前连接不支持恢复")
	}
	main := C.CString("main")
	defer C.free(unsafe.Pointer(main))
	copy := C.sqlite3_backup_init(s.conn.db, main, source.conn.db, main)
	if copy == nil {
		return s.sqlError(C.sqlite3_errcode(s.conn.db))
	}
	step := C.sqlite3_backup_step(copy, -1)
	finish := C.sqlite3_backup_finish(copy)
	if finish != C.SQLITE_OK {
		return s.sqlError(finish)
	}
	if step != C.SQLITE_DONE {
		return s.sqlError(step)
	}
	return nil
}

// 桌面端复用系统中文排序规则，避免同数量标签按编码顺序跳动。
func storeTagOrder(a, b string) int {
	order := C.md_tag_order((*C.char)(unsafe.Pointer(unsafe.StringData(a))), C.int(len(a)), (*C.char)(unsafe.Pointer(unsafe.StringData(b))), C.int(len(b)))
	if order == 0 {
		return strings.Compare(a, b)
	}
	return int(order)
}
