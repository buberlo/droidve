package nfsshare

import (
	"github.com/willscott/go-nfs-client/nfs"
	"github.com/willscott/go-nfs-client/nfs/rpc"
)

type Export struct {
	Host, Share string
	Port        uint16
	UID, GID    uint32
}

func (q Export) Mount() (*nfs.Target, error) {
	var mount *nfs.Mount
	var err error
	if q.Port == 0 {
		mount, err = nfs.DialMount(q.Host, 0)
	} else {
		var client *rpc.Client
		client, err = nfs.DialServiceAtPort(q.Host, int(q.Port))
		mount = &nfs.Mount{Client: client}
	}
	if err != nil {
		return nil, err
	}
	if q.Port == 0 {
		defer mount.Close()
	}
	target, err := mount.Mount(q.Share, rpc.NewAuthUnix("droidve", q.UID, q.GID).Auth())
	if err != nil {
		if q.Port != 0 {
			mount.Close()
		}
		return nil, err
	}
	return target, nil
}
