//go:build !linux

package main

import "os"

func diskHealth(*health)       {}
func oneLink(os.FileInfo) bool { return true }
