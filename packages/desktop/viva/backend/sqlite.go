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
	"unsafe"
)

type sqliteConn struct {
	mu          sync.Mutex
	db          *C.sqlite3
	integrity   string
	temporary   string
	archiveLock *os.File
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

// 只允许向已存在的客户端会话库追加，不能在错误路径建空库或执行本应用的迁移。
func sessionDatabase(path string) (*Store, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errSessionLayout
	}
	db, err := openSQLFlags(filepath.Dir(path), path, C.SQLITE_OPEN_READWRITE)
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
		rc = C.sqlite3_busy_timeout(handle, 8000)
	}
	if err := s.sqlError(rc); err != nil {
		return nil, errors.Join(err, s.Close())
	}
	return s, nil
}

func OpenSnapshot(dir string) (*Store, error) {
	return openReadSnapshot(filepath.Join(dir, "memodock.db"), true)
}

// 本应用的首屏快照只读取现有归档，不建库、不迁移。系统 SQLite 在 WAL 已干净
// 关闭时需要为既有文件建立锁和空日志，因此只给本应用归档保留这项权限。
func OpenStartupSnapshot(dir string) (*Store, error) {
	return beginSnapshot(filepath.Join(dir, "memodock.db"), C.SQLITE_OPEN_READWRITE, "")
}

func beginSnapshot(path string, flags C.int, options string) (*Store, error) {
	dir := filepath.Dir(path)
	if options != "" {
		if strings.IndexByte(path, 0) >= 0 {
			return nil, errors.New("无效数据库路径")
		}
		path = "file:" + url.PathEscape(path) + "?" + options
		flags |= C.SQLITE_OPEN_URI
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

func needsPrivateWALSnapshot(path string) (bool, error) {
	if runtime.GOOS != "windows" {
		return false, nil
	}
	source, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer source.Close()
	var header [20]byte
	if _, err := io.ReadFull(source, header[:]); err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return false, nil
		}
		return false, err
	}
	if string(header[:16]) != "SQLite format 3\x00" || (header[18] != 2 && header[19] != 2) {
		return false, nil
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		info, err := os.Lstat(path + suffix)
		if errors.Is(err, os.ErrNotExist) {
			return true, nil
		}
		if err != nil {
			return false, err
		}
		if !info.Mode().IsRegular() {
			return false, errors.New("外部 WAL 辅助文件类型异常")
		}
		if suffix == "-shm" && (info.Size() == 0 || info.Size()%32768 != 0) {
			return true, nil
		}
	}
	return false, nil
}

// 外部库始终以严格只读模式打开。系统 SQLite 无法为冷关闭的 WAL 库打开只读
// 连接时，仅复制没有日志且复制期间未变化的主文件，禁止在原始目录生成侧文件。
func OpenSourceDB(path string) (*Store, error) {
	return openReadSnapshot(path, false)
}

func openReadSnapshot(path string, archive bool) (*Store, error) {
	private, err := needsPrivateWALSnapshot(path)
	if err != nil {
		return nil, err
	}
	if private {
		if archive {
			if lock := lockColdArchive(path); lock != nil {
				if !cleanSnapshotSource(path) {
					lock.Close()
					return nil, errors.New("归档存在未写回的日志，无法安全读取")
				}
				snapshot, err := beginSnapshot(path, C.SQLITE_OPEN_READONLY, "immutable=1")
				if err != nil {
					return nil, errors.Join(err, lock.Close())
				}
				snapshot.conn.archiveLock = lock
				return snapshot, nil
			}
		}
		return copySourceSnapshot(path, errors.New("外部 WAL 库无法安全创建只读快照"), io.Copy)
	}
	options := ""
	if runtime.GOOS == "windows" {
		options = "readonly_shm=1"
	}
	snapshot, err := beginSnapshot(path, C.SQLITE_OPEN_READONLY, options)
	if sqliteCode(err) != int(C.SQLITE_CANTOPEN) {
		return snapshot, err
	}
	return copySourceSnapshot(path, err, io.Copy)
}

func cleanSnapshotSource(path string) bool {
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

func copySourceSnapshot(path string, err error, copyData func(io.Writer, io.Reader) (int64, error)) (_ *Store, resultErr error) {
	defer func() {
		if errors.Is(resultErr, diskFull) || sqliteCode(resultErr) == int(C.SQLITE_FULL) {
			resultErr = fmt.Errorf("创建只读快照的临时空间不足：%w", resultErr)
		}
	}()
	source, e := os.Open(path)
	if e != nil {
		return nil, err
	}
	defer source.Close()
	initial, e := source.Stat()
	if e != nil || !initial.Mode().IsRegular() {
		return nil, err
	}
	if !cleanSnapshotSource(path) {
		return nil, err
	}
	dir, e := os.MkdirTemp("", "memodock-snapshot-*")
	if e != nil {
		return nil, e
	}
	keep := false
	defer func() {
		if !keep {
			os.RemoveAll(dir)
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
	if e != nil || !os.SameFile(initial, current) || !initial.ModTime().Equal(current.ModTime()) || initial.Size() != n || current.Size() != n || !cleanSnapshotSource(path) {
		return nil, errors.New("读取时源库已变化，请重试")
	}
	s, e := beginSnapshot(copyPath, C.SQLITE_OPEN_READWRITE, "")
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
	if c.archiveLock != nil {
		return c.archiveLock.Close()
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
	err := s.withConn(func(tx *Store) error {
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
			rows = append(rows, row)
			if first {
				return nil
			}
		}
	})
	return rows, err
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
