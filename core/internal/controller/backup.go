package controller

import (
	"bufio"
	"context"
	"encoding/base64"
	"fmt"
	"github.com/buberlo/droidve/internal/vault"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/buberlo/droidve/internal/crypto"
	"github.com/buberlo/droidve/internal/protocol"
)

// DVE1 is a fixed magic and 64 hex SHA-256 characters followed by the snapshot.
// The digest detects damage. It does not authenticate the publisher.
const backupMagic = "DVE1"

func (s *Server) recoveryKit(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.TLS == nil || r.Header.Get("Content-Type") != "application/json" {
		writeError(w, 400, "Recovery Kit requires HTTPS and JSON")
		return
	}
	pub, key, err := vault.Kit()
	if err != nil {
		writeError(w, 500, "Could not create Recovery Kit")
		return
	}
	writeJSON(w, 200, map[string]string{"public": pub, "secret": key})
}

func (s *Server) downloadBackup(w http.ResponseWriter, r *http.Request) {
	node, ok := s.resolveNode(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Minute)
	defer cancel()
	p := protocol.BackupChunk{Instance: r.PathValue("id"), Snapshot: r.PathValue("snap")}
	var list []protocol.SnapshotInfo
	if err := s.hub.Call(ctx, node.ID, "list_snapshots", map[string]string{"instance_id": p.Instance}, &list); err != nil {
		writeRPCError(w, err)
		return
	}
	for _, snap := range list {
		if snap.ID != p.Snapshot || snap.InstanceID != p.Instance {
			continue
		}
		if snap.SizeBytes <= 0 || snap.SizeBytes > protocol.MaxBackupBytes || len(snap.SHA256) != 64 {
			writeError(w, 400, "Unsupported backup size or digest")
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", snap.ID+".dvebackup"))
		var dst io.Writer = w
		var encrypted io.WriteCloser
		var err error
		if r.Method == "POST" {
			if r.TLS == nil || r.Header.Get("Origin") != "https://"+r.Host {
				writeError(w, 403, "Encrypted export requires same-origin HTTPS")
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 4096)
			if r.ParseForm() != nil {
				writeError(w, 400, "Invalid settings")
				return
			}
			encrypted, err = vault.Encrypt(w, r.PostForm.Get("password"), r.PostForm.Get("recipient"))
			if err != nil {
				w.Header().Del("Content-Disposition")
				writeError(w, 400, "Unable to encrypt backup")
				return
			}
			dst = encrypted
		} else {
			w.Header().Set("Content-Length", strconv.FormatInt(68+snap.SizeBytes, 10))
		}
		if _, err := io.WriteString(dst, backupMagic+snap.SHA256); err != nil {
			return
		}
		for p.Offset < snap.SizeBytes {
			var data []byte
			if err := s.hub.Call(ctx, node.ID, "backup_read", p, &data); err != nil || len(data) == 0 || int64(len(data)) > snap.SizeBytes-p.Offset {
				return
			}
			if _, err := dst.Write(data); err != nil {
				return
			}
			p.Offset += int64(len(data))
		}
		if encrypted != nil {
			if err := encrypted.Close(); err != nil {
				panic(http.ErrAbortHandler)
			}
		}
		return
	}
	writeError(w, 404, "Snapshot not found")
}

func (s *Server) importBackup(w http.ResponseWriter, r *http.Request) {
	node, ok := s.resolveNode(w, r)
	if !ok {
		return
	}
	if r.Header.Get("Content-Type") != "application/octet-stream" {
		writeError(w, 415, "Expected a DroidVE backup")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Minute)
	defer cancel()
	source := bufio.NewReader(http.MaxBytesReader(w, r.Body, protocol.MaxBackupBytes+68+vault.MaxOverhead))
	var body io.Reader = source
	magic, _ := source.Peek(4)
	if string(magic) == vault.Magic {
		key, err := base64.StdEncoding.DecodeString(r.Header.Get("X-DroidVE-Unlock"))
		if r.TLS == nil || err != nil || len(key) == 0 || len(key) > 512 {
			writeError(w, 400, "Encrypted backup requires a password or Recovery Kit over HTTPS")
			return
		}
		body, err = vault.Decrypt(source, string(key), r.Header.Get("X-DroidVE-Kit") == "1")
		if err != nil {
			writeError(w, 400, "Could not unlock backup")
			return
		}
	} else if r.Header.Get("X-DroidVE-Unlock") != "" {
		writeError(w, 400, "Expected an encrypted backup")
		return
	}
	var header [68]byte
	if _, err := io.ReadFull(body, header[:]); err != nil || string(header[:4]) != backupMagic {
		writeError(w, 400, "Invalid backup header")
		return
	}
	port, _ := strconv.Atoi(r.URL.Query().Get("port"))
	p := protocol.BackupChunk{ModelID: r.URL.Query().Get("modelId"), PostgresID: r.URL.Query().Get("postgresId"), RedisID: r.URL.Query().Get("redisId"), Transfer: crypto.RandomHex(16), Name: r.URL.Query().Get("name"), Port: port, Digest: string(header[4:])}
	user, _ := s.authenticateRequest(r)
	task := s.store.StartTask(node.ID, node.Name, "", "import_backup", user)
	success := false
	defer func() {
		if success {
			return
		}
		s.store.FinishTask(task.ID, "error", "Backup import failed")
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		_ = s.hub.Call(cleanup, node.ID, "backup_abort", protocol.BackupChunk{Transfer: p.Transfer}, nil)
	}()
	buf := make([]byte, protocol.BackupChunkSize)
	for {
		n, err := io.ReadFull(body, buf)
		if err == io.EOF {
			break
		}
		if err != nil && err != io.ErrUnexpectedEOF {
			writeError(w, 400, "Incomplete or oversized backup")
			return
		}
		p.Data = buf[:n]
		if err := s.hub.Call(ctx, node.ID, "backup_write", p, nil); err != nil {
			writeRPCError(w, err)
			return
		}
		p.Offset += int64(n)
		if err == io.ErrUnexpectedEOF {
			break
		}
	}
	p.Data = nil
	var info protocol.InstanceInfo
	if err := s.hub.Call(ctx, node.ID, restoreMethod("backup_commit", p.PostgresID, p.RedisID, p.ModelID), p, &info); err != nil {
		writeRPCError(w, err)
		return
	}
	success = true
	s.store.UpsertNodeInstance(node.ID, info)
	s.store.FinishTask(task.ID, "ok", "Restored "+info.Name)
	writeJSON(w, http.StatusCreated, info)
}
