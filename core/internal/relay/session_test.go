package relay

import (
	"context"
	"encoding/pem"
	"github.com/gorilla/websocket"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSessionReconnectAndRevoke(t *testing.T) {
	connected := make(chan *websocket.Conn, 4)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, e := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if e == nil {
			connected <- c
		}
	}))
	defer server.Close()
	cert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	req, cancel := context.WithCancel(context.Background())
	s, e := Start(req, "wss"+strings.TrimPrefix(server.URL, "https"), strings.Repeat("X", 40), string(cert), 21023)
	cancel()
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	(<-connected).Close()
	select {
	case c := <-connected:
		defer c.Close()
	case <-time.After(time.Second * 5):
		t.Fatal("did not reconnect")
	}
	s.Close()
	if s.Active() {
		t.Fatal("did not revoke")
	}
}
