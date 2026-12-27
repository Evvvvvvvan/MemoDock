//go:build !windows

package backend

import (
	"os"
	"syscall"
)

const addressInUse = syscall.EADDRINUSE
const diskFull = syscall.ENOSPC

func sourceHasLinks(_ string, info os.FileInfo) (bool, error) {
	return info.Sys().(*syscall.Stat_t).Nlink > 1, nil
}

func zipAvailableSpace(file *os.File) (uint64, error) {
	var disk syscall.Statfs_t
	if err := syscall.Fstatfs(int(file.Fd()), &disk); err != nil {
		return 0, err
	}
	return uint64(disk.Bavail) * uint64(disk.Bsize), nil
}
