# Coldcard firmware patch (required for paper-backup RESTORE)

## Why this patch is required

`bbqr-paperark` **only handles the export side**: it takes a `.7z`
encrypted backup that the Coldcard already produces and re-encodes it as
a printable BBQr PDF. The export side requires NO firmware change at all
- the Coldcard's existing "Backup System" menu produces the input file.

To **restore** a paper backup on a Coldcard Q (the model with the QR
scanner camera), the firmware needs a small (~24 line) addition:

- The Q's BBQr scanner already reassembles multi-part QR scans into a
  contiguous binary blob in PSRAM. [OK] (no change needed)
- But the post-scan dispatcher in `shared/decoders.py` currently rejects
  BBQr `file_type='B'` (Binary) payloads with `"Sorry, Binary not
  useful."` because there is no use-case for a binary blob today.
- This patch adds an `elif ty == 'B':` arm that detects the 7z magic
  header (`37 7A BC AF 27 1C`) at the start of the blob and routes it
  into the existing `restore_complete()` flow, which already accepts
  an in-memory PSRAM blob (the same path used for USB restore).
- A matching `elif what == 'paper_backup':` arm is added to
  `shared/ux_q1.py::QRScannerInteraction.scan_anything` so the user is
  prompted for the 12-word backup passphrase using the existing UX.
- A full `.7z` is a master-seed artifact, so the restore target is
  chosen from device state: master seed when the device is blank (the
  real recovery case), temporary/ephemeral seed otherwise. This uses
  `not pa.is_secret_blank()` - the same rule as the firmware's own
  `restore_backup_dev()` - rather than the scanner menu's `tmp` flag,
  which is hardcoded `True` on a running (seeded) device and would
  dead-end at `"Cannot use master seed as temporary"`.

The patch is independent of the host tool's language: `bbqr-paperark`
produces the same BBQr stream (encoding `2` Base32, `file_type='B'`) the
firmware recognizes here.

## What the patch does NOT change

- **No bootloader change.** All the work is in MicroPython.
- **No cryptographic change.** The `.7z` AES-256-CBC encryption and
  the 12-word BIP-39 passphrase remain exactly as they are today.
- **No protocol change.** The BBQr standard is used unmodified, with
  encoding `2` (Base32) and `file_type='B'` (Binary).
- **No new menu entry.** Auto-dispatched via the existing main "Scan
  QR" shortcut on the Q.
- **Hobbled-mode handling stays conservative.** `paper_backup` is
  intentionally NOT in the seed-revealing whitelist, so a paper-backup
  restore is blocked in hobbled mode by default - same posture as
  `xprv` and `words` imports.

## Footprint

| File                 | Lines added |
|----------------------|-------------|
| `shared/decoders.py` |     +10     |
| `shared/ux_q1.py`    |     +14     |
| **Total**            |   **+24**   |

## How to apply

This patch was generated against
[Coldcard/firmware](https://github.com/Coldcard/firmware) `master` at
commit `ca06dfd2` (release `2026-03-05T2052-v5.5.0` plus minor unreleased
fixes). To apply on top of that or a near-equivalent revision:

```bash
cd /path/to/firmware
git checkout master
git checkout -b feature/paper-bbqr-backup-import
git am /path/to/bbqr-paperark/coldcard-firmware/0001-recognize-paper-backup-bbqr-blob.patch
```

After applying, the standard build commands work unchanged:

```bash
cd stm32 && make -f Q1-Makefile repro
```

Or for development:

```bash
cd stm32 && make setup && make firmware-signed.dfu
ckcc upgrade firmware-signed.dfu
```

## Test plan

The patch is exercised end-to-end by:

1. `bbqr-paperark encode <input.7z>` producing a `.pdf`.
2. Print and physically scan with a Q running the patched firmware.
3. The Q recognises the 7z magic, routes to `restore_complete()`, and
   prompts for the 12-word passphrase.
4. Standard restore flow -> reboot.

Or in simulator (no scanner needed): synthesise the BBQr stream from a
known `.7z`, inject through `shared/scanner.py`'s simulator path,
verify restore completes.

## Provenance

This patch is the import-side counterpart to the `bbqr-paperark` export
CLI. It inherits the Coldcard's existing backup security model unchanged
(same `.7z` AES-256-CBC encryption and 12-word BIP-39 passphrase).
