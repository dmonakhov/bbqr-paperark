package backup

import (
	"bytes"
	"testing"

	bbqr "github.com/dmonakhov/bbqr-go"
)

func TestLooksLike7z(t *testing.T) {
	good := []byte{0x37, 0x7A, 0xBC, 0xAF, 0x27, 0x1C, 0x00, 0x01}
	if !LooksLike7z(good) {
		t.Error("valid 7z magic rejected")
	}
	for _, bad := range [][]byte{nil, {0x37}, []byte("not a 7z file at all")} {
		if LooksLike7z(bad) {
			t.Errorf("non-7z %v accepted", bad)
		}
	}
}

func TestFingerprintAndShortHash(t *testing.T) {
	sha := Sha256Hex([]byte("hello"))
	if len(sha) != 64 {
		t.Fatalf("sha len %d", len(sha))
	}
	fpr := Fingerprint(sha)
	if len(fpr) != 8 || fpr != "2CF24DBA" {
		t.Errorf("fingerprint = %q", fpr)
	}
	if h := ShortHash("B$2B0100ABCD"); len(h) != 8 {
		t.Errorf("short hash len %d", len(h))
	}
}

func TestChunk(t *testing.T) {
	if got := Chunk("ABCDEFGHIJ", 4); got != "ABCD EFGH IJ" {
		t.Errorf("Chunk = %q", got)
	}
	if got := Chunk("ABC", 4); got != "ABC" {
		t.Errorf("short Chunk = %q", got)
	}
}

func TestSidecarRoundTrip(t *testing.T) {
	data := bytes.Repeat([]byte{0xde, 0xad, 0xbe, 0xef}, 200)
	res, err := bbqr.Split(data, bbqr.TypeBinary, bbqr.EncBase32, bbqr.SplitOpts{MaxVersion: 12})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := WriteSidecar(&buf, res.Parts, res.Version, res.Encoding, res.FileType, Sha256Hex(data)); err != nil {
		t.Fatal(err)
	}
	parts, err := ReadSidecar(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if len(parts) != len(res.Parts) {
		t.Fatalf("read %d parts, wrote %d", len(parts), len(res.Parts))
	}
	for i := range parts {
		if parts[i] != res.Parts[i] {
			t.Fatalf("part %d differs", i)
		}
	}
	_, got, err := bbqr.Join(parts)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("join sidecar parts: err=%v equal=%v", err, bytes.Equal(got, data))
	}
}
