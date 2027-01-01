package runtime

import (
	"fmt"
	"os"
	"path/filepath"
)

// A pending transaction owns the previous tree until the commit rename.
// A worker crash before commit restores each original entry on startup.
var restoreEntries = []string{"rootfs", "data", "config.json"}

func recoverInterrupted(dir string) error {
	pending := filepath.Join(dir, ".rollback")
	if st, e := os.Lstat(pending); os.IsNotExist(e) {
		return nil
	} else if e != nil || !st.IsDir() {
		return fmt.Errorf("invalid rollback directory")
	}
	for _, name := range restoreEntries {
		saved := filepath.Join(pending, name)
		if _, e := os.Lstat(saved); os.IsNotExist(e) {
			continue
		} else if e != nil {
			return e
		}
		dst := filepath.Join(dir, name)
		if e := os.RemoveAll(dst); e != nil {
			return e
		}
		if e := os.Rename(saved, dst); e != nil {
			return e
		}
	}
	return os.Remove(pending)
}
func installTree(dir, stage string) (err error) {
	pending := filepath.Join(dir, ".rollback")
	if e := os.Mkdir(pending, 0700); e != nil {
		return e
	}
	defer func() {
		if err != nil {
			if rollback := recoverInterrupted(dir); rollback != nil {
				err = fmt.Errorf("%w, rollback needs attention: %v", err, rollback)
			}
		}
	}()
	for _, name := range restoreEntries {
		old := filepath.Join(dir, name)
		if err = os.Rename(old, filepath.Join(pending, name)); err != nil {
			return err
		}
		if err = os.Rename(filepath.Join(stage, name), old); err != nil {
			return err
		}
	}
	return os.Rename(pending, filepath.Join(stage, "previous"))
}
