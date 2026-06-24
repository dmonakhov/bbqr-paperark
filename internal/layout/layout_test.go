package layout

import (
	"bytes"
	"testing"

	bbqr "github.com/dmonakhov/bbqr-go"
)

func splitN(t *testing.T, nbytes int, opts bbqr.SplitOpts) (parts []string, version int) {
	t.Helper()
	data := make([]byte, nbytes)
	for i := range data {
		data[i] = byte(i*7 + 3) // deterministic
	}
	res, err := bbqr.Split(data, bbqr.TypeBinary, bbqr.EncBase32, opts)
	if err != nil {
		t.Fatalf("split: %v", err)
	}
	return res.Parts, res.Version
}

func countPages(pdf []byte) int {
	return bytes.Count(pdf, []byte("/Type /Page /Parent"))
}

func TestRenderDeterministicAndValid(t *testing.T) {
	parts, ver := splitN(t, 2400, bbqr.SplitOpts{MaxVersion: 18})
	o := Options{Fingerprint: "DEADBEEF", TextFallback: true}

	p1, err := Render(parts, ver, o)
	if err != nil {
		t.Fatal(err)
	}
	p2, err := Render(parts, ver, o)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(p1, p2) {
		t.Error("Render is not deterministic")
	}
	if !bytes.HasPrefix(p1, []byte("%PDF-1.4")) {
		t.Error("missing PDF header")
	}
	if !bytes.Contains(p1, []byte("%%EOF")) {
		t.Error("missing EOF marker")
	}
	if countPages(p1) < 1 {
		t.Error("no page objects")
	}
}

func TestRenderMultiPage(t *testing.T) {
	// Many parts + a large module forces more than one page.
	parts, ver := splitN(t, 6000, bbqr.SplitOpts{MaxVersion: 12})
	if len(parts) < 4 {
		t.Skipf("only %d parts", len(parts))
	}
	p, err := Render(parts, ver, Options{ModuleMM: 0.9, Cols: 2})
	if err != nil {
		t.Fatal(err)
	}
	if got := countPages(p); got < 2 {
		t.Errorf("expected multiple pages, got %d (parts=%d)", got, len(parts))
	}
}

func TestRenderErrors(t *testing.T) {
	parts, ver := splitN(t, 300, bbqr.SplitOpts{MaxVersion: 10})

	if _, err := Render(nil, ver, Options{}); err == nil {
		t.Error("empty parts should error")
	}
	// Absurdly large module => QR wider than a column.
	if _, err := Render(parts, ver, Options{ModuleMM: 5}); err == nil {
		t.Error("oversized module should error")
	}
	// Unknown page size.
	if _, err := Render(parts, ver, Options{Page: "A3"}); err == nil {
		t.Error("unknown page size should error")
	}
}

func TestCoverAndQRSharePage(t *testing.T) {
	parts, ver := splitN(t, 300, bbqr.SplitOpts{MaxVersion: 20}) // small: 1 grid page
	base := Options{Fingerprint: "DEADBEEF", SHA256Hex: "abcdef", Cols: 2}

	none, err := Render(parts, ver, base) // no cover (restore none, no notes)
	if err != nil {
		t.Fatal(err)
	}
	basePages := countPages(none)

	// A short (min) cover leaves room, so the QR codes flow onto the cover page:
	// no extra page is added, but the PDF must differ (cover text present).
	o := base
	o.RestoreDesc = "min"
	minPDF, err := Render(parts, ver, o)
	if err != nil {
		t.Fatal(err)
	}
	if countPages(minPDF) != basePages {
		t.Errorf("min: pages %d != baseline %d; QRs should share the cover page",
			countPages(minPDF), basePages)
	}
	if bytes.Equal(minPDF, none) {
		t.Error("min: cover content was not added")
	}

	// Every tier (and notes-only) adds cover content and never reduces pages.
	for _, o2 := range []Options{
		withRestore(base, "medium"),
		withRestore(base, "full"),
		withNoteLines(base, 6),
	} {
		p, err := Render(parts, ver, o2)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Equal(p, none) {
			t.Errorf("cover content not added for %+v", o2)
		}
		if countPages(p) < basePages {
			t.Errorf("cover reduced page count for %+v", o2)
		}
	}
}

func withRestore(o Options, lvl string) Options { o.RestoreDesc = lvl; return o }
func withNoteLines(o Options, n int) Options    { o.NoteLines = n; return o }

// TestTwoRowsFitFullPage: a full-v20 part is tall (its hand-key fallback is
// ~1250 chars), but a no-cover full page must still fit at least two rows of the
// grid at the default 3 cols / 0.6 mm, or pages are left half-empty.
func TestTwoRowsFitFullPage(t *testing.T) {
	v := MaxFitVersion(Options{}) // v20 at defaults
	parts, got := splitN(t, 9000, bbqr.SplitOpts{MinVersion: v, MaxVersion: v})
	if got != v {
		t.Fatalf("forced v%d, got v%d", v, got)
	}
	if len(parts) < 7 {
		t.Fatalf("need >=7 full parts, got %d", len(parts))
	}
	// 7 full parts: with 2 rows x 3 cols = 6 per full page, this needs 2 pages;
	// if only one row fit (3/page) it would need 3.
	pdf, err := Render(parts[:7], v, Options{TextFallback: true}) // no cover
	if err != nil {
		t.Fatal(err)
	}
	if p := countPages(pdf); p > 2 {
		t.Errorf("7 full-v%d parts spanned %d pages; a full page must hold >=2 rows (6 cells)", v, p)
	}
}

func TestPadParts(t *testing.T) {
	parts := []string{"a", "b", "c", "d", "e"}
	got := padParts(parts, 6)
	if len(got) != 6 {
		t.Fatalf("len = %d, want 6", len(got))
	}
	for i := range parts {
		if got[i] != parts[i] {
			t.Fatalf("prefix changed at %d", i)
		}
	}
	if got[5] != "a" { // padding cycles unique set from the start
		t.Errorf("pad[0] = %q want a", got[5])
	}

	// Capacity == len: unchanged.
	if g := padParts([]string{"a", "b", "c"}, 3); len(g) != 3 {
		t.Errorf("padded to %d", len(g))
	}
	// Capacity < len (never happens via caller): unchanged.
	if g := padParts([]string{"a", "b", "c"}, 2); len(g) != 3 {
		t.Errorf("shrunk to %d", len(g))
	}
	// Padding cycles the UNIQUE set even when input has duplicates.
	got = padParts([]string{"a", "a", "b"}, 6)
	want := []string{"a", "a", "b", "a", "b", "a"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("dup-pad = %v, want %v", got, want)
		}
	}
}

func TestDedupStrings(t *testing.T) {
	got := dedupStrings([]string{"b", "a", "b", "c", "a"})
	want := []string{"b", "a", "c"}
	if len(got) != len(want) {
		t.Fatalf("dedup = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("dedup = %v want %v", got, want)
		}
	}
}

func TestFillLastPageNoExtraPages(t *testing.T) {
	parts, ver := splitN(t, 6000, bbqr.SplitOpts{MaxVersion: 12})
	o := Options{Cols: 2, ModuleMM: 0.9}
	noFill, err := Render(parts, ver, o)
	if err != nil {
		t.Fatal(err)
	}
	o.FillLastPage = true
	fill, err := Render(parts, ver, o)
	if err != nil {
		t.Fatal(err)
	}
	if countPages(noFill) != countPages(fill) {
		t.Errorf("fill changed page count: %d -> %d", countPages(noFill), countPages(fill))
	}
	if !bytes.Equal(fill, mustRender(t, parts, ver, o)) {
		t.Error("fill not deterministic")
	}
}

func mustRender(t *testing.T, parts []string, ver int, o Options) []byte {
	t.Helper()
	b, err := Render(parts, ver, o)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestMaxFitVersion(t *testing.T) {
	// Defaults: 3 columns, 0.6 mm, Letter -> v20 is the largest that fits.
	if v := MaxFitVersion(Options{}); v != 20 {
		t.Errorf("default MaxFitVersion = %d, want 20", v)
	}
	// Wider columns (2) fit a higher version.
	if v := MaxFitVersion(Options{Cols: 2}); v <= 20 {
		t.Errorf("2-col MaxFitVersion = %d, want > 20", v)
	}
	// A huge module fits nothing.
	if v := MaxFitVersion(Options{ModuleMM: 5}); v != 0 {
		t.Errorf("oversized-module MaxFitVersion = %d, want 0", v)
	}
	// Whatever fits must actually render within the column.
	v := MaxFitVersion(Options{})
	if _, err := Render(mkParts(t, v), v, Options{}); err != nil {
		t.Errorf("MaxFitVersion v%d does not actually render: %v", v, err)
	}
}

// mkParts makes a one-part BBQr set forced to exactly version v.
func mkParts(t *testing.T, v int) []string {
	t.Helper()
	parts, got := splitN(t, 200, bbqr.SplitOpts{MinVersion: v, MaxVersion: v, MaxSplit: 1})
	if got != v {
		t.Fatalf("forced version %d, got %d", v, got)
	}
	return parts
}

func TestWordWrap(t *testing.T) {
	got := wordWrap("the quick brown fox", 9)
	for _, ln := range got {
		if len(ln) > 9 {
			t.Errorf("line too long: %q", ln)
		}
	}
	// Overlong token is hard-split.
	hs := wordWrap("AAAAAAAAAAAA", 5)
	if len(hs) != 3 || hs[0] != "AAAAA" {
		t.Errorf("hard-split = %v", hs)
	}
}

func TestGroupWrap(t *testing.T) {
	if g := groupsPerLine(26, 8); g != 3 { // 3*8 + 2 = 26
		t.Errorf("groupsPerLine = %d want 3", g)
	}
	lines := groupWrap("ABCDEFGHIJKLMNOPQR", 8, 2) // 18 chars -> chunks 8,8,2 -> 2 per line
	if len(lines) != 2 || lines[0] != "ABCDEFGH IJKLMNOP" || lines[1] != "QR" {
		t.Errorf("groupWrap = %v", lines)
	}
}

func TestWrap(t *testing.T) {
	got := wrap("ABCDEFG", 3)
	want := []string{"ABC", "DEF", "G"}
	if len(got) != len(want) {
		t.Fatalf("wrap lines = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("wrap[%d] = %q want %q", i, got[i], want[i])
		}
	}
}
