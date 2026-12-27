//go:build unix

package otel

import (
	"os"
	"syscall"
)

// inodeOf returns the inode number of the file, or 0 when it is not available.
func inodeOf(info os.FileInfo) int64 {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0
	}
	return int64(st.Ino) //nolint:gosec // an inode fits in int64 in practice
}
