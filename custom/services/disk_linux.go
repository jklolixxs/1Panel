package main

import (
	"os"
	"syscall"
)

func diskHealth(h *health) {
	var stat syscall.Statfs_t
	if syscall.Statfs("/", &stat) == nil {
		h.Disk = int64(stat.Blocks) * stat.Bsize
		h.Free = int64(stat.Bavail) * stat.Bsize
	}
}
func oneLink(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st.Nlink == 1
}
