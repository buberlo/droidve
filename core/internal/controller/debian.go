package controller

import (
	"crypto/sha256"
	"fmt"
	"github.com/GehirnInc/crypt/sha512_crypt"
	"io"
	"net/http"
	"os"
	"path/filepath"
)

// The two extents below belong exclusively to this exact verified netinst.
// Never inject an automatic partition recipe into unidentified media.
const debianARM = "f4e05f67b5c74e3ff7b24c2a8f889960f9eb31fe0c1ac8513d27d5656958b6b3"

// This read-only preflight never receives a password or allocates a disk.
// Creation repeats the check on the descriptor used for extraction.
func (h *vmHost) checkDebian(w http.ResponseWriter, r *http.Request) {
	var q struct{ ISO string }
	if decodeJSON(r, &q) != nil || !isoName.MatchString(q.ISO) {
		writeError(w, 400, "Choose a valid ISO")
		return
	}
	h.mediaMu.RLock()
	defer h.mediaMu.RUnlock()
	path := filepath.Join(h.root, "media", q.ISO)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		writeError(w, 404, "ISO no longer available")
		return
	}
	f, err := os.Open(path)
	if err != nil {
		writeError(w, 500, "Could not open ISO")
		return
	}
	defer f.Close()
	if err = verifyDebian(f); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, debianARM)
}

func verifyDebian(media *os.File) error {
	const message = "Automatic setup requires the verified Debian 13.8.0 ARM64 netinst ISO"
	info, err := media.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != 737456128 {
		return fmt.Errorf(message)
	}
	hash := sha256.New()
	if _, err = io.Copy(hash, media); err != nil {
		return fmt.Errorf("Could not read the entire ISO")
	}
	if fmt.Sprintf("%x", hash.Sum(nil)) != debianARM {
		return fmt.Errorf(message)
	}
	return nil
}

func prepareDebian(dir string, m machine, password string) error {
	if m.Arch != "aarch64" || m.Disk < 12 || m.RAM < 1024 || len(password) < 12 || len(password) > 128 {
		return fmt.Errorf("Debian automatic setup needs ARM64, 12 GiB disk, 1024 MiB RAM and a 12–128 byte root password")
	}
	media, err := os.Open(filepath.Join(dir, "..", "media", m.ISO))
	if err != nil {
		return err
	}
	defer media.Close()
	if err = verifyDebian(media); err != nil {
		return err
	}
	encrypted, err := sha512_crypt.New().Generate([]byte(password), nil)
	if err != nil {
		return err
	}
	for _, part := range []struct {
		name         string
		offset, size int64
	}{{"linux", 334780416, 37732288}, {"initrd", 372512768, 25920881}} {
		f, err := os.OpenFile(filepath.Join(dir, part.name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, err = io.CopyN(f, io.NewSectionReader(media, part.offset, part.size), part.size)
		if err == nil && part.name == "initrd" {
			_, err = f.Write(preseedArchive(encrypted))
		}
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// Linux accepts concatenated compressed and uncompressed newc archives.
func preseedArchive(encrypted string) []byte {
	data := []byte(seed + "d-i passwd/root-password-crypted password " + encrypted + "\n")
	buf := []byte{0, 0, 0} // align after the 25920881-byte gzip member
	add := func(name string, mode int, body []byte) {
		header := fmt.Sprintf("070701%08x%08x%08x%08x%08x%08x%08x%08x%08x%08x%08x%08x%08x", 1, mode, 0, 0, 1, 0, len(body), 0, 0, 0, 0, len(name)+1, 0)
		buf = append(buf, header...)
		buf = append(buf, name...)
		buf = append(buf, 0)
		for (len(buf)-3)%4 != 0 {
			buf = append(buf, 0)
		}
		buf = append(buf, body...)
		for (len(buf)-3)%4 != 0 {
			buf = append(buf, 0)
		}
	}
	add("preseed.cfg", 0100600, data)
	add("TRAILER!!!", 0, nil)
	return buf
}

const seed = `
d-i debian-installer/locale string en_US.UTF-8
d-i keyboard-configuration/xkb-keymap select us
d-i netcfg/get_hostname string droidve
d-i netcfg/get_domain string local
d-i netcfg/choose_interface select auto
d-i hw-detect/load_firmware boolean false
d-i clock-setup/utc boolean true
d-i time/zone string UTC
d-i clock-setup/ntp boolean false
d-i apt-setup/use_mirror boolean false
d-i apt-setup/services-select multiselect
d-i apt-setup/cdrom/set-first boolean false
d-i apt-setup/disable-cdrom-entries boolean true
d-i passwd/make-user boolean false
d-i partman-auto/disk string /dev/vda
d-i partman-auto/method string regular
d-i partman-auto/choose_recipe select atomic
d-i partman-partitioning/confirm_write_new_label boolean true
d-i partman/choose_partition select finish
d-i partman/confirm boolean true
d-i partman/confirm_nooverwrite boolean true
d-i pkgsel/run_tasksel boolean false
d-i pkgsel/upgrade select none
popularity-contest popularity-contest/participate boolean false
d-i grub-installer/only_debian boolean true
d-i grub-installer/force-efi-extra-removable boolean true
d-i finish-install/reboot_in_progress note
d-i debian-installer/exit/poweroff boolean true
`
