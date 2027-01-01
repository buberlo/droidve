package runtime

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	_ "embed"
	"fmt"
	"io"
	"os"
)

// ARM64 loopback build. See pihole/README.md.
//
//go:embed pihole/pihole-FTL.gz
var piHoleFTL []byte

//go:embed pihole/LICENSE
var piHoleLicense []byte

func installPiHole(root *os.Root) error {
	z, err := gzip.NewReader(bytes.NewReader(piHoleFTL))
	if err != nil {
		return err
	}
	defer z.Close()
	const size = 10093945
	data, err := io.ReadAll(io.LimitReader(z, size+1))
	if err != nil {
		return err
	}
	if len(data) != size || fmt.Sprintf("%x", sha256.Sum256(data)) != "df15773334a4d913cbbc4431f175c920b88465b8248ce3565bead15c88b16eaa" {
		return fmt.Errorf("invalid Pi-hole ARM64 executable")
	}
	if err = root.Mkdir("opt/droidve-pihole", 0700); err != nil {
		return err
	}
	if err = root.WriteFile("opt/droidve-pihole/LICENSE", piHoleLicense, 0600); err != nil {
		return err
	}
	return root.WriteFile("opt/droidve-pihole/pihole-FTL", data, 0700)
}
