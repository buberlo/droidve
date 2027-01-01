package controller

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVMHost(t *testing.T) {
	dir := t.TempDir()
	h := newVMHost(dir)
	call := func(method, path string, data []byte, code int) string {
		t.Helper()
		r := httptest.NewRequest(method, "https://localhost/api/v1/vms/"+path, bytes.NewReader(data))
		r.Header.Set("X-DroidVE", "1")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	for _, origin := range []string{"", "https://bad.example"} {
		r := httptest.NewRequest("POST", "https://localhost/api/v1/vms/create", nil)
		if origin != "" {
			r.Header.Set("Origin", origin)
			r.Header.Set("X-DroidVE", "1")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 403 {
			t.Fatalf("unsafe request accepted: %s", origin)
		}
	}
	image := make([]byte, 65536)
	call("PUT", "media/bad.iso", image, 400)
	copy(image[32769:], "CD001")
	call("PUT", "media/test.iso", image, 201)
	call("PUT", "media/test.iso", image, 409)
	call("PUT", "media/test,options.iso", image, 400)
	for _, tc := range []struct {
		name   string
		status int
	}{{"../test.iso", 400}, {"missing.iso", 404}, {"test.iso", 400}} {
		body, _ := json.Marshal(map[string]string{"ISO": tc.name})
		call("POST", "media/check-debian", body, tc.status)
	}
	config := map[string]any{"Arch": "aarch64", "Name": "test", "RAM": 1024, "Disk": 16, "ISO": "test.iso", "Auto": true, "Password": "temporarySecret"}
	create := func(status int) string {
		b, _ := json.Marshal(config)
		return strings.TrimSpace(call("POST", "create", b, status))
	}
	create(500)
	config["Auto"] = false
	config["Arch"] = "../aarch64"
	create(400)
	config["Arch"] = "aarch64"
	id := strings.Trim(create(201), "\"")
	if !vmName.MatchString(id) {
		t.Fatal(id)
	}
	call("DELETE", "media/test.iso", nil, 409)
	listing := call("GET", "", nil, 200)
	if !strings.Contains(listing, id) || strings.Contains(listing, "temporarySecret") {
		t.Fatal(listing)
	}
	b, err := os.ReadFile(filepath.Join(dir, "vms", id, "vm.json"))
	if err != nil || bytes.Contains(b, []byte("temporarySecret")) {
		t.Fatal("unexpected saved VM state")
	}
	call("POST", id+"/insert", []byte(`{"ISO":"test.iso"}`), 409)
	call("POST", id+"/eject", nil, 200)
	call("POST", id+"/insert", []byte(`{"ISO":"../test.iso"}`), 409)
	call("POST", id+"/insert", []byte(`{"ISO":"absent.iso"}`), 409)
	call("POST", id+"/insert", []byte(`{"ISO":"test.iso"}`), 200)
	call("POST", id+"/eject", nil, 200)
	call("POST", id+"/delete", nil, 200)
	call("POST", id+"/delete", nil, 404)
	if _, err := os.Stat(filepath.Join(dir, "vms", "media", "test.iso")); err != nil {
		t.Fatal(err)
	}
	call("DELETE", "media/test.iso", nil, 200)
	call("DELETE", "media/test.iso", nil, 404)
}

func TestSwappedStorage(t *testing.T) {
	dir := t.TempDir()
	h := vmHost{root: t.TempDir()}
	m := machine{Storage: "USB-1", Disk: 1}
	t.Setenv("DROIDVE_STORAGE", `{"USB-1":"`+dir+`"}`)
	path, err := h.diskPath("1234567890abcdef", &m, true)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = f.Truncate(1 << 30); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if _, err = h.diskPath("1234567890abcdef", &m, false); err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(filepath.Join(dir, ".droidve-volume")); err != nil {
		t.Fatal(err)
	}
	if _, err = h.diskPath("1234567890abcdef", &m, false); err == nil {
		t.Fatal("different volume accepted")
	}
	t.Setenv("DROIDVE_STORAGE", "{}")
	if _, err = h.diskPath("1234567890abcdef", &m, false); err == nil {
		t.Fatal("missing volume accepted")
	}
}

func TestSetupMedia(t *testing.T) {
	dir := t.TempDir()
	m := machine{Windows: "11", Arch: "aarch64", UEFI: true, Auto: true, Disk: 64, RAM: 4096}
	if err := windowsProfile(&m); err != nil {
		t.Fatal(err)
	}
	if err := prepareWindows(dir, m); err != nil {
		t.Fatal(err)
	}
	xmlData, err := os.ReadFile(filepath.Join(dir, "answers", "Autounattend.xml"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct{ XMLName xml.Name }
	if err = xml.Unmarshal(xmlData, &doc); err != nil || doc.XMLName.Local != "unattend" || !bytes.Contains(xmlData, []byte(`processorArchitecture="arm64"`)) {
		t.Fatal("answer file", err)
	}
	for _, key := range []string{"Password", "ProductKey", "AcceptEula", "<WillWipeDisk>true"} {
		if bytes.Contains(xmlData, []byte(key)) {
			t.Fatal(key)
		}
	}
	f, err := os.Create(filepath.Join(dir, "disk.raw"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = f.Truncate(int64(m.Disk) << 30); err != nil {
		t.Fatal(err)
	}
	if err = checkBlank(dir, m); err != nil {
		t.Fatal(err)
	}
	m.Storage = "USB-1"
	if checkBlank(dir, m) == nil {
		t.Fatal("external disk accepted")
	}
	m.Storage = ""
	if _, err = f.Write([]byte("existing")); err != nil {
		t.Fatal(err)
	}
	if err = f.Sync(); err != nil {
		t.Fatal(err)
	}
	if checkBlank(dir, m) == nil {
		t.Fatal("used disk accepted")
	}
}

func TestConsoleBinding(t *testing.T) {
	r := httptest.NewRequest("GET", "https://localhost/", nil)
	r.Header.Set("Cookie", sessionCookieName+"=desktop")
	a := consoleOwner(r)
	r.Header.Set("Cookie", sessionCookieName+"=tablet")
	if consoleOwner(r) == a {
		t.Fatal("shared console session")
	}
}

func TestOpticalLabel(t *testing.T) {
	host := vmHost{root: t.TempDir()}
	media := filepath.Join(host.root, "media")
	if err := os.Mkdir(media, 0700); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 65536)
	copy(b[32768:], "\x01CD001")
	copy(b[32768+40:], "Debian 13.8.0 arm64 n           ")
	if err := os.WriteFile(filepath.Join(media, "renamed.iso"), b, 0600); err != nil {
		t.Fatal(err)
	}
	m := machine{ISO: "renamed.iso", Arch: "x86_64"}
	if host.compatibleISO(m) {
		t.Fatal("mismatched architecture accepted")
	}
	m.Arch = "aarch64"
	if !host.compatibleISO(m) {
		t.Fatal("correct architecture rejected")
	}
	m.Windows = "11"
	if host.compatibleISO(m) {
		t.Fatal("Linux image accepted as Windows")
	}
}

func TestWindowsVolumeLabel(t *testing.T) {
	host := vmHost{root: t.TempDir()}
	media := filepath.Join(host.root, "media")
	if err := os.Mkdir(media, 0700); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 65536)
	copy(b[32768:], "\x01CD001")
	copy(b[32768+40:], "CCCOMA_A64FRE_DE-DE_DV9         ")
	if err := os.WriteFile(filepath.Join(media, "installer.iso"), b, 0600); err != nil {
		t.Fatal(err)
	}
	m := machine{ISO: "installer.iso", Arch: "aarch64", Windows: "11"}
	if !host.compatibleISO(m) {
		t.Fatal("Windows ARM64 rejected")
	}
	m.Arch = "x86_64"
	if host.compatibleISO(m) {
		t.Fatal("ARM64 accepted for x64 Windows")
	}
	m.Arch = "aarch64"
	m.Windows = ""
	if host.compatibleISO(m) {
		t.Fatal("Windows accepted for Linux")
	}
}

func TestARMWindowsFirmware(t *testing.T) {
	h := &vmHost{fw: t.TempDir()}
	dir := t.TempDir()
	m := machine{Arch: "aarch64", Windows: "11", UEFI: true}
	template := filepath.Join(h.fw, "AAVMF_VARS.ms.fd")
	if err := os.WriteFile(template, []byte("enrolled"), 0600); err != nil {
		t.Fatal(err)
	}
	args, err := h.windowsFirmware(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(args, " "), "readonly=on,file="+filepath.Join(h.fw, "AAVMF_CODE.secboot.fd")) {
		t.Fatal(args)
	}
	dst := filepath.Join(dir, "nvram.fd")
	check := func(path, want string) {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil || string(data) != want {
			t.Fatalf("%s got %q, %v", path, data, err)
		}
	}
	check(dst, "enrolled")
	if err := os.WriteFile(dst, []byte("boot order"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := h.windowsFirmware(dir, m); err != nil {
		t.Fatal(err)
	}
	check(dst, "boot order")
	check(template, "enrolled")
}

func TestX64WindowsFirmware(t *testing.T) {
	h := &vmHost{fw: t.TempDir()}
	for version, template := range map[string]string{"10": "edk2-i386-vars.fd", "11": "OVMF_VARS_4M.ms.fd"} {
		if err := os.WriteFile(filepath.Join(h.fw, template), []byte(version), 0600); err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		args, err := h.windowsFirmware(dir, machine{Arch: "x86_64", Windows: version, UEFI: true})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(strings.Join(args, " "), "-secure-code.fd") != (version == "11") {
			t.Fatal(args)
		}
		if data, err := os.ReadFile(filepath.Join(dir, "nvram.fd")); err != nil || string(data) != version {
			t.Fatalf("Windows %s got %q: %v", version, data, err)
		}
	}
}

func TestControllerRestartWithGuest(t *testing.T) {
	root := t.TempDir()
	id := "0123456789abcdef"
	h := newVMHost(root)
	dir := filepath.Join(root, "vms", id)
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := saveVM(dir, machine{Name: "guest"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "running"), []byte("setup.iso"), 0600); err != nil {
		t.Fatal(err)
	}
	lock, err := lockMachine(dir)
	if err != nil {
		t.Fatal(err)
	}
	call := func(method, path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "https://localhost/api/v1/vms/"+path, nil)
		r.Header.Set("X-DroidVE", "1")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if !strings.Contains(call("GET", "").Body.String(), "lost this VM") {
		t.Fatal("missing shutdown warning")
	}
	if call("DELETE", "media/setup.iso").Code != 409 {
		t.Fatal("unprotected active ISO")
	}
	for _, action := range []string{"start", "delete", "eject", "insert"} {
		w := call("POST", id+"/"+action)
		if w.Code != 409 || !strings.Contains(w.Body.String(), "owned") {
			t.Fatal(action, w.Body.String())
		}
	}
	lock.Close()
	if w := call("POST", id+"/delete"); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
}

func TestKVMPolicy(t *testing.T) {
	ok := func() error { return nil }
	absent := func() error { return os.ErrNotExist }
	for _, tc := range []struct {
		host, guest string
		probe       func() error
		allowed     bool
	}{
		{"arm64", "aarch64", ok, true},
		{"arm64", "x86_64", ok, false},
		{"arm64", "i386", ok, false},
		{"arm64", "aarch64", absent, false},
		{"amd64", "aarch64", ok, false},
		{"amd64", "x86_64", ok, true},
		{"arm64", "", ok, false},
	} {
		if (kvmBlock(tc.host, tc.guest, tc.probe) == "") != tc.allowed {
			t.Fatal(tc.host, tc.guest)
		}
	}
	// Direct starts must fail before touching installer data or spawning QEMU.
	h := vmHost{root: t.TempDir()}
	if err := h.start("0000000000000000", machine{Arch: "unsupported", Auto: true}, nil); err == nil || !strings.Contains(err.Error(), "Software emulation is disabled") {
		t.Fatal(err)
	}
}
