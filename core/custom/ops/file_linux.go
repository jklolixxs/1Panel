package ops

import (
	"os"
	"syscall"
)

func noFollow() int { return syscall.O_NONBLOCK | syscall.O_NOFOLLOW }
func metadata(st os.FileInfo) (int, int, bool) {
	info, ok := st.Sys().(*syscall.Stat_t)
	if !ok || info.Nlink != 1 {
		return 0, 0, false
	}
	return int(info.Uid), int(info.Gid), true
}
func setOwner(f *os.File, uid, gid int) error {
	if os.Geteuid() != 0 && uid == os.Geteuid() && gid == os.Getegid() {
		return nil
	}
	return f.Chown(uid, gid)
}
