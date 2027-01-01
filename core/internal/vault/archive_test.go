package vault

import (
	"bytes"
	"io"
	"testing"
)

func TestIndependentRestore(t *testing.T) {
	pub, key, err := Kit()
	if err != nil {
		t.Fatal(err)
	}
	pw := "a synthetic test passphrase"
	data := bytes.Repeat([]byte("test archive"), 25000)
	var archive bytes.Buffer
	w, err := Encrypt(&archive, pw, pub)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	b := archive.Bytes()
	if bytes.Contains(b, data[:40]) || bytes.Contains(b, []byte(key)) {
		t.Fatal("plaintext")
	}
	read := func(in []byte, credential string, kit bool) bool {
		r, err := Decrypt(bytes.NewReader(in), credential, kit)
		if err != nil {
			return false
		}
		got, err := io.ReadAll(r)
		return err == nil && bytes.Equal(got, data)
	}
	if !read(b, pw, false) || !read(b, key, true) {
		t.Fatal("independent access failed")
	}
	_, other, _ := Kit()
	if read(b, other, true) || read(b, "wrong", false) || read(b[:len(b)-7], key, true) {
		t.Fatal("invalid input accepted")
	}
	b[len(b)-1] ^= 1
	if read(b, key, true) {
		t.Fatal("tampering accepted")
	}
}
