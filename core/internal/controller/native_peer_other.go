//go:build !linux

package controller

import "net"

func modulePeer(c *net.UnixConn) bool { return false }
