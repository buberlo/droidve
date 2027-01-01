// Package vault streams encrypted snapshots using age. The password unlocks
// a fresh identity for this archive. A separate Recovery Kit identity is a
// second recipient, so its secret is never needed during export.
package vault

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"

	"filippo.io/age"
)

const Magic = "DVE2"
const MaxOverhead = 4 << 20

var ErrUnlock = errors.New("cannot unlock backup with these credentials")

// Bound memory used by concurrent password operations on a tablet.
var kdf = make(chan struct{}, 1)

func Kit() (public, secret string, err error) {
	id, err := age.GenerateX25519Identity()
	if err != nil {
		return "", "", err
	}
	return id.Recipient().String(), id.String(), nil
}

func Encrypt(dst io.Writer, password, public string) (io.WriteCloser, error) {
	if len(password) < 16 || len(password) > 512 {
		return nil, errors.New("use a 16–512 byte password")
	}
	recovery, err := age.ParseX25519Recipient(public)
	if err != nil {
		return nil, errors.New("invalid Recovery Kit public key")
	}
	id, err := age.GenerateX25519Identity()
	if err != nil {
		return nil, err
	}
	pass, err := age.NewScryptRecipient(password)
	if err != nil {
		return nil, err
	}
	var box bytes.Buffer
	kdf <- struct{}{}
	env, err := age.Encrypt(&box, pass)
	<-kdf
	if err != nil {
		return nil, err
	}
	if _, err = io.WriteString(env, id.String()); err != nil {
		return nil, err
	}
	if err = env.Close(); err != nil {
		return nil, err
	}
	if _, err = io.WriteString(dst, Magic); err != nil {
		return nil, err
	}
	if err = binary.Write(dst, binary.BigEndian, uint32(box.Len())); err != nil {
		return nil, err
	}
	if _, err = box.WriteTo(dst); err != nil {
		return nil, err
	}
	return age.Encrypt(dst, id.Recipient(), recovery)
}

// Decrypt consumes an archive including the magic prefix. The caller must
// read through authenticated EOF before committing any restored instance.
func Decrypt(src io.Reader, credential string, useKit bool) (io.Reader, error) {
	var header [8]byte
	if _, err := io.ReadFull(src, header[:]); err != nil || string(header[:4]) != Magic {
		return nil, ErrUnlock
	}
	size := binary.BigEndian.Uint32(header[4:])
	if size == 0 || size > 4096 || len(credential) > 512 {
		return nil, ErrUnlock
	}
	box := make([]byte, size)
	if _, err := io.ReadFull(src, box); err != nil {
		return nil, ErrUnlock
	}
	secret := credential
	if !useKit {
		pass, err := age.NewScryptIdentity(credential)
		if err != nil {
			return nil, ErrUnlock
		}
		pass.SetMaxWorkFactor(18)
		kdf <- struct{}{}
		r, err := age.Decrypt(bytes.NewReader(box), pass)
		<-kdf
		if err != nil {
			return nil, ErrUnlock
		}
		data, err := io.ReadAll(io.LimitReader(r, 256))
		if err != nil || len(data) >= 256 {
			return nil, ErrUnlock
		}
		secret = string(data)
	}
	id, err := age.ParseX25519Identity(strings.TrimSpace(secret))
	if err != nil {
		return nil, ErrUnlock
	}
	r, err := age.Decrypt(src, id)
	if err != nil {
		return nil, ErrUnlock
	}
	return checkedReader{r}, nil
}

type checkedReader struct{ io.Reader }

func (r checkedReader) Read(b []byte) (int, error) {
	n, err := r.Reader.Read(b)
	if err != nil && err != io.EOF {
		return n, fmt.Errorf("damaged encrypted backup: %w", err)
	}
	return n, err
}
