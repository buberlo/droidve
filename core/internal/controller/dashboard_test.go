package controller

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDashboardSync(t *testing.T) {
	s := Server{cfg: Config{DataDir: t.TempDir()}}
	call := func(method, body string, status int) dashboardLayout {
		t.Helper()
		w := httptest.NewRecorder()
		s.dashboard(w, httptest.NewRequest(method, "/", strings.NewReader(body)))
		if w.Code != status {
			t.Fatalf("%d: %s", w.Code, w.Body.String())
		}
		var d dashboardLayout
		if status == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &d); err != nil {
				t.Fatal(err)
			}
		}
		return d
	}
	if len(call("GET", "", 200).Widgets) == 0 {
		t.Fatal("empty default")
	}
	body := `{"revision":0,"widgets":[{"id":"tasks","wide":true}],"favorites":["test"]}`
	call("PUT", body, 200)
	call("PUT", body, 409)
	call("PUT", `{"widgets":[{"id":"bogus"}]}`, 400)
	call("PUT", `{"widgets":[{"id":"tasks"},{"id":"tasks"}]}`, 400)
	d := call("GET", "", 200)
	if d.Revision != 1 || len(d.Widgets) != 1 || !d.Widgets[0].Wide || d.Favorites[0] != "test" {
		t.Fatal(d)
	}
	d = call("PUT", `{"revision":1,"widgets":[]}`, 200)
	if len(d.Favorites) != 1 || d.Favorites[0] != "test" {
		t.Fatal("omitted favorites cleared pins")
	}
	d = call("PUT", `{"revision":2,"widgets":[],"favorites":[]}`, 200)
	if d.Favorites == nil || len(d.Favorites) != 0 {
		t.Fatal("explicit empty favorites ignored")
	}
}
