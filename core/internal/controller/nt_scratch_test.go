package controller

import (
	"bytes"
	"encoding/binary"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNtScratchFraming(t *testing.T) {
	for _, txt := range []string{"", "Astra\n東京 📝", strings.Repeat("x", ntLimit)} {
		var input, reply bytes.Buffer
		binary.Write(&reply, binary.LittleEndian, uint32(len(txt)))
		if _, n, e := ntTransfer(&input, &reply, "save", txt); e != nil || n != len(txt) || input.Len() != 5+n || input.Bytes()[0] != 'W' || input.String()[5:] != txt {
			t.Fatal(n, e)
		}
		input.Reset()
		binary.Write(&reply, binary.LittleEndian, uint32(len(txt)))
		reply.WriteString(txt)
		if got, _, err := ntTransfer(&input, &reply, "restore", ""); err != nil || got != txt || input.String() != "R" {
			t.Fatal(err)
		}
	}
	for _, op := range []string{"save", "run", "Q", "restore"} {
		var in bytes.Buffer
		if _, _, err := ntTransfer(&in, bytes.NewReader([]byte{255, 255, 255, 255}), op, strings.Repeat("a", ntLimit+1)); err == nil {
			t.Fatal(op)
		}
	}
}
func TestNtScratchOrigin(t *testing.T) {
	h := &vmHost{bin: t.TempDir()}
	for _, origin := range []string{"", "https://elsewhere.test"} {
		req := httptest.NewRequest("GET", "https://local.test/api/v1/vms/nt/scratch", nil)
		req.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		h.ntScratch(w, req)
		if w.Code != 403 {
			t.Fatalf("origin %q: %d", origin, w.Code)
		}
	}
}
