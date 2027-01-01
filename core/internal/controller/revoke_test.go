package controller

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/buberlo/droidve/internal/store"
	"github.com/gorilla/websocket"
)

func TestConsoleTokenRevocation(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{store: st}
	s.cfg.DataDir = dir
	first, raw, err := st.CreateAPIToken("automation")
	if err != nil {
		t.Fatal(err)
	}
	_, other, err := st.CreateAPIToken("automation")
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/", s.buildRouter())
	mux.Handle("/socket", s.requireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		up := websocket.Upgrader{}
		ws, e := up.Upgrade(w, r, nil)
		if e != nil {
			return
		}
		defer ws.Close()
		defer watchConsole(r, ws)()
		for {
			typ, msg, e := ws.ReadMessage()
			if e != nil || ws.WriteMessage(typ, msg) != nil {
				return
			}
		}
	})))
	server := httptest.NewTLSServer(mux)
	defer server.Close()
	client := server.Client()
	call := func(method, path, key string, status int) {
		t.Helper()
		req, _ := http.NewRequest(method, server.URL+"/api/v1/auth/tokens"+path, nil)
		if key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		res, e := client.Do(req)
		if e != nil {
			t.Fatal("request failed")
		}
		defer res.Body.Close()
		data, e := io.ReadAll(res.Body)
		if e != nil || res.StatusCode != status {
			t.Fatalf("%s expected %d got %d", method, status, res.StatusCode)
		}
		if strings.Contains(string(data), raw) || strings.Contains(string(data), other) || strings.Contains(string(data), "token_hash") {
			t.Fatal("credential data in response")
		}
		if status == 200 && !strings.Contains(string(data), first.ID) {
			t.Fatal("missing token ID")
		}
	}
	call("GET", "", "", 401)
	call("GET", "", other, 200)
	dial := websocket.Dialer{TLSClientConfig: client.Transport.(*http.Transport).TLSClientConfig.Clone(), HandshakeTimeout: 3 * time.Second}
	connect := func(key string) *websocket.Conn {
		t.Helper()
		// The secondary credential has the same display name. It must not
		// silently take over the socket when the primary token is revoked.
		ws, _, e := dial.Dial("wss"+strings.TrimPrefix(server.URL, "https")+"/socket?token="+other, http.Header{"Authorization": {"Bearer " + key}})
		if e != nil {
			t.Fatal("upgrade failed")
		}
		t.Cleanup(func() { ws.Close() })
		return ws
	}
	echo := func(ws *websocket.Conn) {
		ws.SetReadDeadline(time.Now().Add(time.Second))
		if ws.WriteMessage(1, []byte("alive")) != nil {
			t.Fatal("write failed")
		}
		if _, msg, e := ws.ReadMessage(); e != nil || string(msg) != "alive" {
			t.Fatal("echo failed")
		}
	}
	a, b := connect(raw), connect(other)
	echo(a)
	echo(b)
	call("DELETE", "/"+first.ID, "", 401)
	call("DELETE", "/"+first.ID, other, 204)
	expectConsoleClose(t, a)
	echo(b)
	call("GET", "", raw, 401)
	call("DELETE", "/"+first.ID, other, 404)
	reopened, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := reopened.ValidateAPIToken(raw); ok {
		t.Fatal("revocation not persisted")
	}
	if _, ok := reopened.ValidateAPIToken(other); !ok {
		t.Fatal("independent token lost")
	}
	t.Log("Independent console and persisted revocation verified")
}
