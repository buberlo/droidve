package iscsishare

import (
	"context"
	"fmt"

	"log/slog"
	"net"
	"os"
	"regexp"
	"time"

	"github.com/uiscsi/uiscsi"
)

var IQN = regexp.MustCompile(`^iqn\.[0-9]{4}-[0-9]{2}\.[a-zA-Z0-9.-]+:[a-zA-Z0-9.:_-]+$`)

type Endpoint struct {
	Host, Share, Initiator, User, Password string
	Port, LUN                              uint16
}

func (q Endpoint) Dial() (*uiscsi.Session, int64, error) {
	if q.Port == 0 {
		q.Port = 3260
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	opts := []uiscsi.Option{
		uiscsi.WithLogger(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))),
		uiscsi.WithKeepaliveInterval(120 * time.Second),
		uiscsi.WithInitiatorName(q.Initiator),
		uiscsi.WithTarget(q.Share),
		uiscsi.WithDialTimeout(8 * time.Second),
	}
	if q.User != "" {
		opts = append(opts,
			uiscsi.WithCHAP(q.User, q.Password))
	}
	session, err := uiscsi.Dial(ctx, net.JoinHostPort(q.Host, fmt.Sprint(q.Port)), opts...)
	if err != nil {
		return nil, 0, err
	}

	size, err := session.SCSI().ReadCapacity(ctx, uint64(q.LUN))
	if err != nil || size.BlockSize != 512 || size.LogicalBlocks > 8+(256<<21) || size.LogicalBlocks <= 8 {
		session.Close()
		return nil, 0, os.ErrInvalid
	}
	return session, int64(size.LogicalBlocks) * 512, nil
}
