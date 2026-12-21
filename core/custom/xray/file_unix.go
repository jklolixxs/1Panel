//go:build unix

package xray

import (
	"os"
	"syscall"
)

const nonblock = syscall.O_NONBLOCK

func regular(f os.FileInfo) bool {
	return f.Mode().IsRegular() && f.Sys().(*syscall.Stat_t).Nlink == 1
}
func attributes(f os.FileInfo) attrs {
	st := f.Sys().(*syscall.Stat_t)
	return attrs{f.Mode().Perm(), int(st.Uid), int(st.Gid)}
}
