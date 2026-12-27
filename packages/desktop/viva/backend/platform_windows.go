package backend

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

const addressInUse = windows.WSAEADDRINUSE
const diskFull = windows.ERROR_DISK_FULL

func sourceHasLinks(path string, _ os.FileInfo) (bool, error) {
	file, err := os.Open(path)
	if err != nil {
		return false, err
	}
	var info windows.ByHandleFileInformation
	err = windows.GetFileInformationByHandle(windows.Handle(file.Fd()), &info)
	return info.NumberOfLinks > 1, errors.Join(err, file.Close())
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
