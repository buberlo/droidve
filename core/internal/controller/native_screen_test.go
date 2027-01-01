package controller

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSharedFilesBoundToConsole(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "files")
	t.Setenv("DROIDVE_MODULES", dir)
	if e := os.MkdirAll(filepath.Join(dir, "windows/rootfs/Users/user/Downloads"), 0700); e != nil {
		t.Fatal(e)
	}
	h := &vmHost{console: map[string]consoleLease{}, sharedFiles: map[string]bool{}}
	request := func(session, op string) *http.Request {
		req := httptest.NewRequest("POST", "https://controller/api/v1/vms/native/windows/files/"+op+"/demo.bin", strings.NewReader("data"))
		req.SetPathValue("id", "windows")
		req.SetPathValue("op", op)
		req.SetPathValue("name", "demo.bin")
		req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: session})
		return req
	}
	check := func(session, op string, want int) {
		w := httptest.NewRecorder()
		h.nativeFiles(w, request(session, op))
		if w.Code != want {
			t.Fatalf("%s %s got %d want %d", session, op, w.Code, want)
		}
		if want == 200 && op == "get" && w.Body.String() != "data" {
			t.Fatal("wrong content")
		}
	}
	check("one", "put", 403)
	h.console["windows"] = consoleLease{consoleOwner(request("one", "put")), make(chan struct{})}
	check("one", "put", 403)
	h.sharedFiles["windows"] = true
	check("two", "put", 403)
	check("one", "put", 200)
	check("one", "put", 409)
	check("one", "get", 200)
	check("two", "get", 403)
	delete(h.console, "windows")
	check("one", "get", 403)
}

func TestSharedFilesReconnectDuringUpload(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "files")
	t.Setenv("DROIDVE_MODULES", dir)
	home := filepath.Join(dir, "windows/rootfs/Users/user/Downloads")
	if err := os.MkdirAll(home, 0700); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", "https://controller/", strings.NewReader("data"))
	r.SetPathValue("id", "windows")
	r.SetPathValue("op", "put")
	r.SetPathValue("name", "upload.bin")
	r.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "same-browser"})
	grant := consoleLease{consoleOwner(r), make(chan struct{})}
	h := &vmHost{console: map[string]consoleLease{"windows": grant}, sharedFiles: map[string]bool{"windows": true}}
	// Disconnect after the first two bytes and reauthorize the same browser.
	pr, pw := io.Pipe()
	defer pr.Close()
	defer pw.Close()
	r.Body = pr
	w := httptest.NewRecorder()
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		h.nativeFiles(w, r)
	}()
	if _, err := io.WriteString(pw, "da"); err != nil {
		t.Fatal(err)
	}
	h.Lock()
	close(grant.done)
	h.console["windows"] = consoleLease{grant.owner, make(chan struct{})}
	h.Unlock()
	if _, err := io.WriteString(pw, "ta"); err != nil {
		t.Fatal(err)
	}
	pw.Close()
	<-finished
	if w.Code != http.StatusForbidden {
		t.Fatal(w.Code)
	}
	if _, err := os.Stat(filepath.Join(home, "DroidVE/upload.bin")); !os.IsNotExist(err) {
		t.Fatalf("unexpected file after disconnect: %v", err)
	}
}
