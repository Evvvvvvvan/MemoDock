//go:build !windows

package backend

import (
	"os"
	"syscall"
)

const addressInUse = syscall.EADDRINUSE
const diskFull = syscall.ENOSPC

func lockColdArchive(path string) *os.File { return nil }

func zipAvailableSpace(file *os.File) (uint64, error) {
	var disk syscall.Statfs_t
	if err := syscall.Fstatfs(int(file.Fd()), &disk); err != nil {
		return 0, err
	}
	return uint64(disk.Bavail) * uint64(disk.Bsize), nil
}
