//go:build !darwin && !windows

package backend

import "io/fs"

func collectBirth(st fs.FileInfo) string { return iso(st.ModTime()) }
