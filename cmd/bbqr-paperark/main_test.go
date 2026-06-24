package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func samplePath(t *testing.T) string {
	t.Helper()
	p := filepath.Join("..", "..", "testdata", "sample-backup.7z")
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("fixture missing: %v", err)
	}
	return p
}

// TestEncodeDecodeRoundTrip drives the CLI on the vendored sample backup:
// encode (which also runs the decode-back self-test), then decode the sidecar
// and require byte-exact == input.
func TestEncodeDecodeRoundTrip(t *testing.T) {
	src := samplePath(t)
	dir := t.TempDir()
	out := filepath.Join(dir, "out.pdf")

	if rc := cmdEncode([]string{src, "-o", out}); rc != 0 {
		t.Fatalf("cmdEncode rc=%d", rc)
	}
	pdf, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF-1.4")) {
		t.Error("output is not a PDF")
	}
	sidecar := filepath.Join(dir, "out.bbqr.txt")
	if _, err := os.Stat(sidecar); err != nil {
		t.Fatalf("sidecar missing: %v", err)
	}

	restored := filepath.Join(dir, "restored.7z")
	if rc := cmdDecode([]string{sidecar, "-o", restored}); rc != 0 {
		t.Fatalf("cmdDecode rc=%d", rc)
	}
	got, _ := os.ReadFile(restored)
	want, _ := os.ReadFile(src)
	if !bytes.Equal(got, want) {
		t.Errorf("round-trip mismatch: %d vs %d bytes", len(got), len(want))
	}
}

func TestEncodeCopiesHexRoundTrip(t *testing.T) {
	src := samplePath(t)
	dir := t.TempDir()
	out := filepath.Join(dir, "c.pdf")

	if rc := cmdEncode([]string{src, "-o", out, "--nr-copies", "3", "--encoding", "H"}); rc != 0 {
		t.Fatalf("cmdEncode rc=%d", rc)
	}
	restored := filepath.Join(dir, "c.7z")
	if rc := cmdDecode([]string{filepath.Join(dir, "c.bbqr.txt"), "-o", restored}); rc != 0 {
		t.Fatalf("cmdDecode rc=%d", rc)
	}
	got, _ := os.ReadFile(restored)
	want, _ := os.ReadFile(src)
	if !bytes.Equal(got, want) {
		t.Error("round-trip mismatch (copies/hex)")
	}
}

func TestEncodeRejectsNon7z(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.bin")
	if err := os.WriteFile(bad, []byte("not a 7z file at all"), 0o644); err != nil {
		t.Fatal(err)
	}
	if rc := cmdEncode([]string{bad, "-o", filepath.Join(dir, "x.pdf"), "--sidecar=false"}); rc == 0 {
		t.Error("non-7z input should be rejected")
	}
}
