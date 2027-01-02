# Published preview

[Project overview](../README.md) · [Installation](install.md) · [Corresponding source](corresponding-source.md)

The latest GitHub Release is **[v0.9.11-rc.1](https://github.com/buberlo/droidve/releases/tag/v0.9.11-rc.1)** (prerelease). Download **DroidVE.apk** and **SHA256SUMS.txt** from that page.

| Field | Published preview |
| --- | --- |
| Tag | `v0.9.11-rc.1` |
| Package | `de.droidve.app` |
| Version name | `0.9.11-rc.1` |
| Version code | `10` |
| APK SHA-256 | `fa3c0837c8f49daf124b2a69b4b1832f98e538b75559d7a99e37fcc868756039` |
| Source revision | `5005d1f3e86e039839c0d4f00da1e2252622745b` |

Verify the download before installing:

```bash
sha256sum -c SHA256SUMS.txt
```

On macOS, `shasum -a 256 -c SHA256SUMS.txt` is the equivalent check.

This exact `v0.9.11-rc.1` APK has been checked locally for package identity, signing, alignment and packaged components. On 2 January 2027 it was installed fresh and tested on the reference REDMAGIC Astra; see [evidence 361](v1-current.md#361--published-rc1-fresh-installation-and-catalogue-run-2-january-2027). Earlier Astra results in this repository come from development builds, including the debug-signed `0.9.11-dev` package with version code 9.

The repository default manifest and controller version string remain `0.9.11-dev` with version code 9. A local source build without `DROIDVE_VERSION` and `DROIDVE_VERSION_CODE` therefore does not reproduce the published preview identity.

The published APK uses a dedicated release certificate. It cannot update the debug-signed v0.1.1-mvp APK or the earlier Astra development build in place. Do not uninstall an existing server or clear its data to get past a signature error.

The 1.0 release remains on hold. See the [release checklist](operations.md#release-checklist) and [device log](v1-current.md).

The combined package includes the GPLv2 User-Mode Linux kernel used by DroidX. Corresponding source pins are in [Corresponding source](corresponding-source.md) and [NOTICE](../NOTICE).
