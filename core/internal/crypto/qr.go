package crypto

import (
	"fmt"
	"strings"

	qrcode "github.com/skip2/go-qrcode"
)

// GenerateQRSVG creates a clean, self-contained, scannable inline SVG QR code
// for the provided content using pure Go.
func GenerateQRSVG(content string) (string, error) {
	qr, err := qrcode.New(content, qrcode.Medium)
	if err != nil {
		return "", fmt.Errorf("encode qr: %w", err)
	}
	bitmap := qr.Bitmap()
	size := len(bitmap)
	if size == 0 {
		return "", fmt.Errorf("empty qr bitmap")
	}

	var b strings.Builder
	// Use a crisp viewBox with 1 unit per module; skip2's Bitmap() already includes the 4-module quiet zone.
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="220" height="220" shape-rendering="crispEdges" role="img" aria-label="DroidVE Pairing QR Code">`, size, size)
	fmt.Fprintf(&b, `<rect width="%d" height="%d" fill="#ffffff"/>`, size, size)
	b.WriteString(`<path fill="#0f172a" d="`)
	for y := 0; y < size; y++ {
		row := bitmap[y]
		x := 0
		for x < size {
			if !row[x] {
				x++
				continue
			}
			runStart := x
			for x < size && row[x] {
				x++
			}
			runLen := x - runStart
			fmt.Fprintf(&b, "M%d %dh%dv1h-%dz", runStart, y, runLen, runLen)
		}
	}
	b.WriteString(`"/></svg>`)
	return b.String(), nil
}
