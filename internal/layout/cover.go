package layout

import (
	"fmt"
	"strings"

	"github.com/dmonakhov/bbqr-paperark/internal/pdf"
)

// coverFlow lays out wrapped text top-down across one or more cover pages,
// starting a new page when the pen runs past the bottom margin.
type coverFlow struct {
	doc          *pdf.Doc
	pageW, pageH float64
	margin       float64
	page         *pdf.Page
	y            float64 // current baseline-top tracker
}

func newCoverFlow(doc *pdf.Doc, pageW, pageH, margin float64) *coverFlow {
	cf := &coverFlow{doc: doc, pageW: pageW, pageH: pageH, margin: margin}
	cf.newPage()
	return cf
}

func (cf *coverFlow) usableW() float64 { return cf.pageW - 2*cf.margin }

func (cf *coverFlow) newPage() {
	cf.page = cf.doc.AddPage()
	cf.y = cf.pageH - cf.margin
}

// ensure starts a new page if dy would cross the bottom margin.
func (cf *coverFlow) ensure(dy float64) {
	if cf.y-dy < cf.margin {
		cf.newPage()
	}
}

func (cf *coverFlow) gap(dy float64) { cf.y -= dy }

// text emits one line at the given indent and advances the pen.
func (cf *coverFlow) text(s string, sizePt, indent float64) {
	cf.ensure(sizePt * 1.35)
	cf.page.Text(cf.margin+indent, cf.y-sizePt, sizePt, s)
	cf.y -= sizePt * 1.35
}

// wrapped word-wraps s to the column (minus indent) and emits each line.
func (cf *coverFlow) wrapped(s string, sizePt, indent float64) {
	maxChars := int((cf.usableW() - indent) / (charW * sizePt))
	if maxChars < 1 {
		maxChars = 1
	}
	for _, ln := range wordWrap(s, maxChars) {
		cf.text(ln, sizePt, indent)
	}
}

// rule draws a horizontal handwriting line.
func (cf *coverFlow) rule(width float64) {
	cf.ensure(14)
	cf.y -= 10
	cf.page.Line(cf.margin, cf.y, cf.margin+width, cf.y, 0.3)
	cf.y -= 4
}

// wordWrap greedily wraps text to at most width chars per line, breaking on
// spaces; a single word longer than width is hard-split.
func wordWrap(text string, width int) []string {
	var lines []string
	for _, para := range strings.Split(text, "\n") {
		words := strings.Fields(para)
		if len(words) == 0 {
			lines = append(lines, "")
			continue
		}
		cur := ""
		for _, w := range words {
			for len(w) > width { // hard-split overlong tokens
				if cur != "" {
					lines = append(lines, cur)
					cur = ""
				}
				lines = append(lines, w[:width])
				w = w[width:]
			}
			switch {
			case cur == "":
				cur = w
			case len(cur)+1+len(w) <= width:
				cur += " " + w
			default:
				lines = append(lines, cur)
				cur = w
			}
		}
		if cur != "" {
			lines = append(lines, cur)
		}
	}
	return lines
}

// renderCover appends the front-matter page(s): identification block, optional
// notes + ruled lines, and the restore instructions at the requested tier. It
// returns the last cover page and the current pen y, so the caller can flow QR
// codes into the space remaining below.
func renderCover(doc *pdf.Doc, pageW, pageH, margin float64, o Options, version, uniqueParts int) (*pdf.Page, float64) {
	cf := newCoverFlow(doc, pageW, pageH, margin)

	cf.text("Coldcard encrypted paper backup", 15, 0)
	cf.gap(2)
	cf.text(fmt.Sprintf("Blob fingerprint: [%s]", o.Fingerprint), 9, 0)
	if o.SHA256Hex != "" {
		cf.text("SHA-256: "+o.SHA256Hex, 8, 0)
	}
	copies := o.NumCopies
	if copies < 1 {
		copies = 1
	}
	if copies > 1 {
		cf.wrapped(fmt.Sprintf("%d unique BBQr parts, QR version %d, each printed %d times for redundancy.",
			uniqueParts, version, copies), 9, 0)
	} else {
		cf.text(fmt.Sprintf("%d BBQr parts, QR version %d.", uniqueParts, version), 9, 0)
	}
	cf.wrapped("The 12-word backup passphrase is NOT on this paper; it must be supplied at restore time.", 9, 0)
	cf.gap(6)

	if len(o.Notes) > 0 || o.NoteLines > 0 {
		cf.text("Notes (write below):", 11, 0)
		for _, n := range o.Notes {
			if strings.TrimSpace(n) != "" {
				cf.wrapped(n, 9, 0)
			}
		}
		for i := 0; i < o.NoteLines; i++ {
			cf.rule(cf.usableW())
		}
		cf.gap(6)
	}

	renderRestore(cf, o.RestoreDesc, uniqueParts)
	return cf.page, cf.y
}

func renderRestore(cf *coverFlow, level string, uniqueParts int) {
	switch level {
	case "", "none":
		return
	case "min":
		cf.text("How to restore", 11, 0)
		cf.wrapped("Scan all QR codes with a Coldcard Q (coldcard.com), or rebuild the .7z "+
			"with any BBQr tool (github.com/coinkite/BBQr) and use the Coldcard "+
			"'Restore Backup' flow.", 9, 0)
	case "medium":
		cf.text("How to restore", 11, 0)
		cf.wrapped("You need a Coldcard Q (with QR scanner) and the 12-word backup passphrase "+
			"set when this paper was made. The passphrase is NOT printed here."+
			"NOTE! Coldcard should has no active seed phrase", 9, 0)
		cf.gap(2)
		steps := []string{
			"1. Power on the Coldcard Q and enter your PIN.",
			"2. From the main menu, Import existing->Scan QR code",
			fmt.Sprintf("3. Scan the QR codes in any order. It stops when all %d parts are received; duplicate scans are ignored.", uniqueParts),
			"4. Enter the 12-word backup passphrase (lowercase, BIP-39 English).",
			"5. Confirm the wallet fingerprint and approve; the device reboots with the seed restored.",
		}
		for _, s := range steps {
			cf.wrapped(s, 9, 8)
		}
		cf.gap(2)
		cf.wrapped("Fallback: the text under each QR can be hand-typed (omit spaces) into any "+
			"BBQr joiner. References: coldcard.com/docs, github.com/coinkite/BBQr.", 9, 0)
	case "full":
		cf.text("How to restore - for archivists without a Coldcard", 11, 0)
		cf.wrapped("This is an encrypted backup of a Bitcoin wallet originally made on a Coldcard "+
			"(coldcard.com). The QR codes hold one 7-Zip (.7z) archive encrypted with "+
			"AES-256. The passphrase is 12 words from the BIP-39 English wordlist and is "+
			"NOT on this paper. A Coldcard is NOT required: any BIP-39/BIP-32 wallet can "+
			"recover the funds from the restored seed.", 9, 0)
		cf.gap(4)
		cf.text("Tools you will need", 10, 0)
		for _, s := range []string{
			"- A camera or QR scanner (zbarimg, ZXing, or any phone QR app).",
			"- Python 3 and the bbqr package (pip install bbqr; github.com/coinkite/BBQr).",
			"- A 7-Zip tool with AES-256 (p7zip on Linux/macOS, 7-Zip on Windows).",
			"- The 12-word backup passphrase (from the original owner).",
			"- Any BIP-39/BIP-32 wallet (Bitcoin Core, Electrum, Sparrow, ...).",
		} {
			cf.wrapped(s, 9, 8)
		}
		cf.gap(4)
		cf.text("Procedure", 10, 0)
		for _, s := range []string{
			fmt.Sprintf("1. Scan or photograph the QR codes (each starts with B$2B). There are %d unique parts; the same text is printed below each QR for hand-keying.", uniqueParts),
			"2. Save all decoded strings to parts.txt, one per line, in any order.",
			"3. Rebuild the archive:  bbqr decode -r < parts.txt > backup.7z",
			"4. Verify integrity:  sha256sum backup.7z  (compare to the SHA-256 above).",
			"5. Decrypt:  7z x backup.7z  (enter the 12-word passphrase, lowercase).",
			"6. In the extracted file, find the mnemonic= or xprv= line and import it into any compatible wallet.",
		} {
			cf.wrapped(s, 9, 8)
		}
		cf.gap(4)
		cf.text("Standards", 10, 0)
		cf.wrapped("BBQr (github.com/coinkite/BBQr); Coldcard backup format "+
			"(coldcard.com/docs/backup-files); BIP-39; BIP-32; 7-Zip (7-zip.org).", 9, 8)
	}
}
