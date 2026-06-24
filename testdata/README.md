# Test fixtures

## sample-backup.7z

A 702-byte vendored copy of the publicly-distributed Coldcard backup
sample, originally found at
[firmware/docs/backup.7z](https://github.com/Coldcard/firmware/blob/master/docs/backup.7z).

Provenance: Coinkite Inc., distributed alongside the upstream Coldcard
documentation as a worked example. License: public domain (no
restrictions in the upstream tree). Vendoring it makes this repo
self-testable with no external checkout.

The decryption passphrase (documented in
[backup-files.md](https://github.com/Coldcard/firmware/blob/master/docs/backup-files.md))
is:

    spice until comfort zoo divide album erode yard inmate change quantum skate

Used here ONLY as a known-shape `.7z` blob to exercise the
encode/self-test/decode round-trip in `cmd/bbqr-paperark/main_test.go`.
The contents are public; nothing in this repository attempts to decrypt
or interpret the blob.
