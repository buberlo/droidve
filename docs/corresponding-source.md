# Corresponding source for distributed binaries

[Documentation](README.md) · [License notices](../NOTICE) · [DroidX](droidx.md)

This note accompanies DroidVE binaries, including the published
[v0.9.11-rc.1](https://github.com/buberlo/droidve/releases/tag/v0.9.11-rc.1)
APK. It lists the complete corresponding source for GPL and EUPL components
that the combined Android package ships. It is not a completed production
distribution review.

## DroidVE itself

DroidVE is GPL-3.0. The preferred form for modification is this repository.
Release builds record the source revision in the GitHub Release notes.

## User-Mode Linux kernel and stub (GPL-2.0)

The combined APK packages `libdveuml_kernel.so` and `libdveuml_stub.so` from
the DroidX v0.1-beta APK. DroidVE does not rebuild those binaries.

| Item | Value |
| --- | --- |
| Upstream kernel tree | [zalexdev/linux-um-arm64 `32e5e10b81d8882bdaf77b71e4106a941840c750`](https://github.com/zalexdev/linux-um-arm64/tree/32e5e10b81d8882bdaf77b71e4106a941840c750) |
| Kernel archive | https://github.com/zalexdev/linux-um-arm64/archive/32e5e10b81d8882bdaf77b71e4106a941840c750.tar.gz |
| DroidX patches, config and build script | [`third_party/droidx-uml-kernel/`](../third_party/droidx-uml-kernel/) |
| Upstream DroidX kernel directory | [ecooxai/droidx `bc0e3cc6db913328006a3f4760c62a4f32731f27` `kernel/`](https://github.com/ecooxai/droidx/tree/bc0e3cc6db913328006a3f4760c62a4f32731f27/kernel) |
| Packaged kernel SHA-256 | `734817407102450903011a5cb46cd7fd09dade606f84fdf9ed2a1c23221debc2` |
| Packaged stub SHA-256 | `699d7cefff7d2f82721323e47c6050433a93555fe45e52a76311901d490e714c` |

Apply the patches in filename order to the pinned linux-um-arm64 tree, then
configure with `ldroid.config` and `arm64.config`. The DroidX build script is
`scripts/build-kernel.sh`. The APK also contains `assets/licenses/uml/GPL-2.0.txt`
and `assets/licenses/uml/sources.json`.

## Pi-hole FTL (EUPL-1.2)

The worker embeds a patched Pi-hole FTL v6.9.1 ARM64 executable.

* Upstream source: [Pi-hole FTL v6.9.1](https://github.com/pi-hole/FTL/tree/v6.9.1)
* Source archive: https://codeload.github.com/pi-hole/FTL/tar.gz/refs/tags/v6.9.1
* Source archive SHA-256: `7698705feac1eb69f25ed69f374cfe5e84428bd13bfd0c2e8da262c87835d3bd`
* DroidVE patch, build script and license: [`core/internal/runtime/pihole/`](../core/internal/runtime/pihole/)
* Packaged executable SHA-256: `df15773334a4d913cbbc4431f175c920b88465b8248ce3565bead15c88b16eaa`

The FTL tree includes its vendored components. See the Pi-hole README for the
Alpine package pins used by the recorded build.

## Optional Android VM runtime

VM-enabled APKs, including v0.9.11-rc.1, ship QEMU, elfutils and other Termux
or Debian packages. The packaged inventory is `assets/licenses/vm/components.json`.
The repository copies are [`scripts/vm-components.json`](../scripts/vm-components.json)
and [`scripts/vm-sources.json`](../scripts/vm-sources.json).

GPL corresponding source for the two packages whose notices were missing from
the binary debs:

| Component | Upstream source | Patches and recipe |
| --- | --- | --- |
| QEMU 11.1.4 (`qemu-system-aarch64-headless`) | https://download.qemu.org/qemu-11.1.4.tar.xz | Termux recipes at [`termux-packages` `c9944c13f5ee3331ef6c4584c3e874d2b9e4ae3f`](https://github.com/termux/termux-packages/tree/c9944c13f5ee3331ef6c4584c3e874d2b9e4ae3f), recipe `packages/qemu-system-x86-64-headless` |
| elfutils 0.197 (`libdw`, `libelf`) | https://sourceware.org/elfutils/ftp/0.197/elfutils-0.197.tar.bz2 | Same Termux revision, recipe `packages/libelf` |

Other packaged VM libraries keep their own licenses. Their package URLs and
SHA-256 digests are in the VM inventory. Termux package recipes for that set
are in the pinned `termux-packages` revision above. Firmware files from EDK2
and related packages are listed with their Debian package URLs in the same
inventory.

Reproduce the source-notice check with the commands in
[VM testing](vm-testing.md#vm-package-inventory-and-release-review).

## Other bundled components

* PocketLinux, PocketNT and iDroid derivatives are GPL-3.0. Their notices are
  packaged under `assets/licenses`.
* Home Assistant's cryptography wheel is Apache-2.0 OR BSD-3-Clause. See
  [`core/internal/runtime/homeassistant/README.md`](../core/internal/runtime/homeassistant/README.md).
* zstd is used under the BSD-3-Clause option.
