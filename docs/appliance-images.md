# Catalogue appliance images

[Documentation](README.md) · [Image Store](image-store.md) · [Corresponding source](corresponding-source.md) · [Published preview](release.md)

The Android package bundles only the pinned Debian 13 ARM64 base when the builder supplies `DROIDVE_SERVICE_BASE`. Gitea and llama.cpp archives stay out of the APK. A catalogue entry can declare a downloadable image. When that file is missing from the controller appliance directory, the controller downloads it from the pinned HTTPS release URL, checks the byte count and SHA-256, verifies the Ed25519 image-store signature when the file is in the signed catalog, and stores the archive in the normal appliance directory.

The current pins match the archives already published on [v0.1.1-mvp](https://github.com/buberlo/droidve/releases/tag/v0.1.1-mvp):

| File | Size | SHA-256 |
| --- | --- | --- |
| `debian13-minimal-arm64.tar.gz` | 32416061 | `d3d136bf4fe67aaa33d876c751dc1f56a062c555031970a1c222db76db19c1b2` |
| `gitea-debian13-arm64.tar.gz` | 117652487 | `f11e73f4f871d16c60819c1b0fe2f56fa99e3d9d9714d7019b5d3b1ee966edd3` |
| `llama-cpp-debian13-arm64.tar.gz` | 150001614 | `f15ede81df115bab212db4899a4d246346cd85babf6f558b718aa3054b5d067c` |

The signed catalog in `core/internal/controller/images.json` is the integrity root. The catalogue `download`, `sha256` and `size` fields must agree with that catalog. A later APK can point the same filenames at a newer release only after the archives are rebuilt, resigned and the catalog is updated.

## Install behavior

1. Store install asks the controller to create the guest.
2. If the controller image is absent, the dashboard shows download progress from `GET /api/v1/image-downloads`.
3. The controller resumes a partial transfer when the release host supports HTTP Range requests, retries a stalled or interrupted download, and keeps the incomplete file for the next attempt.
4. A checksum or signature failure deletes the download. The guest is not created.
5. If the device is offline or the release host is unreachable, the install stops with a message that asks the user to connect and retry.
6. After verification, the worker fetches the archive from the controller as before and caches it under the worker image cache.

Any catalogue entry can use the same path by setting `image.url` to a `controller://` archive, `image.local` to the filename, `image.download` to an HTTPS URL, and `image.sha256` plus `image.size` to the pinned digest. Custom images without a download URL still require a local file.

## Reproduce and publish the archives

Build on Linux with network access to Debian, Gitea, llama.cpp and Hugging Face:

```bash
./scripts/build_appliances.sh --arch arm64 --target all
./scripts/publish_appliances.sh --dir .droidve-work/appliances --tag v0.1.1-mvp
```

`publish_appliances.sh --build` runs the appliance builder first. The script checks each archive against the signed image store, writes `SHA256SUMS-appliances.txt` and prints `gh release upload` commands. It does not upload anything. Rebuilds are not guaranteed to be bit-identical, because Debian package indexes move. If a rebuild produces a different digest, resign the image store, update the catalogue pins and publish the new files together. Do not change a published digest in place.

The published `v0.9.11-rc.1` APK does not contain this download path. A new APK built from this change is required before a fresh install can fetch Gitea or llama.cpp.
