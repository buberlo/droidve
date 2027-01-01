// Package smbshare opens a signed SMB connection for a single operation.
package smbshare

import (
	"fmt"
	"net"
	"time"

	"github.com/hirochachacha/go-smb2"
)

type Login struct {
	Host, Share, User, Password, Domain string
	Port                                uint16
}

func (q Login) Mount() (*smb2.Share, net.Conn, func(), error) {
	if q.Port == 0 {
		q.Port = 445
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(q.Host, fmt.Sprint(q.Port)), 8*time.Second)
	if err != nil {
		return nil, nil, nil, err
	}
	conn.SetDeadline(time.Now().Add(20 * time.Second))
	dialer := smb2.Dialer{Negotiator: smb2.Negotiator{RequireMessageSigning: true}, Initiator: &smb2.NTLMInitiator{User: q.User, Password: q.Password, Domain: q.Domain}}
	sess, err := dialer.Dial(conn)
	if err != nil {
		conn.Close()
		return nil, nil, nil, err
	}
	share, err := sess.Mount(q.Share)
	if err != nil {
		conn.Close()
		return nil, nil, nil, err
	}
	return share, conn, func() {
		conn.SetDeadline(time.Now().Add(4 * time.Second))
		share.Umount()
		sess.Logoff()
		conn.Close()
	}, nil
}
