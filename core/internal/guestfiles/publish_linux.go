//go:build linux

package guestfiles

import (
	"golang.org/x/sys/unix"
	"os"
)

// Android can prohibit hard links even inside the same directory.
func publishExclusive(_ *os.Root, dir int, stage, name string) error {
	return unix.Renameat2(dir, stage, dir, name, unix.RENAME_NOREPLACE)
}
