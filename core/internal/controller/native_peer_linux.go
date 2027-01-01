//go:build linux

package controller

import (
	"net"
	"os"
	"syscall"
)

func modulePeer(c *net.UnixConn) bool {
	raw, e := c.SyscallConn()
	if e != nil {
		return false
	}
	ok := false
	e = raw.Control(func(fd uintptr) {
		u, err := syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
		ok = err == nil && int(u.Uid) == os.Getuid()
	})
	return e == nil && ok
}
