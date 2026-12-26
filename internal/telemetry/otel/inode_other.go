//go:build !unix

package otel

import "os"

// inodeOf returns 0: there is no inode on this platform.
func inodeOf(os.FileInfo) int64 { return 0 }
