package guestfiles

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"
)

func TestUSBModules(t *testing.T) {
	for platform, dir := range map[string]string{
		"windows": "files/windows/rootfs/Users/user/Downloads",
		"macos":   "files/apple/mac/root/Users/darwin/Downloads",
		"ios":     "files/apple/root/private/var/mobile/Containers/Shared/AppGroup/test/File Provider Storage",
		"ipados":  "files/apple/pad/root/private/var/mobile/Containers/Shared/AppGroup/test/File Provider Storage",
	} {
		t.Run(platform, func(t *testing.T) {
			t.Chdir(t.TempDir())
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			if strings.HasPrefix(platform, "i") {
				if err := os.WriteFile(dir+"/../.com.apple.mobile_container_manager.metadata.plist", []byte("group.com.apple.FileProvider.LocalStorage"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			data := []byte("USB\n\x00\xff")
			call := func(op, name string, out io.Writer) error {
				return Exchange(".", []string{platform, op, name}, bytes.NewReader(data), out)
			}
			if err := call("put", "sample.bin", io.Discard); err != nil {
				t.Fatal(err)
			}
			var result bytes.Buffer
			if err := call("get", "sample.bin", &result); err != nil || !bytes.Equal(result.Bytes(), data) {
				t.Fatal(err, result.Bytes())
			}
			if err := os.Symlink("../other", dir+"/DroidVE/link"); err != nil {
				t.Fatal(err)
			}
			for _, args := range [][2]string{{"put", "sample.bin"}, {"put", "../bad"}, {"get", "link"}, {"get", "/etc/passwd"}} {
				if call(args[0], args[1], io.Discard) == nil {
					t.Fatal(args)
				}
			}
		})
	}
}

func TestPublishUpload(t *testing.T) {
	for _, mode := range []string{"failure", "revoked", "conflict", "success"} {
		t.Run(mode, func(t *testing.T) {
			dir, err := os.OpenRoot(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer dir.Close()
			reader, writer := io.Pipe()
			defer reader.Close()
			defer writer.Close()
			done := make(chan struct{})
			result := make(chan error, 1)
			var receipt bytes.Buffer
			go func() { result <- publishUpload(dir, "demo", reader, &receipt, done) }()
			if _, err := io.WriteString(writer, "part"); err != nil {
				t.Fatal(err)
			}
			if _, err := dir.Lstat("demo"); !os.IsNotExist(err) {
				t.Fatal("published incomplete file")
			}
			switch mode {
			case "failure":
				writer.CloseWithError(io.ErrUnexpectedEOF)
			case "revoked":
				close(done)
			case "conflict":
				if err := dir.WriteFile("demo", []byte("existing"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			writer.Close()
			err = <-result
			if (err == nil) != (mode == "success") || (receipt.Len() == 64) != (mode == "success") {
				t.Fatal("incorrect result", err)
			}
			actual, err := dir.ReadFile("demo")
			switch mode {
			case "conflict":
				if string(actual) != "existing" {
					t.Fatal("replaced existing data")
				}
			case "success":
				if string(actual) != "part" {
					t.Fatal("wrong content")
				}
			default:
				if !os.IsNotExist(err) {
					t.Fatal("left partial file")
				}
			}
			entries, err := os.ReadDir(dir.Name())
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range entries {
				if entry.Name() != "demo" {
					t.Fatal("stage leaked")
				}
			}
		})
	}
}
