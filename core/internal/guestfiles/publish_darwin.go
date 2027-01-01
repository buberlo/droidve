//go:build darwin

package guestfiles

import (
	"golang.org/x/sys/unix"
	"os"
)

func publishExclusive(_ *os.Root, dir int, stage, name string) error {
	return unix.RenameatxNp(dir, stage, dir, name, unix.RENAME_EXCL)
}
