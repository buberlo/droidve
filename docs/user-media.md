# User-supplied media

[Documentation](README.md) · [Guest environments](guests.md)

Some guest systems cannot be redistributed. DroidVE stores an image the operator already has. It does not download those images from a vendor and it does not ship them in the APK.

## Kinds

| Kind | Used for |
| --- | --- |
| `windroid` | Windows 10 Mobile image |
| `droidmony` | HarmonyOS firmware |
| `fnpocket` | fnOS system package |
| `eka2l1` | Symbian firmware |
| `minivmac` | Classic Mac ROM or disk |
| `qemu` | A user-supplied QEMU disk or ISO |

## Import

Authenticated clients upload the file to `POST /api/v1/media` as multipart form data:

* `kind`
* `sha256` of the exact bytes
* `file`

The controller hashes the upload while writing it. A mismatch is rejected and nothing is kept. `GET /api/v1/media` lists stored records. The stored file is available only to an authenticated controller session. Deleting the record removes the local copy.

A matching digest proves the bytes. It does not grant a license to copy the image to anyone else.

## Device testing

The import path is covered by host tests. Copying a large firmware file through the Android app and then starting a guest from it still needs an Astra run.
