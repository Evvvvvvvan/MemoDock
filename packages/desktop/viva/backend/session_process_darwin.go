package backend

import (
	"strings"

	"golang.org/x/sys/unix"
)

func sessionAppRunning(name string) (bool, error) {
	processes, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return false, err
	}
	for _, p := range processes {
		if strings.EqualFold(unix.ByteSliceToString(p.Proc.P_comm[:]), name) {
			return true, nil
		}
	}
	return false, nil
}
