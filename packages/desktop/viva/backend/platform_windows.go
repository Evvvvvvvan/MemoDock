package backend

import (
	"os"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

const addressInUse = windows.WSAEADDRINUSE
const diskFull = windows.ERROR_DISK_FULL

func lockColdArchive(path string) *os.File {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil
	}
	handle, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil
	}
	return os.NewFile(uintptr(handle), path)
}

func collectBirth(st os.FileInfo) string {
	if meta, ok := st.Sys().(*syscall.Win32FileAttributeData); ok && meta.CreationTime.Nanoseconds() > 0 {
		return iso(time.Unix(0, meta.CreationTime.Nanoseconds()))
	}
	return iso(st.ModTime())
}

func zipAvailableSpace(file *os.File) (uint64, error) {
	dir, err := windows.UTF16PtrFromString(filepath.Dir(file.Name()))
	if err != nil {
		return 0, err
	}
	var available uint64
	err = windows.GetDiskFreeSpaceEx(dir, &available, nil, nil)
	return available, err
}
