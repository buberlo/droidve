# DroidX User-Mode Linux configuration

These files are the ARM64 kernel configuration fragments used with the packaged DroidX UML kernel. They were copied from [ecooxai/droidx `kernel/` at `bc0e3cc6db913328006a3f4760c62a4f32731f27`](https://github.com/ecooxai/droidx/tree/bc0e3cc6db913328006a3f4760c62a4f32731f27/kernel).

* `ldroid.config` — guest feature fragment
* `arm64.config` — `CONFIG_PAGE_SIZE_4KB=y`

The corresponding kernel tree, patch series and license are listed in [Corresponding source](../corresponding-source.md).
