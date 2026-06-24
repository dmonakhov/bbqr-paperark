// Package layout renders BBQr part strings into a deterministic, print-ready
// PDF: a paginated grid of QR codes, each with an identification label and an
// optional hand-key text fallback. Redundancy is BBQr-native (QR ECC plus any
// caller-supplied duplicate parts); there is no Reed-Solomon or interleaving.
package layout

import (
	"fmt"
	"strings"

	bbqr "github.com/dmonakhov/bbqr-go"
	"github.com/dmonakhov/bbqr-paperark/internal/backup"
	"github.com/dmonakhov/bbqr-paperark/internal/pdf"
	"github.com/dmonakhov/bbqr-paperark/internal/qr"
)

const mmToPt = 72.0 / 25.4

// Options controls the printed page geometry, labels, and front matter.
type Options struct {
	Page         string  // "A4" or "Letter"
	Cols         int     // QR columns per page
	ModuleMM     float64 // QR module size in mm
	QuietModules int     // quiet-zone modules around each QR
	MarginMM     float64 // page margin in mm
	Fingerprint  string  // 8-hex blob fingerprint, shown in header/labels
	TextFallback bool    // print the part string (grouped) under each QR

	SHA256Hex    string   // full hex SHA-256 of the blob, shown on the cover
	RestoreDesc  string   // "none" | "min" | "medium" | "full"
	Notes        []string // free-text notes printed on the cover
	NoteLines    int      // blank ruled handwriting lines on the cover
	NumCopies    int      // copies per part (cover wording only)
	FillLastPage bool     // pad the last page with extra copies of existing parts
}

const fbGroup = 8 // hand-key fallback grouping (chars between spaces)

func (o *Options) setDefaults() {
	if o.Page == "" {
		o.Page = "Letter"
	}
	if o.Cols == 0 {
		o.Cols = 3
	}
	if o.ModuleMM == 0 {
		o.ModuleMM = 0.6
	}
	if o.QuietModules == 0 {
		o.QuietModules = 4
	}
	if o.MarginMM == 0 {
		o.MarginMM = 10
	}
}

// MaxFitVersion returns the largest QR version whose rendered width (symbol +
// quiet zone) fits one column under these options, capped at 40, or 0 if even
// version 1 does not fit. Option defaults are applied. Callers cap the BBQr
// split's max version with this so the chosen QR always fits the page geometry.
func MaxFitVersion(o Options) int {
	o.setDefaults()
	pageW, _, err := pageSize(o.Page)
	if err != nil {
		return 0
	}
	modPt := o.ModuleMM * mmToPt
	if modPt <= 0 {
		return 0
	}
	margin := o.MarginMM * mmToPt
	colW := (pageW - 2*margin) / float64(o.Cols)
	// (17 + 4v + 2*quiet) * modPt <= colW
	maxModules := colW/modPt - float64(2*o.QuietModules)
	v := int((maxModules - 17) / 4)
	if v > 40 {
		v = 40
	}
	if v < 1 {
		return 0
	}
	return v
}

func pageSize(name string) (w, h float64, err error) {
	switch strings.ToLower(name) {
	case "a4":
		return pdf.A4Width, pdf.A4Height, nil
	case "letter":
		return pdf.LetterWidth, pdf.LetterHeight, nil
	default:
		return 0, 0, fmt.Errorf("layout: unknown page size %q (use A4 or Letter)", name)
	}
}

const (
	headerPt = 9.0
	labelPt  = 7.0
	fbPt     = 4.5 // small: the hand-key fallback is a last resort, and a full
	// v20 part is ~1250 chars, so a larger font would make each cell tall enough
	// that only one row fits a page.
	rowGap = 8.0
	charW  = 0.6 // Courier advance = 0.6 * fontPt
)

// Render builds the PDF. parts is the render list (may include duplicates);
// version is the shared QR version for every part.
func Render(parts []string, version int, o Options) ([]byte, error) {
	o.setDefaults()
	if len(parts) == 0 {
		return nil, fmt.Errorf("layout: no parts")
	}
	pageW, pageH, err := pageSize(o.Page)
	if err != nil {
		return nil, err
	}

	hdr, err := bbqr.ParseHeader(parts[0])
	if err != nil {
		return nil, fmt.Errorf("layout: %w", err)
	}

	modPt := o.ModuleMM * mmToPt
	qrModules := qr.Size(version) + 2*o.QuietModules
	qrPt := float64(qrModules) * modPt
	margin := o.MarginMM * mmToPt
	usableW := pageW - 2*margin
	colW := usableW / float64(o.Cols)
	if qrPt > colW {
		return nil, fmt.Errorf("layout: QR (%.0fpt) wider than column (%.0fpt); lower --module-mm, --cols, or --max-version", qrPt, colW)
	}

	labelH := labelPt * 1.6

	// Text-fallback geometry sized from the longest part so the grid stays uniform.
	fbLineH := fbPt * 1.15
	fbMaxChars := int((colW - 2) / (charW * fbPt))
	if fbMaxChars < 1 {
		fbMaxChars = 1
	}
	fbPerLine := groupsPerLine(fbMaxChars, fbGroup) // whole 8-char groups per line
	fbLines := 0
	if o.TextFallback {
		longest := 0
		for _, p := range parts {
			if len(p) > longest {
				longest = len(p)
			}
		}
		fbLines = len(groupWrap(strings.Repeat("X", longest), fbGroup, fbPerLine))
	}
	fbH := float64(fbLines) * fbLineH

	cellH := qrPt + labelH + fbH

	headerBand := headerPt * 1.5
	fullTopY := pageH - margin - headerBand

	rowsThatFit := func(topY float64) int {
		n := int((topY - margin + rowGap) / (cellH + rowGap))
		if n < 0 {
			n = 0
		}
		return n
	}
	rowsFull := rowsThatFit(fullTopY)
	if rowsFull < 1 {
		return nil, fmt.Errorf("layout: nothing fits a page; lower --module-mm or --max-version")
	}

	doc := pdf.New(pageW, pageH)

	// Front matter (cover) page(s): restore tier, notes, ruled lines. QR codes
	// then flow onto whatever vertical space is left on the cover's last page
	// before continuing on full grid pages, so the cover is not half-empty.
	var firstPage *pdf.Page
	firstTopY := fullTopY
	coverNeeded := (o.RestoreDesc != "" && o.RestoreDesc != "none") || len(o.Notes) > 0 || o.NoteLines > 0
	if coverNeeded {
		cp, cy := renderCover(doc, pageW, pageH, margin, o, version, hdr.NumParts)
		cy -= 6 // gap below cover text
		headingH := labelPt * 1.9
		if rowsThatFit(cy-headingH) >= 1 {
			cp.Text(margin, cy-labelPt, labelPt, "Backup QR codes (scan all; duplicate copies are ignored):")
			firstPage = cp
			firstTopY = cy - headingH
		}
		// else: cover filled the page; grid starts fresh below.
	}

	// Build grid-page descriptors with per-page capacity, padding for fill.
	type gpage struct {
		page   *pdf.Page // nil => created on demand as a full page
		topY   float64
		rows   int
		header bool
	}
	var gp []gpage
	if firstPage != nil {
		if r := rowsThatFit(firstTopY); r >= 1 {
			gp = append(gp, gpage{page: firstPage, topY: firstTopY, rows: r, header: false})
		}
	}
	capacity := 0
	for _, g := range gp {
		capacity += g.rows * o.Cols
	}
	for capacity < len(parts) || len(gp) == 0 {
		gp = append(gp, gpage{page: nil, topY: fullTopY, rows: rowsFull, header: true})
		capacity += rowsFull * o.Cols
	}
	if o.FillLastPage {
		// Fill the otherwise half-empty last page with extra copies of existing
		// parts (cycled over the unique set for even coverage). Page count is
		// unchanged - free damage tolerance from blank paper.
		parts = padParts(parts, capacity)
	}

	drawCell := func(page *pdf.Page, part string, cellX, cellTopY float64) error {
		matrix, err := qr.Encode(part, version)
		if err != nil {
			return err
		}
		qrX := cellX + (colW-qrPt)/2
		qrBottomY := cellTopY - qrPt
		page.QR(qrX+float64(o.QuietModules)*modPt, qrBottomY+float64(o.QuietModules)*modPt, modPt, matrix)
		ph, err := bbqr.ParseHeader(part)
		if err != nil {
			return err
		}
		label := fmt.Sprintf("[%s] part %d/%d  chk:%s",
			o.Fingerprint, ph.Which+1, ph.NumParts, backup.ShortHash(part))
		page.Text(centerX(cellX, colW, label, labelPt), qrBottomY-labelPt, labelPt, label)
		if o.TextFallback {
			y := qrBottomY - labelH
			for _, ln := range groupWrap(part, fbGroup, fbPerLine) {
				y -= fbLineH
				page.Text(qrX, y, fbPt, ln)
			}
		}
		return nil
	}

	idx := 0
	for gi := range gp {
		g := &gp[gi]
		if g.page == nil {
			g.page = doc.AddPage()
		}
		if g.header {
			head := fmt.Sprintf("bbqr-paperark   blob [%s]   %d BBQr parts   page %d/%d",
				o.Fingerprint, hdr.NumParts, gi+1, len(gp))
			g.page.Text(margin, pageH-margin-headerPt, headerPt, head)
		}
		for cell := 0; cell < g.rows*o.Cols && idx < len(parts); cell++ {
			row := cell / o.Cols
			col := cell % o.Cols
			cellX := margin + float64(col)*colW
			cellTopY := g.topY - float64(row)*(cellH+rowGap)
			if err := drawCell(g.page, parts[idx], cellX, cellTopY); err != nil {
				return nil, err
			}
			idx++
		}
	}
	return doc.Bytes()
}

// centerX returns an x so a monospace string of given size is centered in
// [x0, x0+w], never spilling left of x0.
func centerX(x0, w float64, s string, sizePt float64) float64 {
	textW := float64(len(s)) * charW * sizePt
	x := x0 + (w-textW)/2
	if x < x0 {
		x = x0
	}
	return x
}

// padParts grows parts up to capacity by appending extra copies of the existing
// unique parts, cycled in order so coverage stays even.
func padParts(parts []string, capacity int) []string {
	if capacity <= len(parts) || len(parts) == 0 {
		return parts
	}
	uniq := dedupStrings(parts)
	out := append([]string{}, parts...)
	for k := 0; len(out) < capacity; k++ {
		out = append(out, uniq[k%len(uniq)])
	}
	return out
}

// dedupStrings returns the distinct elements of in, preserving first-seen order.
func dedupStrings(in []string) []string {
	seen := make(map[string]bool, len(in))
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// groupsPerLine returns how many whole `group`-char chunks (separated by single
// spaces) fit in maxChars: g*group + (g-1) <= maxChars.
func groupsPerLine(maxChars, group int) int {
	g := (maxChars + 1) / (group + 1)
	if g < 1 {
		g = 1
	}
	return g
}

// groupWrap splits s into group-char chunks and lays perLine chunks per line,
// space-separated. Grouping helps a human keep their place when hand-keying;
// the spaces are not part of the payload and must be omitted on re-entry.
func groupWrap(s string, group, perLine int) []string {
	if group < 1 {
		group = 1
	}
	if perLine < 1 {
		perLine = 1
	}
	var chunks []string
	for i := 0; i < len(s); i += group {
		end := i + group
		if end > len(s) {
			end = len(s)
		}
		chunks = append(chunks, s[i:end])
	}
	var lines []string
	for i := 0; i < len(chunks); i += perLine {
		end := i + perLine
		if end > len(chunks) {
			end = len(chunks)
		}
		lines = append(lines, strings.Join(chunks[i:end], " "))
	}
	return lines
}

// wrap splits s into lines of at most width characters (no hyphenation; raw
// fixed-width wrap keeps the monospace columns aligned for hand transcription).
func wrap(s string, width int) []string {
	if width < 1 {
		width = 1
	}
	var lines []string
	for i := 0; i < len(s); i += width {
		end := i + width
		if end > len(s) {
			end = len(s)
		}
		lines = append(lines, s[i:end])
	}
	return lines
}
