//go:build !unix

package xray

import "os"

const nonblock = 0

func regular(f os.FileInfo) bool     { return f.Mode().IsRegular() }
func attributes(f os.FileInfo) attrs { return private }
