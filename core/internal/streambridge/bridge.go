// Package streambridge forwards full-duplex TCP connections.
package streambridge

import (
	"io"
	"net"
	"sync/atomic"
	"time"
)

// Relay preserves a response after request EOF. first may contain bytes
// buffered by an HTTP CONNECT parser. The caller owns both connections.
func Relay(client net.Conn, first io.Reader, server net.Conn) {
	relay(client, first, server, time.Minute)
}

func relay(client net.Conn, first io.Reader, server net.Conn, idle time.Duration) {
	done := make(chan bool, 2)
	var progress atomic.Bool
	pump := func(dst net.Conn, src io.Reader) {
		buf := make([]byte, 32<<10)
		for {
			n, err := src.Read(buf)
			if n > 0 {
				if written, e := dst.Write(buf[:n]); e != nil || written != n {
					done <- false
					return
				}
				progress.Store(true)
			}
			if err != nil {
				writer, ok := dst.(interface{ CloseWrite() error })
				done <- err == io.EOF && ok && writer.CloseWrite() == nil
				return
			}
		}
	}
	go pump(server, first)
	go pump(client, server)
	if <-done {
		// Bound abandoned half-open connections without truncating active streams.
		progress.Store(false)
		ticker := time.NewTicker(idle)
		defer ticker.Stop()
	wait:
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				if !progress.Swap(false) {
					break wait
				}
			}
		}
	}
	client.Close()
	server.Close()
	<-done
}
