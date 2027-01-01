package serverbackup

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"regexp"
)

// Only internal VM images use this exact layout. Never discount ordinary files
// or externally supplied paths from the restore budget.
var vmDisk = regexp.MustCompile("^files/controller/vms/[a-f0-9]{16}/disk[.]raw$")

// Limit the extra logical expansion across a restore to one maximum-sized VM.
// Files are always new and exclusive, so skipped bytes read back as zeros.
const holeAllowance int64 = 256 << 30

func restoreDisk(dst *os.File, src io.Reader, size int64, budget, holes *int64) (int64, error) {
	if size < 0 || size > 256<<30 {
		return 0, fmt.Errorf("invalid internal VM disk size")
	}
	const block = 64 << 10
	var zero, buf [block]byte
	var offset int64
	for offset < size {
		n := min(int64(block), size-offset)
		if _, err := io.ReadFull(src, buf[:n]); err != nil {
			return offset, err
		}
		if bytes.Equal(buf[:n], zero[:n]) && *holes >= n {
			*holes -= n
		} else {
			if !chargeBlocks(budget, n) {
				return offset, ErrRestoreBudget
			}
			if _, err := dst.WriteAt(buf[:n], offset); err != nil {
				return offset, err
			}

		}
		offset += n
	}
	return offset, dst.Truncate(size)
}

// Charge populated data in 4 KiB units, the Astra data partition block size.
// Check before rounding so even a maximum int64 header cannot wrap.
func chargeBlocks(budget *int64, size int64) bool {
	const block int64 = 4096
	if size < 0 || size > *budget {
		return false
	}
	padding := (block - size%block) % block
	if padding > *budget-size {
		return false
	}
	*budget -= size + padding
	return true
}
