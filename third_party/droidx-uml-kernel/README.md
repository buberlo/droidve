# DroidX User-Mode Linux kernel sources

This directory holds the DroidX kernel configuration, patches and build script
that correspond to the ARM64 User-Mode Linux kernel and stub packaged in
DroidVE.

The binaries themselves are copied unchanged from the DroidX v0.1-beta APK:

* DroidX APK: https://github.com/ecooxai/droidx/releases/download/v0.1-beta/droidx-beta.apk
* APK SHA-256: `9b3cfb68cec599f8064b5fc30386da57eaf063e183dbea3ee7e47fc516d9afc4`
* Kernel SHA-256: `734817407102450903011a5cb46cd7fd09dade606f84fdf9ed2a1c23221debc2`
* Stub SHA-256: `699d7cefff7d2f82721323e47c6050433a93555fe45e52a76311901d490e714c`

## Corresponding source

The kernel is GPL-2.0. The complete corresponding source is:

1. [linux-um-arm64](https://github.com/zalexdev/linux-um-arm64) at commit
   `32e5e10b81d8882bdaf77b71e4106a941840c750`
   ([archive](https://github.com/zalexdev/linux-um-arm64/archive/32e5e10b81d8882bdaf77b71e4106a941840c750.tar.gz)).
   That tree is Linux 7.2-rc4 plus the ARM64 UML port.
2. The 16 patches in [`patches/`](patches/), applied in filename order. These
   files are copied from DroidX commit
   `bc0e3cc6db913328006a3f4760c62a4f32731f27`.
3. Kernel configuration fragments [`ldroid.config`](ldroid.config) and
   [`arm64.config`](arm64.config) from the same DroidX commit.
4. The compilation script [`build-kernel.sh`](build-kernel.sh) from the same
   DroidX commit.

DroidX documents that `scripts/build-kernel.sh` still expects an Android NDK
and some paths from the sister project droidbox. The files here are the kernel
corresponding source and build recipe. They are not a claim that a one-command
rebuild of the packaged binaries has been reproduced in this repository.

See [COPYING / GPL-2.0](GPL-2.0.txt) and [docs/corresponding-source.md](../../docs/corresponding-source.md).
