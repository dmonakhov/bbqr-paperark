// Command bbqr-paperark turns a Coldcard .7z encrypted backup into a
// deterministic, print-ready PDF of BBQr QR codes (and back, for a recovery
// sanity check). The .7z is treated as opaque bytes; this tool never decrypts.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	bbqr "github.com/dmonakhov/bbqr-go"
	"github.com/dmonakhov/bbqr-paperark/internal/backup"
	"github.com/dmonakhov/bbqr-paperark/internal/layout"
	"github.com/dmonakhov/bbqr-paperark/internal/qr"
)

// stringSlice collects a repeatable string flag.
type stringSlice []string

func (s *stringSlice) String() string { return strings.Join(*s, "; ") }
func (s *stringSlice) Set(v string) error {
	*s = append(*s, v)
	return nil
}

const toolVersion = "0.0.1-dev"

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "encode":
		os.Exit(cmdEncode(os.Args[2:]))
	case "decode":
		os.Exit(cmdDecode(os.Args[2:]))
	case "version", "--version", "-v":
		fmt.Println("bbqr-paperark " + toolVersion)
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", os.Args[1])
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `bbqr-paperark - Coldcard .7z backup <-> printable BBQr PDF

usage:
  bbqr-paperark encode BACKUP.7z [flags]   # write a print-ready PDF + sidecar
  bbqr-paperark decode PARTS.txt [flags]   # rebuild the .7z from a sidecar
  bbqr-paperark version

run "bbqr-paperark encode -h" or "decode -h" for flags.
`)
}

func cmdEncode(args []string) int {
	fs := flag.NewFlagSet("encode", flag.ExitOnError)
	out := fs.String("o", "", "output PDF path (default BACKUP.paperark.pdf)")
	enc := fs.String("encoding", "2", "BBQr body encoding: 2 (Base32) or H (Hex)")
	maxVer := fs.Int("max-version", 25, "max QR version 1..40")
	minSplit := fs.Int("min-split", 1, "force at least this many QR parts")
	page := fs.String("page", "Letter", "page size: Letter or A4")
	cols := fs.Int("cols", 3, "QR columns per page")
	moduleMM := fs.Float64("module-mm", 0.6, "QR module size in mm")
	textFallback := fs.Bool("text-fallback", true, "print the part string under each QR")
	fillLast := fs.Bool("fill-last-page", true, "fill the last page with extra copies of existing parts")
	noMagic := fs.Bool("no-magic-check", false, "allow non-7z input (DANGEROUS)")
	sidecar := fs.Bool("sidecar", true, "also write BACKUP.bbqr.txt ground truth")
	noSelfTest := fs.Bool("no-self-test", false, "skip the decode-back verification of the rendered QR codes")
	restoreDesc := fs.String("restore-desc", "medium", "cover restore detail: none|min|medium|full")
	noteLines := fs.Int("note-lines", 6, "blank ruled handwriting lines on the cover")
	nrCopies := fs.Int("nr-copies", 2, "print each part N times (shuffled) for redundancy")
	var notes stringSlice
	fs.Var(&notes, "note", "printed note on the cover (repeatable)")
	pos := parseInterspersed(fs, args)

	if len(pos) != 1 {
		fmt.Fprintln(os.Stderr, "encode: need exactly one input .7z file")
		return 2
	}
	inPath := pos[0]
	blob, err := os.ReadFile(inPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "encode: %v\n", err)
		return 1
	}
	if !*noMagic && !backup.LooksLike7z(blob) {
		fmt.Fprintln(os.Stderr,
			"encode: input does not start with the 7z magic bytes (37 7A BC AF 27 1C).\n"+
				"Coldcard backups are 7z-encrypted by design; encoding plaintext to paper\n"+
				"would expose your seed. Use --no-magic-check only if you understand this.")
		return 2
	}
	if len(*enc) != 1 {
		fmt.Fprintln(os.Stderr, "encode: --encoding must be a single char (2 or H)")
		return 2
	}
	switch *restoreDesc {
	case "none", "min", "medium", "full":
	default:
		fmt.Fprintln(os.Stderr, "encode: --restore-desc must be none|min|medium|full")
		return 2
	}
	if *nrCopies < 1 {
		fmt.Fprintln(os.Stderr, "encode: --nr-copies must be >= 1")
		return 2
	}

	// Cap the QR version to what actually fits one column at the chosen page
	// geometry. BBQr otherwise favors the highest version (fewest QRs), which
	// can be wider than a column at the default 3 cols / 0.6 mm.
	geom := layout.Options{Page: *page, Cols: *cols, ModuleMM: *moduleMM}
	fitVer := layout.MaxFitVersion(geom)
	if fitVer < 1 {
		fmt.Fprintf(os.Stderr, "encode: columns too narrow for any QR at --cols %d --module-mm %g; lower --cols or --module-mm\n", *cols, *moduleMM)
		return 2
	}
	effMax := *maxVer
	if fitVer < effMax {
		effMax = fitVer
		fmt.Fprintf(os.Stderr, "note: capping QR version to v%d to fit %d columns at %g mm\n", effMax, *cols, *moduleMM)
	}

	res, err := bbqr.Split(blob, bbqr.TypeBinary, (*enc)[0], bbqr.SplitOpts{
		MaxVersion: effMax,
		MinSplit:   *minSplit,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "encode: split: %v\n", err)
		return 1
	}

	// Decode-back self-test: render each QR matrix to an image, decode it with a
	// pure-Go reader, rejoin, and require byte-exact == input before writing
	// anything. Catches an encoder/QR-library regression at the source.
	if !*noSelfTest {
		if err := selfTest(blob, res); err != nil {
			fmt.Fprintf(os.Stderr, "encode: %v\n", err)
			return 1
		}
		fmt.Fprintf(os.Stderr, "self-test: PASS (%d/%d parts decode and rejoin to the original)\n",
			len(res.Parts), len(res.Parts))
	}

	shaHex := backup.Sha256Hex(blob)
	fpr := backup.Fingerprint(shaHex)

	// Build the render list: unique parts first, then nr-copies-1 extra full
	// sets shuffled together (seeded from the blob hash for determinism) so a
	// damaged paper region does not take out all copies of the same part.
	renderParts := res.Parts
	if *nrCopies > 1 {
		extras := make([]string, 0, len(res.Parts)*(*nrCopies-1))
		for c := 1; c < *nrCopies; c++ {
			extras = append(extras, res.Parts...)
		}
		rng := rand.New(rand.NewSource(shuffleSeed(shaHex)))
		rng.Shuffle(len(extras), func(i, j int) { extras[i], extras[j] = extras[j], extras[i] })
		renderParts = append(append([]string{}, res.Parts...), extras...)
	}

	pdfBytes, err := layout.Render(renderParts, res.Version, layout.Options{
		Page:         *page,
		Cols:         *cols,
		ModuleMM:     *moduleMM,
		Fingerprint:  fpr,
		TextFallback: *textFallback,
		SHA256Hex:    shaHex,
		RestoreDesc:  *restoreDesc,
		Notes:        notes,
		NoteLines:    *noteLines,
		NumCopies:    *nrCopies,
		FillLastPage: *fillLast,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "encode: render: %v\n", err)
		return 1
	}

	pdfPath := *out
	if pdfPath == "" {
		pdfPath = stem(inPath) + ".paperark.pdf"
	}
	if err := os.WriteFile(pdfPath, pdfBytes, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "encode: write pdf: %v\n", err)
		return 1
	}

	txtPath := ""
	if *sidecar {
		txtPath = strings.TrimSuffix(pdfPath, ".pdf") + ".bbqr.txt"
		f, err := os.Create(txtPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "encode: write sidecar: %v\n", err)
			return 1
		}
		err = backup.WriteSidecar(f, res.Parts, res.Version, res.Encoding, res.FileType, shaHex)
		cerr := f.Close()
		if err != nil || cerr != nil {
			fmt.Fprintf(os.Stderr, "encode: write sidecar: %v %v\n", err, cerr)
			return 1
		}
	}

	if *nrCopies > 1 {
		fmt.Printf("Encoded %d bytes -> %d BBQr parts x%d copies = %d cells (QR v%d, encoding %c)\n",
			len(blob), len(res.Parts), *nrCopies, len(renderParts), res.Version, res.Encoding)
	} else {
		fmt.Printf("Encoded %d bytes -> %d BBQr parts (QR v%d, encoding %c)\n",
			len(blob), len(res.Parts), res.Version, res.Encoding)
	}
	fmt.Printf("Fingerprint: [%s]   SHA-256: %s\n", fpr, shaHex)
	fmt.Printf("Wrote: %s\n", pdfPath)
	if txtPath != "" {
		fmt.Printf("Wrote: %s\n", txtPath)
	}
	return 0
}

func cmdDecode(args []string) int {
	fs := flag.NewFlagSet("decode", flag.ExitOnError)
	out := fs.String("o", "", "output .7z path (default PARTS.7z)")
	pos := parseInterspersed(fs, args)

	if len(pos) != 1 {
		fmt.Fprintln(os.Stderr, "decode: need exactly one input sidecar/parts file")
		return 2
	}
	inPath := pos[0]
	f, err := os.Open(inPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "decode: %v\n", err)
		return 1
	}
	parts, err := backup.ReadSidecar(f)
	f.Close()
	if err != nil {
		fmt.Fprintf(os.Stderr, "decode: %v\n", err)
		return 1
	}
	if len(parts) == 0 {
		fmt.Fprintln(os.Stderr, "decode: no BBQr parts found in input")
		return 2
	}

	ft, data, err := bbqr.Join(parts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "decode: join: %v\n", err)
		return 1
	}
	if ft != bbqr.TypeBinary {
		fmt.Fprintf(os.Stderr, "decode: warning: BBQr file type %q (expected 'B')\n", string(ft))
	}

	outPath := *out
	if outPath == "" {
		outPath = stem(inPath) + ".7z"
	}
	if err := os.WriteFile(outPath, data, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "decode: %v\n", err)
		return 1
	}
	if !backup.LooksLike7z(data) {
		fmt.Fprintln(os.Stderr, "decode: warning: reassembled blob lacks 7z magic; "+
			"stream may be corrupt or not a paper backup")
	}
	fmt.Printf("Decoded %d parts -> %d bytes (%s)\n", len(parts), len(data), outPath)
	return 0
}

// selfTest re-decodes every unique part's QR matrix with a pure-Go reader and
// asserts the parts rejoin to the original blob. It uses clean rendered images,
// so any decode failure points to an encoder/QR-library problem, not print loss.
func selfTest(blob []byte, res bbqr.Result) error {
	const (
		quiet = 4 // quiet-zone modules around the test raster
		px    = 8 // pixels per module
	)
	decoded := make([]string, 0, len(res.Parts))
	for i, part := range res.Parts {
		m, err := qr.Encode(part, res.Version)
		if err != nil {
			return fmt.Errorf("self-test: encode part %d: %w", i, err)
		}
		got, err := qr.DecodeImage(qr.RenderImage(m, quiet, px))
		if err != nil {
			return fmt.Errorf("self-test: part %d (v%d) did not decode: %w", i, res.Version, err)
		}
		if got != part {
			return fmt.Errorf("self-test: part %d decoded to different text", i)
		}
		decoded = append(decoded, got)
	}
	ft, data, err := bbqr.Join(decoded)
	if err != nil {
		return fmt.Errorf("self-test: rejoin: %w", err)
	}
	if ft != res.FileType || !bytes.Equal(data, blob) {
		return fmt.Errorf("self-test: reconstructed blob does not match input")
	}
	return nil
}

// stem returns the path with its final extension removed.
func stem(p string) string {
	return strings.TrimSuffix(p, filepath.Ext(p))
}

// shuffleSeed derives a deterministic int64 seed from the blob's SHA-256 hex so
// the nr-copies shuffle is reproducible for a given backup.
func shuffleSeed(shaHex string) int64 {
	if len(shaHex) >= 16 {
		if u, err := strconv.ParseUint(shaHex[:16], 16, 64); err == nil {
			return int64(u)
		}
	}
	return 1
}

// parseInterspersed parses flags that may appear before or after positional
// arguments (Go's flag package otherwise stops at the first positional). It
// peels positionals one at a time, re-parsing the remainder, and returns the
// collected positional args.
func parseInterspersed(fs *flag.FlagSet, args []string) []string {
	var positional []string
	rest := args
	for {
		if err := fs.Parse(rest); err != nil {
			return positional
		}
		if fs.NArg() == 0 {
			break
		}
		positional = append(positional, fs.Arg(0))
		rest = fs.Args()[1:]
	}
	return positional
}
