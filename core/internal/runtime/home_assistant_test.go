package runtime

import (
	"bytes"
	"os"
	"testing"
)

func TestHomePython(t *testing.T) {
	r, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err = r.Mkdir("opt", 0700); err != nil {
		t.Fatal(err)
	}
	if err = installHomePython(r); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"cryptography/hazmat/bindings/_rust.abi3.so", "cryptography-50.0.2.dist-info/licenses/LICENSE.BSD", "dependency-licenses.zip"} {
		b, e := r.ReadFile("opt/ha-python/" + file)
		if e != nil || len(b) == 0 {
			t.Fatal(file, e)
		}
		if file == "cryptography/hazmat/bindings/_rust.abi3.so" && (!bytes.HasPrefix(b, []byte("\x7fELF")) || b[18] != 183 || !bytes.Contains(b, []byte("libcrypto.so.3"))) {
			t.Fatal("expected ARM64 extension using guest OpenSSL")
		}
	}
	if installHomePython(r) == nil {
		t.Fatal("overwriting existing Python tree")
	}
}

func TestHomeHTTPStorage(t *testing.T) {
	r, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err = r.Mkdir("rootfs", 0700); err != nil {
		t.Fatal(err)
	}
	root, err := r.OpenRoot("rootfs")
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err = installHomeHTTP(root, 13453); err != nil {
		t.Fatal(err)
	}
	if err = installHomeHTTP(root, 13459); err == nil {
		t.Fatal("overwriting existing config")
	}
	if err = root.WriteFile("var/lib/home-assistant/configuration.yaml", []byte("frontend:\napi:\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = remapHomeAssistant(r, 13453, 14453); err != nil {
		t.Fatal(err)
	}
	b, err := root.ReadFile(homeHTTP)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{`"server_host":["127.0.0.1"]`, `"server_port":14453`, `"pending":null`, `"ip_ban_enabled":true`} {
		if !bytes.Contains(b, []byte(part)) {
			t.Fatal(part)
		}
	}
	for _, pair := range [][2]string{{"127.0.0.1", "0.0.0.0"}, {`"pending":null`, `"pending":{}`}, {`"minor_version":2`, `"minor_version":3`}} {
		changed := bytes.Replace(b, []byte(pair[0]), []byte(pair[1]), 1)
		if err = root.WriteFile(homeHTTP, changed, 0600); err != nil {
			t.Fatal(err)
		}
		if err = remapHomeAssistant(r, 14453, 15453); err == nil {
			t.Fatal("unsafe config accepted")
		}
	}
}

func TestHomeBlueprints(t *testing.T) {
	r, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for _, kind := range []string{"script", "automation"} {
		dir := "usr/src/homeassistant/homeassistant/components/" + kind + "/blueprints"
		if err = r.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err = r.WriteFile(dir+"/sample.yaml", []byte(kind), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err = installHomeBlueprints(r); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"script", "automation"} {
		file := "var/lib/home-assistant/blueprints/" + kind + "/homeassistant/sample.yaml"
		if b, e := r.ReadFile(file); e != nil || string(b) != kind {
			t.Fatalf("%v %q", e, b)
		}
	}
	if installHomeBlueprints(r) == nil {
		t.Fatal("overwriting installed examples")
	}
}
