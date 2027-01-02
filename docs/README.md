# DroidVE documentation

[Project overview](../README.md) · Published preview [0.9.11-rc.1](release.md) · Evidence through 1 January 2027

[Visual guide to features, architecture and deployment](diagrams/README.md)

## Start here

| I want to… | Read |
| --- | --- |
| Download the published APK | [v0.9.11-rc.1 release](release.md) |
| Turn an Android device into a server and sign in from a browser | [Installation and first connection](install.md) |
| Use the inventory, widgets, services and updates | [Operating the server](operations.md) |
| Choose an app or check its test coverage | [All 26 applications and DroidX](catalogue.md) |
| Set up a temporary connection to my home network | [WireGuard, personal relay and browser routing](remote-access.md) |
| Restore a service, migrate a server or recover after loss | [Backup and recovery](server-recovery.md) |
| Pick a desktop, compatibility runtime or ISO workflow | [Guest environments](guests.md) |
| Install Arch Linux ARM, use Aurora or try Wine | [DroidX](droidx.md) |
| Find corresponding source for packaged kernel or VM binaries | [Corresponding source](corresponding-source.md) |
| Check an image or understand catalogue signatures | [Image Store](image-store.md) |
| Import firmware or an OS image you already have | [User-supplied media](user-media.md) |
| See which remaining guest sessions are still gated | [Remaining guest sessions](caveat-guests.md) |

## Develop and verify

* [Source build and prerequisites](../README.md#building-from-source) covers the Android APK, runtime and controller. [VM build and installation](vm-testing.md#build-and-installation) covers the optional components. [Corresponding source](corresponding-source.md) lists the kernel, QEMU, elfutils and Pi-hole FTL source pins for packaged binaries.
* [1.0 release plan](v1.md) and [product direction](product-direction.md) describe intended behavior. The [release checklist](operations.md#release-checklist) lists the evidence required before shipping.
* [Astra acceptance record](v1-current.md) is a chronological engineering log. Later entries may supersede earlier failures. [Evidence inventory](v1-evidence.md) lists private file hashes for selected development checks. It is not a public download directory.
* [Guest tests and device limitations](vm-testing.md) records device-specific results, including unsuccessful VM attempts. [NT executive prototype](nt-executive.md) covers the experimental native components.

## Historical references

The [early Astra report](astra-0.1.2.md) describes the Mac-controller setup. The original [architecture concept](konzept.md) and [ISO roadmap](iso-vms.md) are in German. Their proposed milestones, emulation experiments and screenshots describe earlier stages. Use the current guides above when setting up a device.
