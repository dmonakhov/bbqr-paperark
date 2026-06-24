// Package qr renders BBQr part strings into QR module matrices using QR
// ALPHANUMERIC mode at EC level L - the encoding BBQr mandates. BBQr part
// strings use only the QR alphanumeric charset, so skip2/go-qrcode selects
// alphanumeric mode automatically (5.5 bits/char rather than byte mode's 8).
package qr

import (
	"fmt"

	qrcode "github.com/skip2/go-qrcode"
)

// Size returns the module count per side for a QR version (no quiet zone).
func Size(version int) int { return 17 + 4*version }

// Encode renders line at the forced QR version, EC level L, returning the
// module matrix WITHOUT a quiet zone (the layout layer owns placement margins).
// modules[row][col], row 0 on top.
func Encode(line string, version int) ([][]bool, error) {
	c, err := qrcode.NewWithForcedVersion(line, version, qrcode.Low)
	if err != nil {
		return nil, fmt.Errorf("qr: encode v%d: %w", version, err)
	}
	c.DisableBorder = true // layout adds the quiet zone; Bitmap() re-encodes
	m := c.Bitmap()
	if n := Size(version); len(m) != n || (len(m) > 0 && len(m[0]) != n) {
		w := 0
		if len(m) > 0 {
			w = len(m[0])
		}
		return nil, fmt.Errorf("qr: unexpected matrix %dx%d for v%d (want %d)", len(m), w, version, n)
	}
	return m, nil
}
