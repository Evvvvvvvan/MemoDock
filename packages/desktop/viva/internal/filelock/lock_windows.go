package filelock

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

func Open(path string) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_ALWAYS,
		windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, err
	}
	// 直接检查已打开的句柄，避免写入进程号时误覆盖链接指向的文件。
	var info windows.ByHandleFileInformation
	if err = windows.GetFileInformationByHandle(h, &info); err != nil {
		windows.CloseHandle(h)
		return nil, err
	}
	if info.FileAttributes&(windows.FILE_ATTRIBUTE_DIRECTORY|windows.FILE_ATTRIBUTE_REPARSE_POINT) != 0 || info.NumberOfLinks != 1 {
		windows.CloseHandle(h)
		return nil, &os.PathError{Op: "lock", Path: path, Err: os.ErrInvalid}
	}
	return os.NewFile(uintptr(h), path), nil
}

func Try(f *os.File) (bool, error) {
	return tryLock(f, windows.LOCKFILE_EXCLUSIVE_LOCK)
}

func TryShared(f *os.File) (bool, error) {
	return tryLock(f, 0)
}

func tryLock(f *os.File, flags uint32) (bool, error) {
	// Windows会拒绝读取锁定的字节。把锁放在进程号之后，便于第二个实例唤起窗口。
	err := windows.LockFileEx(windows.Handle(f.Fd()), flags|windows.LOCKFILE_FAIL_IMMEDIATELY,
		0, 1, 0, &windows.Overlapped{Offset: 64})
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return false, nil
	}
	return err == nil, err
}
