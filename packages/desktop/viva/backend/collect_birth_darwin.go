package backend

import (
	"io/fs"
	"syscall"
	"time"
)

func collectBirth(st fs.FileInfo) string {
	if meta, ok := st.Sys().(*syscall.Stat_t); ok && meta.Birthtimespec.Sec > 0 {
		return iso(time.Unix(meta.Birthtimespec.Unix()))
	}
	return iso(st.ModTime())
}
