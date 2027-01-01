package streambridge

import (
	"bufio"
	"io"
	"net"
	"testing"
	"time"
)

func pair(t *testing.T) (*net.TCPConn, *net.TCPConn) {
	t.Helper()
	l, e := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	a, e := net.DialTCP("tcp4", nil, l.Addr().(*net.TCPAddr))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { a.Close() })
	b, e := l.AcceptTCP()
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { b.Close() })
	for _, c := range []*net.TCPConn{a, b} {
		c.SetDeadline(time.Now().Add(4 * time.Second))
	}
	return a, b
}
func TestBufferedHalfClose(t *testing.T) {
	for _, mode := range []string{"active", "abandoned"} {
		t.Run(mode, func(t *testing.T) {
			browser, client := pair(t)
			server, app := pair(t)
			browser.Write([]byte("buffered"))
			browser.CloseWrite()
			first := bufio.NewReader(client)
			if _, e := first.Peek(8); e != nil {
				t.Fatal(e)
			}
			done := make(chan struct{})
			go func() { relay(client, first, server, 250*time.Millisecond); close(done) }()
			if data, e := io.ReadAll(app); e != nil || string(data) != "buffered" {
				t.Fatal("request lost")
			}
			if mode == "active" {
				for i := 0; i < 8; i++ {
					if _, e := app.Write([]byte("x")); e != nil {
						t.Fatal(e)
					}
					time.Sleep(60 * time.Millisecond)
				}
				app.CloseWrite()
				if data, e := io.ReadAll(browser); e != nil || string(data) != "xxxxxxxx" {
					t.Fatal("reply truncated")
				}
			}
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatal("bridge still occupied")
			}
		})
	}
}
