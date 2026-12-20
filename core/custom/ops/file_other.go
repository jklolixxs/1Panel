//go:build !linux

package ops

import "os"

func noFollow() int                         { return 0 }
func metadata(os.FileInfo) (int, int, bool) { return 0, 0, true }
func setOwner(*os.File, int, int) error     { return nil }
