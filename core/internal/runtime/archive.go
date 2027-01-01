package runtime

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/buberlo/droidve/internal/guestarchive"
)

// CreateSnapshotArchive archives selected paths inside instDir into outPath (.tar.gz)
// and returns the SHA-256 hex digest and total compressed size.
func CreateSnapshotArchive(instDir string, relPaths []string, outPath string) (string, int64, error) {
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return "", 0, err
	}
	tmpPath := outPath + ".tmp"
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return "", 0, err
	}

	hasher := sha256.New()
	cw := &countingWriter{w: io.MultiWriter(f, hasher)}
	gw := gzip.NewWriter(cw)
	tw := tar.NewWriter(gw)

	writeErr := writeGuestTree(tw, instDir, relPaths)

	closeErr1 := tw.Close()
	closeErr2 := gw.Close()
	closeErr3 := f.Sync()
	closeErr4 := f.Close()

	if writeErr != nil {
		os.Remove(tmpPath)
		return "", 0, writeErr
	}
	for _, cerr := range []error{closeErr1, closeErr2, closeErr3, closeErr4} {
		if cerr != nil {
			os.Remove(tmpPath)
			return "", 0, cerr
		}
	}

	if err := os.Rename(tmpPath, outPath); err != nil {
		os.Remove(tmpPath)
		return "", 0, err
	}
	return hex.EncodeToString(hasher.Sum(nil)), cw.n, nil
}

// FileSHA256 computes the SHA-256 hex digest of a file.
func FileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ExtractTarGz extracts a .tar.gz or .tar archive safely into dstDir.
func ExtractTarGz(archivePath, dstDir string) error {
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return err
	}
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()

	var reader io.Reader = f
	lower := strings.ToLower(archivePath)
	if strings.HasSuffix(lower, ".gz") || strings.HasSuffix(lower, ".tgz") {
		gz, err := gzip.NewReader(f)
		if err != nil {
			return fmt.Errorf("gzip open: %w", err)
		}
		defer gz.Close()
		reader = gz
	}

	absDst, err := filepath.Abs(dstDir)
	if err != nil {
		return err
	}

	tr := tar.NewReader(reader)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("read tar: %w", err)
		}

		cleanName := filepath.Clean(hdr.Name)
		if cleanName == "." || cleanName == "" || strings.HasPrefix(cleanName, "..") || filepath.IsAbs(cleanName) {
			continue
		}
		target := filepath.Join(absDst, cleanName)
		if !strings.HasPrefix(target, absDst+string(os.PathSeparator)) && target != absDst {
			return fmt.Errorf("illegal archive path: %s", hdr.Name)
		}

		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, os.FileMode(hdr.Mode)&0o777); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			_ = os.Remove(target)
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(hdr.Mode)&0o777)
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, tr); err != nil {
				out.Close()
				return err
			}
			if err := out.Close(); err != nil {
				return err
			}
		case tar.TypeSymlink:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			_ = os.Remove(target)
			if err := os.Symlink(hdr.Linkname, target); err != nil {
				return err
			}
		case tar.TypeLink:
			linkDst := filepath.Join(absDst, filepath.Clean(hdr.Linkname))
			if strings.HasPrefix(linkDst, absDst+string(os.PathSeparator)) {
				if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
					return err
				}
				_ = os.Remove(target)
				_ = os.Link(linkDst, target)
			}
		}
	}
	return nil
}

// CopyDir recursively copies src directory to dst, preserving symlinks and modes.
func CopyDir(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dst, info.Mode()&0o777); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		srcPath := filepath.Join(src, entry.Name())
		dstPath := filepath.Join(dst, entry.Name())
		linfo, err := os.Lstat(srcPath)
		if err != nil {
			return err
		}
		switch {
		case linfo.Mode()&os.ModeSymlink != 0:
			target, err := os.Readlink(srcPath)
			if err != nil {
				return err
			}
			_ = os.Remove(dstPath)
			if err := os.Symlink(target, dstPath); err != nil {
				return err
			}
		case linfo.IsDir():
			if err := CopyDir(srcPath, dstPath); err != nil {
				return err
			}
		case linfo.Mode().IsRegular():
			if err := copyFile(srcPath, dstPath, linfo.Mode()&0o777); err != nil {
				return err
			}
		}
	}
	return nil
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

type countingWriter struct {
	w io.Writer
	n int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

func writeGuestTree(tw *tar.Writer, instDir string, relPaths []string) error {
	for _, rel := range relPaths {
		full := filepath.Join(instDir, rel)
		if _, err := os.Lstat(full); os.IsNotExist(err) {
			continue
		}
		err := filepath.Walk(full, func(path string, info os.FileInfo, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			arcRel, err := filepath.Rel(instDir, path)
			if err != nil {
				return err
			}
			arcRel = filepath.ToSlash(arcRel)

			var linkTarget string
			if info.Mode()&os.ModeSymlink != 0 {
				linkTarget, err = os.Readlink(path)
				if err != nil {
					return err
				}
			}
			// Stale Unix sockets have no persistent data. Services bind them again on start.
			if info.Mode()&os.ModeSocket != 0 || (info.Mode()&os.ModeNamedPipe != 0 && guestarchive.DiagnosticPipe(arcRel)) {
				return nil
			}
			hdr, err := tar.FileInfoHeader(info, linkTarget)
			if err != nil {
				return err
			}
			hdr.Name = arcRel
			if err := tw.WriteHeader(hdr); err != nil {
				return err
			}
			if info.Mode().IsRegular() {
				src, err := os.Open(path)
				if err != nil {
					return err
				}
				_, copyErr := io.Copy(tw, src)
				src.Close()
				if copyErr != nil {
					return copyErr
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}
