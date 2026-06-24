# WHY ?
Coldcard Q is a perfect airgap secret storage device, thanks to [SeedVault](https://coldcard.com/docs/temporary-seeds/#seed-vault)
[Secure notes/Passwords](https://coldcard.com/docs/secure_notes/) features.
It is much safer than standard phone password storage apps, which makes it perfect
for storing important but rarely accessed secrets like
- Inheritance instructions
- Disaster recovery codes for accounts recovery (email, cloud account, etc)

The only disadvantage of airgap secret storage is that user themselfs is responsible
for backup maintenance. Standard practice of engraving master seed on a steel plate
no longer works because CC state is more complicate than just master seed, so
[full backup](https://github.com/Coldcard/firmware/blob/master/docs/backup-files.md)
is required. Currently the only native backup medium available for Coldcard is microSD
cards. Even high quality SLC card has lifeexpectancy up to 10years, which may be not
enouth. That is why I created bbqr-paperark, which allow to use paper as an
archive medium. Paper gives use at 30+ years of storage guarantee and allow to
implement [the 3-2-1 backup strategy](https://www.backblaze.com/blog/the-3-2-1-backup-strategy/)
with two medium types, SDCard + paper backup.

# bbqr-paperark

Turn a Coldcard `.7z` encrypted backup into a deterministic, print-ready **PDF**
of [BBQr](https://github.com/coinkite/BBQr) QR codes - and back, for a recovery
sanity check. A single static Go binary: no Python, no browser, no interpreter
on your air-gapped laptop.

The printed QR codes are standard BBQr, so the primary recovery path is to scan
them straight into a Coldcard Q. The `.7z` is treated as opaque bytes - this
tool never decrypts or inspects the backup.

It builds on the [`bbqr-go`](https://github.com/dmonakhov/bbqr-go) BBQr library
and reuses the deterministic PDF writer from
[paperark](https://github.com/dmonakhov/paperark).

## Install

```
go install github.com/dmonakhov/bbqr-paperark/cmd/bbqr-paperark@latest
```

Or from a checkout: `make build` (binary at `./bbqr-paperark`).

## Usage

```
# Encode a backup to a printable PDF (+ a .bbqr.txt ground-truth sidecar)
bbqr-paperark encode backup.7z

# Rebuild the .7z from a sidecar (or any file of BBQr part lines), to verify
bbqr-paperark decode backup.paperark.bbqr.txt -o restored.7z
```

Encode flags: `-o`, `--encoding {2|H}`, `--max-version`, `--min-split`,
`--page {Letter|A4}`, `--cols` (default 3), `--module-mm` (default 0.6),
`--text-fallback`, `--restore-desc {none|min|medium|full}`, `--note`
(repeatable), `--note-lines`, `--nr-copies`, `--fill-last-page`,
`--no-self-test`, `--no-magic-check`, `--sidecar`.

The cover page prints restore instructions at the chosen tier (`medium` by
default; `full` is self-contained for an archivist with no Coldcard), any
`--note` text, and `--note-lines` blank ruled handwriting lines (6 by default).
QR codes then flow onto the remaining space on the cover page, so it is not left
half-empty. `--nr-copies N` prints each part N times
(extra copies shuffled, seeded from the blob hash so output stays deterministic)
so a damaged paper region does not wipe out every copy of a part.

`--fill-last-page` (on by default) tops up the otherwise half-empty last page
with extra copies of existing parts, cycled evenly across the set, for free
damage tolerance. It never adds a page.

The QR version is chosen automatically to fit a column at the current page size,
columns, and module size: `--max-version` is an upper bound, and the tool caps
below it as needed (it prints a note when it does). At the default 3 columns /
0.6 mm that ceiling is v20.

## Example

A worked example lives in [`examples/`](examples/):

- `backup.7z` - a real Coldcard (Testnet) backup
- `backup.paperark.pdf` - the printable BBQr sheet produced by `encode`
- `backup.paperark.bbqr.txt` - the ground-truth sidecar (one BBQr part per line)

Its 12-word backup password is:

    pitch sheriff father soap satoshi hazard coil inch cook lumber funny rifle

This is a throwaway Testnet seed published only as an example - never send real
funds to it.

## Properties

- **Decode-back self-test**: before writing anything, the encoder renders each
  QR matrix to an image, decodes it with a pure-Go reader, rejoins the parts,
  and aborts unless the result is byte-exact equal to the input. No external
  tools needed; `--no-self-test` to skip.
- **Deterministic**: same `.7z` in -> byte-identical PDF out. The input is
  already encrypted upstream, so the pipeline has no randomness.
- **Self-contained recovery**: each page prints the parts as scannable QR plus
  (optionally) the raw part text under each code for hand-keying.
- **7z guard**: refuses input lacking the 7z magic unless `--no-magic-check`,
  so you cannot accidentally print a plaintext seed.

## Status

Working: `encode` (cover + grid PDF + sidecar) and `decode` (sidecar
round-trip), encodings `2` (Base32, default) and `H` (Hex), restore-instruction
tiers, printed notes + ruled lines, `--nr-copies` redundancy, automatic QR
version fit, and an in-binary decode-back self-test gate. Validated end-to-end
through a real raster + QR-scan pipeline (`pdftoppm` + `zbarimg`): rendered codes
decode byte-exact and rejoin to the original `.7z`, including duplicate-laden
`--nr-copies` sets. CI builds and tests on every push; an integration test drives
the full encode/decode round-trip on a vendored sample backup.

## Restore (firmware)

Restoring a paper backup on a Coldcard Q needs a small (~24 line) firmware
addition so the device recognizes the scanned BBQr `B` (Binary) 7z blob and
routes it into the existing restore flow. That patch and its rationale live in
[`coldcard-firmware/`](coldcard-firmware/). The export side (this tool) needs no
firmware change.

## License

MIT. See `LICENSE`. `bbqr-go` (the split/join library) is public domain.
