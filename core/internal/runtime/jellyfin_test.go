package runtime

import (
	"os"
	"strings"
	"testing"
)

func TestJellyfinNetworkRestore(t *testing.T) {
	r, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	const dir = "rootfs/var/lib/jellyfin/config"
	const file = dir + "/network.xml"
	if err = r.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err = remapJellyfin(r, 13000, 14000); err != nil {
		t.Fatal(err)
	}
	const port = "<InternalHttpPort>13000</InternalHttpPort>"
	const bind = "<LocalNetworkAddresses><string>127.0.0.1</string></LocalNetworkAddresses>"
	for name, body := range map[string]string{
		"duplicate port":     port + bind + port,
		"duplicate address":  port + bind + bind,
		"unrestricted":       port,
		"stale port":         strings.Replace(port, "13000", "13001", 1) + bind,
		"invalid XML":        port + bind + "<broken>",
		"oversized":          port + bind + strings.Repeat(" ", 1<<20),
		"multiple addresses": port + strings.Replace(bind, "</string>", "</string><string>0.0.0.0</string>", 1),
	} {
		t.Run(name, func(t *testing.T) {
			xml := "<NetworkConfiguration>" + body + "</NetworkConfiguration>"
			if err := r.WriteFile(file, []byte(xml), 0600); err != nil {
				t.Fatal(err)
			}
			if remapJellyfin(r, 13000, 14000) == nil {
				t.Fatal("unexpected success")
			}
			got, err := r.ReadFile(file)
			if err != nil || string(got) != xml {
				t.Fatal("modified rejected configuration")
			}
		})
	}
	valid := "<NetworkConfiguration>" + port + bind + "</NetworkConfiguration>"
	if err = r.WriteFile(file, []byte(valid), 0600); err != nil {
		t.Fatal(err)
	}
	if err = r.Rename(file, dir+"/other"); err != nil {
		t.Fatal(err)
	}
	if err = r.Symlink("other", file); err != nil {
		t.Fatal(err)
	}
	if remapJellyfin(r, 13000, 14000) == nil {
		t.Fatal("followed symlink")
	}
	if data, e := r.ReadFile(dir + "/other"); e != nil || string(data) != valid {
		t.Fatal("modified link target")
	}
}
