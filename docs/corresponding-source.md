# Corresponding source for distributed binaries

[Documentation](README.md) · [License notices](../NOTICE) · [Published preview](release.md)

This note records the complete corresponding source for copyleft components that DroidVE packages as binaries. It is a source offer for redistribution. It is not a claim that every optional guest download has been rebuilt from these inputs.

DroidVE itself is GPL-3.0. See [LICENSE](../LICENSE).

## User-Mode Linux kernel and stub (GPL-2.0)

The combined Android package includes an ARM64 User-Mode Linux kernel and kernel stub extracted from the pinned DroidX v0.1-beta APK. Those two files are GPL version 2.

| Item | Value |
| --- | --- |
| Packaged binaries | `libdveuml_kernel.so`, `libdveuml_stub.so` |
| Kernel SHA-256 | `734817407102450903011a5cb46cd7fd09dade606f84fdf9ed2a1c23221debc2` |
| Stub SHA-256 | `699d7cefff7d2f82721323e47c6050433a93555fe45e52a76311901d490e714c` |
| Upstream APK | [droidx-beta.apk](https://github.com/ecooxai/droidx/releases/download/v0.1-beta/droidx-beta.apk) |
| Upstream APK SHA-256 | `9b3cfb68cec599f8064b5fc30386da57eaf063e183dbea3ee7e47fc516d9afc4` |
| Kernel version | Linux 7.2-rc4 (`VERSION = 7`, `PATCHLEVEL = 2`, `SUBLEVEL = 0`, `EXTRAVERSION = -rc4`) |
| Base tree | [zalexdev/linux-um-arm64 at `32e5e10b81d8882bdaf77b71e4106a941840c750`](https://github.com/zalexdev/linux-um-arm64/tree/32e5e10b81d8882bdaf77b71e4106a941840c750) |
| Base archive | [linux-um-arm64-32e5e10b81d8882bdaf77b71e4106a941840c750.tar.gz](https://github.com/zalexdev/linux-um-arm64/archive/32e5e10b81d8882bdaf77b71e4106a941840c750.tar.gz) |
| Patches and kernel directory | [ecooxai/droidx `kernel/` at `bc0e3cc6db913328006a3f4760c62a4f32731f27`](https://github.com/ecooxai/droidx/tree/bc0e3cc6db913328006a3f4760c62a4f32731f27/kernel) |
| Patch series | `kernel/patches/0001` … `0016`, applied in order |
| Configuration | [`ldroid.config`](uml-kernel/ldroid.config) and [`arm64.config`](uml-kernel/arm64.config), copied from that DroidX revision |
| License text | [GPL-2.0](../scripts/uml-lab/GPL-2.0.txt) |

DroidX documents the rebuild as: start from the pinned `linux-um-arm64` commit, apply `kernel/patches` in order, then configure with `kernel/ldroid.config` and `kernel/ARCH.config`. The ARM64 fragment used here is `arm64.config`. The same pins are written into the APK as `assets/licenses/uml/sources.json`.

The guest kernel reported on the Astra lab was `7.2.0-rc4-g5d51d8deb7e6-dirty`. That string identifies a lab boot. It does not replace the commit, patch and config pins above.

## Optional VM runtime (GPL and LGPL components)

A VM-enabled build can package Termux ARM64 binaries, including:

* `qemu-system-aarch64-headless` 1:11.1.4, from QEMU 11.1.4 (GPL-2.0)
* `libdw` 0.197, from elfutils 0.197 (GPL-3.0-or-later / LGPL-3.0-or-later files as marked upstream)

Corresponding source for those two packages:

| Component | Upstream source | Patches and recipe |
| --- | --- | --- |
| QEMU 11.1.4 | [qemu-11.1.4.tar.xz](https://download.qemu.org/qemu-11.1.4.tar.xz) | Termux recipe tree [termux-packages at `c9944c13f5ee3331ef6c4584c3e874d2b9e4ae3f`](https://github.com/termux/termux-packages/tree/c9944c13f5ee3331ef6c4584c3e874d2b9e4ae3f), recipe `packages/qemu-system-x86-64-headless`, patches listed in [`scripts/vm-sources.json`](../scripts/vm-sources.json) |
| elfutils 0.197 | [elfutils-0.197.tar.bz2](https://sourceware.org/elfutils/ftp/0.197/elfutils-0.197.tar.bz2) | Same Termux revision, recipe `packages/libelf`, patches listed in [`scripts/vm-sources.json`](../scripts/vm-sources.json) |

Package URLs and SHA-256 digests for the distributed `.deb` files are in [`scripts/vm-packages.lock`](../scripts/vm-packages.lock). Notices extracted from the upstream archives are in [`scripts/vm-notices/`](../scripts/vm-notices/). The verification procedure is in [VM testing](vm-testing.md#vm-package-inventory-and-release-review).

QEMU firmware blobs packaged beside the VM runtime keep their own upstream terms. Those firmware files are not the QEMU source offer.

## Pi-hole FTL (EUPL-1.2)

The worker embeds a patched Pi-hole FTL v6.9.1 executable for the Pi-hole guest. Corresponding source:

* Upstream: [Pi-hole FTL v6.9.1](https://github.com/pi-hole/FTL/tree/v6.9.1) and the [release source archive](https://codeload.github.com/pi-hole/FTL/tar.gz/refs/tags/v6.9.1)
* DroidVE patch: [`core/internal/runtime/pihole/loopback.patch`](../core/internal/runtime/pihole/loopback.patch)
* Build record: [`core/internal/runtime/pihole/README.md`](../core/internal/runtime/pihole/README.md), [`build.sh`](../core/internal/runtime/pihole/build.sh), [`packages.sha256`](../core/internal/runtime/pihole/packages.sha256)
* License: [`core/internal/runtime/pihole/LICENSE`](../core/internal/runtime/pihole/LICENSE)

The FTL binary is statically linked. The Alpine packages used for that lab build are listed with SHA-256 digests in `packages.sha256`. Review those packages' own licenses before redistribution.

## Other packaged engines

The headless Linux runtime is adapted from PocketLinux and PocketNT and is covered by this repository under GPL-3.0. The combined package also adapts iDroid v0.14.1 and PocketNT v0.3.1. Upstream license texts are packaged under `assets/licenses`. Guest firmware is downloaded separately.

## Downloadable appliance images

Gitea, llama.cpp and the Debian 13 base are distributed as separate release archives, not inside the APK. The controller downloads a missing archive from the pinned GitHub Release URL and accepts it only after the signed image-store digest matches. Rebuild and publication steps are in [Catalogue appliance images](appliance-images.md).

| Archive | Contents | Corresponding source |
| --- | --- | --- |
| `debian13-minimal-arm64.tar.gz` | Debian 13 (`trixie`) ARM64 minbase built by [`scripts/build_appliances.sh`](../scripts/build_appliances.sh) | Debian source packages for the installed `.deb` files. The builder records package names from the current `trixie` index. |
| `gitea-debian13-arm64.tar.gz` | Debian 13 base plus Gitea 1.23.6 | [Gitea 1.23.6](https://github.com/go-gitea/gitea/releases/tag/v1.23.6) (MIT) and the Debian packages installed into the image, including `git` |
| `llama-cpp-debian13-arm64.tar.gz` | Debian 13 base plus llama.cpp `b13810` and SmolLM2-135M-Instruct Q4_K_M | [llama.cpp b13810](https://github.com/ggml-org/llama.cpp/releases/tag/b13810) (MIT), [SmolLM2-135M-Instruct-GGUF](https://huggingface.co/bartowski/SmolLM2-135M-Instruct-GGUF) (Apache-2.0) and the Debian packages installed into the image |

These archives contain copyleft Debian binaries. Redistributing a release archive requires the corresponding Debian source for those binaries, or a written offer that satisfies the applicable GPL terms. The DroidVE appliance builder is the preferred rebuild recipe.

Zstandard in `runtime/setup/third_party` is used under the BSD-3-Clause option.
