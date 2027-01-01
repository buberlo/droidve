package controller

import (
	"context"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"
)

// A NAS import never publishes a block device. Only regular images in the
// chosen share root are eligible. No network credentials are persisted.
type nasMedia struct {
	Name  string
	Bytes int64
}

func (q shareRequest) mediaNames() ([]nasMedia, error) {
	files := []nasMedia{}
	add := func(name string, info os.FileInfo) {
		if isoName.MatchString(name) && info.Mode().IsRegular() && info.Size() >= 32774 && info.Size() <= 16<<30 {
			files = append(files, nasMedia{name, info.Size()})
		}
	}
	if q.Protocol == "NFS" {
		target, err := q.mountNFS()
		if err != nil {
			return nil, err
		}
		defer target.Close()
		timer := time.AfterFunc(20*time.Second, target.Close)
		defer timer.Stop()
		entries, err := target.ReadDirPlus(".")
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if !e.Attr.IsSet && isoName.MatchString(e.Name()) {
				if info, _, err := target.Lookup(e.Name()); err == nil {
					add(e.Name(), info)
				}
			} else {
				add(e.Name(), e)
			}
		}
	} else {
		share, _, release, err := q.mountSMB()
		if err != nil {
			return nil, err
		}
		defer release()
		entries, err := share.ReadDir(".")
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			add(e.Name(), e)
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	return files, nil
}

func (q shareRequest) openMedia() (io.ReaderAt, int64, func(), error) {
	if q.Protocol == "NFS" {
		target, err := q.mountNFS()
		if err != nil {
			return nil, 0, nil, err
		}
		timer := time.AfterFunc(20*time.Second, target.Close)
		defer timer.Stop()
		info, _, err := target.Lookup(q.File)
		if err != nil || !info.Mode().IsRegular() {
			target.Close()
			return nil, 0, nil, os.ErrInvalid
		}
		f, err := target.Open(q.File)
		if err != nil {
			target.Close()
			return nil, 0, nil, err
		}
		return &nfsDiskFile{shareFile: f, disconnect: target.Close, timeout: 20 * time.Second}, info.Size(), target.Close, nil
	}
	share, conn, release, err := q.mountSMB()
	if err != nil {
		return nil, 0, nil, err
	}
	info, err := share.Lstat(q.File)
	if err != nil || !info.Mode().IsRegular() {
		release()
		return nil, 0, nil, os.ErrInvalid
	}
	f, err := share.OpenFile(q.File, os.O_RDONLY, 0)
	if err != nil {
		release()
		return nil, 0, nil, err
	}
	closeFile := func() { conn.SetDeadline(time.Now().Add(4 * time.Second)); f.Close(); release() }
	info, err = f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		closeFile()
		return nil, 0, nil, os.ErrInvalid
	}
	return &smbDiskFile{shareFile: f, conn: conn, timeout: 20 * time.Second}, info.Size(), closeFile, nil
}

// Reject truncated files even when their first sectors look like an ISO.
type mediaStream struct {
	ctx          context.Context
	source       io.ReaderAt
	offset, size int64
}

func (s *mediaStream) Read(b []byte) (int, error) {
	if err := s.ctx.Err(); err != nil {
		return 0, err
	}
	if s.offset == s.size {
		return 0, io.EOF
	}
	if len(b) == 0 {
		return 0, nil
	}
	n, err := s.source.ReadAt(b[:min(int64(len(b)), s.size-s.offset)], s.offset)
	s.offset += int64(n)
	if err == io.EOF && s.offset < s.size {
		return n, io.ErrUnexpectedEOF
	}
	if n == 0 && err == nil {
		return 0, io.ErrNoProgress
	}
	return n, err
}

func (h *vmHost) shareMedia(w http.ResponseWriter, r *http.Request) {
	var q struct {
		shareRequest
		SHA256 string
	}
	if decodeJSON(r, &q) != nil || (q.Protocol != "NFS" && q.Protocol != "SMB") || !q.validEndpoint() {
		writeError(w, 400, "Choose an SMB or NFS share on a private IPv4 server")
		return
	}
	if q.File == "" {
		files, err := q.mediaNames()
		if err != nil {
			writeError(w, 409, "Unable to list the share root. Check the server and access settings.")
			return
		}
		writeJSON(w, 200, files)
		return
	}
	if !isoName.MatchString(q.File) {
		writeError(w, 400, "Choose an ISO in the share root")
		return
	}
	if sum, err := hex.DecodeString(q.SHA256); q.SHA256 != "" && (err != nil || len(sum) != 32) {
		writeError(w, 400, "Expected a 64-digit SHA-256 digest")
		return
	}
	f, size, release, err := q.openMedia()
	if err != nil {
		writeError(w, 409, "Unable to open the selected ISO read-only")
		return
	}
	defer release()
	if size < 32774 || size > 16<<30 {
		writeError(w, 400, "Choose an ISO up to 16 GiB")
		return
	}
	r.Body = io.NopCloser(&mediaStream{ctx: r.Context(), source: f, size: size})
	r.SetPathValue("iso", q.File)
	r.Header.Set("X-ISO-SHA256", strings.ToLower(q.SHA256))
	h.upload(w, r)
}
