package vault

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"filippo.io/age"
)

const blockSize = 2 << 20
const maxRaw = 16 << 30

var objectName = regexp.MustCompile("^[a-f0-9]{64}$")

type Block struct{ Plain, Stored string }
type Point struct {
	BeforeUpdate string `json:",omitempty"`
	At           time.Time
	Bytes, Added int64
	Blocks       []Block `json:",omitempty"`
}
type Repository struct {
	Recipient   string
	Wrapped     []byte
	Keep, Hours int
	Points      []Point
	LastAttempt time.Time
	LastAudit   time.Time
	AuditError  string
	LastTrial   time.Time
	TrialPoint  time.Time
	LastError   string
	dir         string
}

func Open(dir string) (*Repository, error) {
	var r Repository
	data, e := os.ReadFile(filepath.Join(dir, "index.json"))
	if e != nil {
		return nil, e
	}
	if json.Unmarshal(data, &r) != nil || r.Keep < 1 || r.Keep > 30 || r.Hours < 0 || r.Hours > 720 {
		return nil, fmt.Errorf("invalid recovery index")
	}
	r.dir = dir
	return &r, nil
}
func Init(dir, password, kit string, keep, hours int) (*Repository, error) {
	if keep < 1 || keep > 30 || hours < 0 || hours > 720 {
		return nil, fmt.Errorf("choose 1–30 copies and 0–720 hours")
	}
	if _, err := os.Stat(filepath.Join(dir, "index.json")); !os.IsNotExist(err) {
		return nil, fmt.Errorf("recovery already configured")
	}
	pub, secret, e := Kit()
	if e != nil {
		return nil, e
	}
	var buf bytes.Buffer
	w, e := Encrypt(&buf, password, kit)
	if e != nil {
		return nil, e
	}
	if _, e = io.WriteString(w, secret); e != nil {
		return nil, e
	}
	if e = w.Close(); e != nil {
		return nil, e
	}
	r := &Repository{Recipient: pub, Wrapped: buf.Bytes(), Keep: keep, Hours: hours, dir: dir}
	if e = os.MkdirAll(dir, 0700); e != nil {
		return nil, e
	}
	return r, r.Save()
}
func (r *Repository) Save() error {
	b, e := json.Marshal(r)
	if e != nil {
		return e
	}
	return r.put("index.json", b)
}
func (r *Repository) put(name string, b []byte) error {
	f, e := os.CreateTemp(r.dir, ".writing-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return os.Rename(f.Name(), filepath.Join(r.dir, name))
}
func hash(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func (r *Repository) read(b Block) ([]byte, error) {
	if !objectName.MatchString(b.Stored) {
		return nil, fmt.Errorf("invalid block")
	}
	f, e := os.Open(filepath.Join(r.dir, b.Stored))
	if e != nil {
		return nil, e
	}
	defer f.Close()
	data, e := io.ReadAll(io.LimitReader(f, blockSize+65536))
	if e != nil || hash(data) != b.Stored {
		return nil, fmt.Errorf("damaged backup block")
	}
	return data, nil
}

// The worker keeps a public recipient for unattended incremental writes.
// Neither the plaintext identity nor either unlock method is retained.
func (r *Repository) Capture(ctx context.Context, src io.Reader) error {
	return r.CaptureForUpdate(ctx, src, "")
}

// CaptureForUpdate commits the launcher revision pair in the same index write
// as its recovery point. Ordinary snapshots leave the field empty.
func (r *Repository) CaptureForUpdate(ctx context.Context, src io.Reader, revision string) error {
	pub, e := age.ParseX25519Recipient(r.Recipient)
	if e != nil {
		return e
	}
	reuse := map[string]Block{}
	for _, p := range r.Points {
		for _, b := range p.Blocks {
			reuse[b.Plain] = b
		}
	}
	point := Point{At: time.Now().UTC(), BeforeUpdate: revision}
	buf := make([]byte, blockSize)
	for {
		if e = ctx.Err(); e != nil {
			return e
		}
		n, err := io.ReadFull(src, buf)
		if err == io.EOF {
			break
		}
		if err != nil && err != io.ErrUnexpectedEOF {
			return err
		}
		point.Bytes += int64(n)
		if point.Bytes > maxRaw {
			return fmt.Errorf("unpacked backup exceeds 16 GiB")
		}
		plain := hash(buf[:n])
		if b, ok := reuse[plain]; ok {
			if _, err = r.read(b); err != nil {
				return err
			}
			point.Blocks = append(point.Blocks, b)
			continue
		}
		var out bytes.Buffer
		enc, err := age.Encrypt(&out, pub)
		if err != nil {
			return err
		}
		z, _ := gzip.NewWriterLevel(enc, gzip.BestSpeed)
		if _, err = z.Write(buf[:n]); err != nil {
			return err
		}
		if err = z.Close(); err != nil {
			return err
		}
		if err = enc.Close(); err != nil {
			return err
		}
		b := Block{plain, hash(out.Bytes())}
		if err = r.put(b.Stored, out.Bytes()); err != nil {
			return err
		}
		point.Added += int64(out.Len())
		reuse[plain] = b
		point.Blocks = append(point.Blocks, b)
	}
	if point.Bytes == 0 {
		return fmt.Errorf("empty recovery source")
	}
	previous := r.Points
	r.Points = append([]Point{point}, previous...)
	if len(r.Points) > r.Keep {
		r.Points = r.Points[:r.Keep]
	}
	if e = r.Save(); e != nil {
		r.Points = previous
		return e
	}
	return r.Prune()
}
func (r *Repository) Prune() error {
	refs := map[string]bool{}
	for _, p := range r.Points {
		for _, b := range p.Blocks {
			refs[b.Stored] = true
		}
	}
	entries, e := os.ReadDir(r.dir)
	if e != nil {
		return e
	}
	for _, f := range entries {
		if objectName.MatchString(f.Name()) && !refs[f.Name()] {
			if e = os.Remove(filepath.Join(r.dir, f.Name())); e != nil {
				return e
			}
		}
	}
	return nil
}
func (r *Repository) Restore(ctx context.Context, at time.Time, credential string, kit bool, dst io.Writer) error {
	src, e := Decrypt(bytes.NewReader(r.Wrapped), credential, kit)
	if e != nil {
		return e
	}
	raw, e := io.ReadAll(io.LimitReader(src, 256))
	if e != nil {
		return e
	}
	id, e := age.ParseX25519Identity(string(raw))
	if e != nil || id.Recipient().String() != r.Recipient {
		return ErrUnlock
	}
	for _, p := range r.Points {
		if !p.At.Equal(at) {
			continue
		}
		left := p.Bytes
		if left <= 0 || left > maxRaw {
			return fmt.Errorf("invalid archive size")
		}
		for _, b := range p.Blocks {
			if e = ctx.Err(); e != nil {
				return e
			}
			data, e := r.read(b)
			if e != nil {
				return e
			}
			reader, e := age.Decrypt(bytes.NewReader(data), id)
			if e != nil {
				return e
			}
			z, e := gzip.NewReader(reader)
			if e != nil {
				return e
			}
			payload, e := io.ReadAll(io.LimitReader(z, blockSize+1))
			z.Close()
			if e != nil || int64(len(payload)) != min(left, blockSize) || hash(payload) != b.Plain {
				return fmt.Errorf("invalid archive data")
			}
			if _, e = dst.Write(payload); e != nil {
				return e
			}
			left -= int64(len(payload))
		}
		if left == 0 {
			return nil
		}
		return fmt.Errorf("missing archive blocks")
	}
	return fmt.Errorf("recovery point not found")
}

// Audit checks encrypted bytes without keeping a decryption credential on the
// worker. A successful audit cannot replace a trial restore with a user key.
func (r *Repository) Audit(ctx context.Context) error {
	seen := map[string]bool{}
	for _, p := range r.Points {
		if p.Bytes <= 0 || p.Bytes > maxRaw || len(p.Blocks) != int((p.Bytes+blockSize-1)/blockSize) {
			return fmt.Errorf("incomplete recovery index")
		}
		for _, b := range p.Blocks {
			if err := ctx.Err(); err != nil {
				return err
			}
			if seen[b.Stored] {
				continue
			}
			if _, err := r.read(b); err != nil {
				return fmt.Errorf("missing or damaged backup block")
			}
			seen[b.Stored] = true
		}
	}
	return nil
}
