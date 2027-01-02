# Image Store

Open **Host → Image Store** in DroidVE on Android or in the authenticated browser. The host checks the catalog signatures and reads local files. Filter by type or filename, open a row for its SHA-256 and Ed25519 signature, or select a verified ISO to populate New Guest. **Verify all** repeats the scan. Status reflects the scan time.

The store covers immutable distribution images. Live guest disks, installed Apple environments, snapshots, user files and Android system partitions are outside the catalog. An installation medium is a separate artifact from the resulting guest. A verified signature records approval by the local store signer. It does not certify the publisher, grant Android Verified Boot trust or enable KVM.

The controller checks signed ISO filenames at upload and before VM launch. Custom ISOs remain usable and appear as unsigned. Service archives and firmware are checked during a store scan. They are not continuously monitored. The signed catalog and public key ship in the APK. The signing seed stays on the signing workstation in ~/.config/droidve/store.seed with mode 0600. Keep a private backup. Anyone with this file can issue new store signatures.

When a catalogue service archive is missing locally, the controller downloads it from the pinned release URL and accepts the file only if the size, SHA-256 and Ed25519 signature match this catalog. See [Catalogue appliance images](appliance-images.md).

## Updating the catalog

Run commands in core. For a new signing identity only, use `go run ./cmd/imagestore -init` and independently confirm the printed public key before pinning it in internal/controller/images.pub. The command refuses to overwrite an existing key. Reuse the current key for regular updates.

Provide the complete approved set using arguments of the form `ISO/name.iso=path`, `Service/name.tar.gz=path` and `Firmware/name.fd=path`. The signer emits JSON on stdout. Review the result in a temporary file before replacing internal/controller/images.json. Verify source checksums against trusted release information before signing. Run `go test ./...` and rebuild the controller and APK. Changes to release files or signing identity need a new build.

The signed message contains five newline-terminated fields in order. These are the literal string `DroidVE Image Store v1`, kind, basename, decimal byte count and lowercase hexadecimal SHA-256. Signature bytes use standard base64. The authenticated POST endpoint `/api/v1/vms/store/verify` returns the public key and scan results.

## NP05J test

All 44 catalog files verified on the tablet, including five optical images, three service archives and 36 firmware files. The optical images are Debian ARM64, three Alpine architectures and the DroidVE test programs disc. No Windows installer was present. A controller test on Android rejected an altered file under a signed ISO name. Metadata and key mismatch tests passed. The protected Microdroid module completed two boots with identical snapshot digests. The separate 72-hour sampler was stopped by request after 72 samples.
