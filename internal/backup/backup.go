// Package backup holds helpers for treating a Coldcard .7z backup as an opaque
// blob: the 7z magic guard, SHA-256 identification fingerprint, and the
// canonical .bbqr.txt sidecar (one BBQr part per line) used as archival
// ground truth. This package never decrypts or inspects the backup contents.
package backup

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
)

// sevenZMagic is the 7z signature "7z BC AF 27 1C". Coldcard backups are 7z
// archives; the guard prevents accidentally encoding a plaintext seed file.
var sevenZMagic = []byte{0x37, 0x7A, 0xBC, 0xAF, 0x27, 0x1C}

// LooksLike7z reports whether b starts with the 7z magic bytes.
func LooksLike7z(b []byte) bool {
	return len(b) >= len(sevenZMagic) && bytes.Equal(b[:len(sevenZMagic)], sevenZMagic)
}

// Sha256Hex returns the lowercase 64-char hex SHA-256 of the blob.
func Sha256Hex(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// Fingerprint is the first 8 hex chars (32 bits) of a SHA-256, uppercased, for
// at-a-glance identification of a backup. Derived from the encrypted blob whose
// salt is randomized per backup, so it carries no seed information.
func Fingerprint(sha256hex string) string {
	if len(sha256hex) < 8 {
		return strings.ToUpper(sha256hex)
	}
	return strings.ToUpper(sha256hex[:8])
}

// ShortHash is the first 8 hex chars of SHA-256(s), for per-QR mis-scan checks.
func ShortHash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])[:8]
}

// Chunk inserts a space every n chars, to help a human re-type a fallback line.
func Chunk(s string, n int) string {
	if n <= 0 || len(s) <= n {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i += n {
		if i > 0 {
			b.WriteByte(' ')
		}
		end := i + n
		if end > len(s) {
			end = len(s)
		}
		b.WriteString(s[i:end])
	}
	return b.String()
}

var encodingNames = map[byte]string{'2': "Base32", 'H': "Hex", 'Z': "Zlib+Base32"}
var fileTypeNames = map[byte]string{'B': "Binary", 'P': "PSBT", 'T': "Transaction",
	'U': "Unicode Text", 'J': "JSON", 'C': "CBOR", 'X': "Executable"}

func nameOf(m map[byte]string, c byte) string {
	if s, ok := m[c]; ok {
		return s
	}
	return "unknown"
}

// WriteSidecar writes the canonical .bbqr.txt ground-truth file: metadata
// comments followed by one BBQr part per line.
func WriteSidecar(w io.Writer, parts []string, version int, encoding, fileType byte, sha256hex string) error {
	bw := bufio.NewWriter(w)
	fmt.Fprintf(bw, "# Coldcard paper backup - canonical BBQr parts (ground truth)\n")
	fmt.Fprintf(bw, "# Total parts: %d, QR version: %d, encoding: %c (%s)\n",
		len(parts), version, encoding, nameOf(encodingNames, encoding))
	fmt.Fprintf(bw, "# file-type: %c (%s), payload: 7z encrypted backup\n",
		fileType, nameOf(fileTypeNames, fileType))
	fmt.Fprintf(bw, "# Blob fingerprint (sha256[:8]): %s\n", Fingerprint(sha256hex))
	fmt.Fprintf(bw, "# Blob full SHA-256: %s\n", sha256hex)
	fmt.Fprintf(bw, "# To recover: scan all QR codes with a Coldcard Q, or feed the\n")
	fmt.Fprintf(bw, "# lines below into any BBQr-compatible joiner to rebuild the .7z\n")
	fmt.Fprintf(bw, "# and use the Coldcard 'Restore Backup' flow.\n")
	for _, p := range parts {
		if _, err := fmt.Fprintln(bw, p); err != nil {
			return err
		}
	}
	return bw.Flush()
}

// ReadSidecar returns the non-comment, non-blank lines (the BBQr parts).
func ReadSidecar(r io.Reader) ([]string, error) {
	var parts []string
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024) // large parts (high QR versions)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts = append(parts, line)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return parts, nil
}
