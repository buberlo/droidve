package controller

import (
	"context"
	"net/http/httptest"
	"os"
	"testing"
)

func TestWindowsBoardKVMReplies(t *testing.T) {
	for _, tc := range []struct {
		reply string
		ok    bool
	}{
		{`{"QMP":{}} {"return":{}} {"event":"RESUME"} {"id":"check","return":{"enabled":true,"present":true}}`, true},
		{`{"id":"check","return":{"enabled":false,"present":true}}`, false},
		{`{"id":"check","return":{"enabled":true}}`, false},
		{`{"id":"other","return":{"enabled":true,"present":true}}`, false},
		{`{"id":"check","error":{"class":"CommandNotFound"}}`, false},
		{`{"id":"check","return":`, false},
	} {
		if (confirmKVM([]byte(tc.reply)) == nil) != tc.ok {
			t.Errorf("unexpected result for %q", tc.reply)
		}
	}
}

func TestWindowsBoardCleanupAndExclusion(t *testing.T) {
	h := &vmHost{root: t.TempDir()}
	if h.windowsBoard(context.Background()) == nil {
		t.Fatal("missing firmware accepted")
	}
	if files, err := os.ReadDir(h.root); err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
	h.boardMu.Lock()
	defer h.boardMu.Unlock()
	rec := httptest.NewRecorder()
	h.checkWindowsBoard(rec, httptest.NewRequest("POST", "/api/v1/vms/check/windows11", nil))
	if rec.Code != 409 {
		t.Fatal(rec.Code)
	}
}
