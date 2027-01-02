# Guest runtime and container roadmap

[Documentation](README.md) · [Guest environments](guests.md) · [Catalogue](catalogue.md) · [Corresponding source](corresponding-source.md)

This note records which external projects can join DroidVE, and how. DroidVE stays a rootless ARM64 Android home server. The reference device is the REDMAGIC Astra (Android 16, Snapdragon, 4 KiB pages, no usable KVM on the tested firmware). Guest operating systems stay in the App Store or in **New Guest**. Containers are a separate area, the same way Proxmox separates virtual machines from containers.

Investigation date: 2 January 2027. Licenses were read from each project's published `LICENSE` or `COPYING` file, or from the repository metadata when no license file exists. The owner license decision below is binding for this roadmap. Nothing in this note is a legal opinion.

## How to read the matrix

| Class | Meaning |
| --- | --- |
| **Feasible now** | Fits the current runtime, license and redistribution rules. A Store entry, an already shipped session, or a first-party control plane can land without bundling a new foreign engine. |
| **Feasible with caveats** | Technically related, but blocked on device work, a license decision, a large native port, missing KVM, or user-supplied proprietary media. |
| **Not feasible** | License, redistribution, abandonment, or architecture prevents integration in the current product. |

DroidVE stays GPL-3.0. Combining code is safe when the other work is GPL-3.0, GPL-3.0-or-later, GPL-2.0-or-later, LGPL, MIT, BSD or Apache-2.0, with notices kept. A custom source-available license is not treated as open source.

## Owner license decision

DroidVE itself remains GPL-3.0. It is not relicensed to AGPL-3.0.

AGPL projects — Droidmony, Rosetta/ASL and Appine — may be integrated only as separate modules or processes. They talk to DroidVE over a defined IPC or API boundary. Their code is not linked into DroidVE. Each module keeps its own source offer and handles the AGPL network-source obligations for that module.

The same shape applies to GPL-2.0-only Podroid. Podroid code is not linked into the GPL-3.0 DroidVE program. A separate Podroid process may speak the Containers API.

Omdroid, Twoyi and Sailfish stay out.

Rootless execution is required. Projects that need Magisk, KernelSU, a custom kernel or KVM are caveats on the Astra, even when they work on other phones.

Proprietary firmware, ROMs, Windows images, HarmonyOS packages, Sailfish images, fnOS roots, Symbian firmware and classic Mac ROMs stay user-supplied. DroidVE does not download or redistribute them.

## Current DroidVE runtimes

| Area | What already runs |
| --- | --- |
| Linux services | PocketLinux-derived userspace guests on the Android kernel. Alpine, Ubuntu Base 24.04, Debian 13 and the home-server catalogue. |
| Separate Linux kernel | DroidX User-Mode Linux, Arch Linux ARM, optional Wine ARM64. |
| Windows applications | Integrated PocketNT runtime. |
| Apple sessions | Integrated iDroid-based runtime for iOS, iPadOS, macOS, watchOS and tvOS. Firmware is downloaded or imported by the user. |
| ISO virtual machines | Optional QEMU path. The tested Astra cannot open KVM. Product direction forbids a software-CPU fallback for that ISO workflow. |
| OCI today | Catalogue services may flatten a pinned ARM64 image into a Linux guest. That path is an application installer. It is not a container manager. |

## Feasibility matrix

| Project | License | Root | Fit | Class | Reason |
| --- | --- | --- | --- | --- | --- |
| [Omdroid](https://github.com/zweck/omdroid) | MITNC-1.1, source-available, not OSI | No | Arch + Hyprland via PRoot | **Not feasible** | The published license adds AI-training and excluded-party terms that GPL-3.0 cannot absorb. The APK is about 1.2 GB and expects 12 GB RAM. DroidX already covers Arch with its own kernel. |
| [Droidmony](https://github.com/NarYuki/Droidmony) | AGPL-3.0 | No | HarmonyOS 7, iDroid-style | **Feasible with caveats** | Allowed only as a separate optional module behind the IPC boundary. DroidVE stays GPL-3.0. Firmware is 7–16 GB and user-supplied. Snapdragon is the supported GPU path. |
| [WinDroid](https://github.com/WindySha/WinDroid) | GPL-3.0 | No | Windows 10 Mobile on PocketNT | **Feasible with caveats** | License fits. The Windows image is Microsoft software and must be imported by the user. The kernel is a large PocketNT derivative and needs Astra testing. DroidVE already ships a PocketNT Windows 11 application session. |
| [iDroid extra modes](https://github.com/tiann/iDroid) | GPL-3.0-or-later | No | iPadOS, watchOS, macOS, tvOS | **Feasible now** | Already integrated. `docs/guests.md` and the interactive-session picker list iPadOS, macOS, watchOS and tvOS. Firmware stays on Apple's servers or a user file. visionOS and HomeView are later caveats. |
| [Twoyi](https://github.com/twoyi/twoyi) | MPL-2.0 | No | Android inside an app | **Not feasible** | Upstream discontinued the project. The ROM is not fully buildable from the published tree. Supported hosts stop at Android 12. |
| [Rosetta / ASL](https://github.com/Android-Subsystem-for-Linux/rosetta) | AGPL-3.0 with a §7 driver permission | No | Docker Engine, gVisor, x86 translation, Wayland, Wine | **Feasible with caveats** | Containers backend only, as a separate AGPL process. Not linked into DroidVE. The engine is a large Bazel/Android service pool and needs Astra testing. |
| [Cortex](https://github.com/ssfuisu/cortex) | Apache-2.0 | No | Ubuntu 26.04 without PRoot | **Feasible now** for the Ubuntu 26.04 guest; **caveats** for the Cortex hook library | Official Ubuntu Base 26.04.1 ARM64 can boot on the existing DroidVE Linux runtime. Cortex's `LD_PRELOAD` engine is a separate runtime and is not packaged in this step. |
| [Appine](https://github.com/mthli/appine) | AGPL-3.0-or-later | No | Rust userspace kernel, Alpine/Debian, Docker | **Feasible with caveats** | Allowed only as a separate optional module. Docker inside Appine stays behind the Containers API. The userspace kernel is not linked into DroidVE. |
| [Podroid](https://github.com/ExTV/Podroid) | GPL-2.0 | No | Alpine VM with Docker, Podman, LXC | **Feasible with caveats** | GPL-2.0-only, so Podroid runs only as a separate process on the Containers API. The default backend is QEMU. The Astra has no usable KVM. Podroid's UML backend is experimental. The packaged DroidX UML kernel config enables cgroups. |
| [Oronix](https://github.com/Era-Nova/oronix) | GPL-3.0-only | No | GPU Linux apps, external displays | **Feasible with caveats** | License is compatible with GPL-3.0. `janux`, Wayland and GPU drivers are a large native port and need Adreno testing. |
| [TAWC](https://github.com/wmww/tawc) | GPL-3.0 as a whole; most original code MIT | No | Wayland compositor, tawcroot | **Feasible with caveats** | Useful later as a display backend for Linux desktops. Not a Store guest by itself. |
| [Tessera](https://github.com/daryan044/tessera-linux) | GPL-3.0-or-later | Optional | Flatpak/Flathub, Debian apps | **Feasible with caveats** | Flatpak on Android needs Tessera's custom runner because bubblewrap user namespaces are missing. GPU path is Adreno-specific. |
| [Phone Shells](https://github.com/dw5/PhoneShells) | GPL-3.0 | No | Phosh / Plasma Mobile on Debian | **Feasible with caveats** | Debian packages can be installed in a DroidVE guest. A usable phone shell needs a Wayland compositor and input path that DroidVE does not yet provide. |
| [Vectras VM](https://github.com/xoureldeen/Vectras-VM-Android) | GPL-2.0 | No | QEMU guests, user images | **Feasible with caveats** | DroidVE already has an optional QEMU VM path. Vectras code is GPL-2.0 and should stay a separate program if reused. BSD, Haiku, ReactOS and old Windows images are user-supplied. Software CPU emulation conflicts with the ISO rule that forbids a silent fallback when KVM is missing. |
| [Sailfish native ARM64](https://github.com/zixing131/sailfish-arm64-apk) | No license found | No | Sailfish OS 5.2 | **Not feasible** | No redistribution grant. The image and several Jolla components are proprietary. Revisit only after a license and a user-supplied image flow exist. |
| [FnPocket](https://github.com/mclhm8182/FnPocket) | MIT for the app | No | fnOS NAS via PRoot | **Feasible with caveats** | The app license is compatible. fnOS is proprietary and must be imported by the user. PRoot, the compatibility library and the fnOS service order are a new runtime. Docker inside fnOS is unsupported upstream. |
| [DroidDeck](https://gitlab.com/droiddeck/DroidDeck) | GPL-3.0 | No | Steam, FEX, Proton, KDE | **Feasible with caveats** | License fits. The stack is a full gaming distribution with GPU and storage demands beyond the current home-server guests. |
| [Winlator](https://github.com/brunodev85/winlator) | LGPL-2.1 | No | Wine + Box64 | **Feasible with caveats** | LGPL-2.1 can be used from GPL-3.0 with source and relink rights. DroidVE already runs Wine ARM64 inside DroidX. x86 Windows games need Box64, a graphics stack and device testing. |
| [EKA2L1](https://github.com/EKA2L1/EKA2L1) | GPL-3.0 | No | Symbian / N-Gage | **Feasible with caveats** | License fits. Firmware and games are user-supplied. The emulator is a native Android port, not a Linux guest. |
| [Mini vMac](https://github.com/dolfin/minivmac4android) | GPL-2.0, `COPYING` includes the "or later" notice | No | Classic Mac OS | **Feasible with caveats** | The published notice allows later GPL versions. The Android port is old. The ROM and disk images must be supplied by the user. |
| [Linxr](https://github.com/AI2TH/Linxr) | GPL-3.0 | No | Alpine QEMU VM, Docker, k3s | **Feasible with caveats** | License fits. The VM assets and QEMU libraries are not all in the source tree. Kubernetes belongs in the Containers area after a guest kernel with cgroups exists. The Astra KVM limit applies. |

## Recommended order

1. Keep the already shipped iDroid modes as the Apple guest set. Do not add visionOS or HomeView until those profiles have Astra evidence.
2. Add **Ubuntu Base 26.04.1** as an experimental Linux Store shell on the existing runtime. That is the Cortex-related guest DroidVE can host today.
3. Build the **Containers** area as its own control plane, described below. The first backend is DroidVE's own userspace runner. Podroid, Rosetta, Appine and Linxr plug in later.
4. Add AGPL engines (Droidmony, Rosetta, Appine) and GPL-2.0-only Podroid only as separate modules behind the IPC boundary.
5. Port display-oriented Linux projects (Phone Shells, TAWC, Oronix, Tessera) only after a Wayland or X11 session path exists.
6. Treat WinDroid, FnPocket, Winlator, DroidDeck, EKA2L1 and Mini vMac as later guest or emulator sessions with user-supplied media.
7. Leave Omdroid, Twoyi and Sailfish out until their license or maintenance status changes.

## Architecture notes for OS guests

Linux Store guests keep using `linux-pocketlinux`. A new distribution is a pinned root filesystem URL, a digest, and the existing shell command. It does not import another project's Android app.

Interactive sessions keep using the integrated PocketNT and iDroid modules. A new foreign OS runtime is a separate module with its own firmware import, storage directory and screen bridge. It is not installed from the Linux Store.

User-supplied media uses the same rule as the current Apple and Windows sessions: the runtime may be packaged, the operating system image may not. Import checks a digest when the user provides one. A matching digest does not grant a license to redistribute the image.

Desktop guests that need Hyprland, Phosh, Plasma Mobile or Flatpak windows wait for a compositor. DroidX remains the graphical Linux path with its own kernel.

## Containers as a separate area

Proxmox lists virtual machines and containers as different resources. DroidVE should do the same.

| Surface | OS guests | Containers |
| --- | --- | --- |
| Navigation | App Store, inventory guests, interactive sessions, ISO machines | **Containers** entry in the web inventory and the Android dashboard |
| API | `/api/v1/nodes/{node}/instances` | `/api/v1/nodes/{node}/containers` and sibling image, volume and compose routes |
| Lifecycle | Create, start, stop, snapshot, console | Pull image, run, stop, remove, logs, volumes, port mappings, compose |
| Store | Linux services and desktops | Not listed as Store applications |

The Store continues to flatten selected OCI images into Linux services. Those services stay guests. A container is an image plus a process, volumes and published ports, managed by a backend.

### Pluggable backends

The controller talks to one Containers API. The worker selects a backend:

| Backend id | Role | Status on the Astra |
| --- | --- | --- |
| `userspace` | First-party runner. Pulls an OCI image, unpacks it, starts the process, records logs, bind-mounts volumes and publishes ports on the worker. | Implementable now. No kernel namespaces. Same-UID trust model as other DroidVE guests. |
| `docker` / `podman` | Uses a local engine binary when one is already installed on a Linux worker. | Useful on a desktop worker. Not assumed on Android. |
| `podroid` | Separate GPL-2.0-only process. Docker, Podman or LXC inside its guest. | Adapter detects a module socket or binary. QEMU needs KVM, which the Astra lacks. UML is the Astra candidate and needs device testing. |
| `rosetta` | Separate AGPL-3.0 process. Docker Engine and gVisor. | Adapter detects a module socket. The Rosetta engine is not packaged. Astra testing required. |
| `linxr` | Separate process. k3s on a cgroup-capable guest kernel. | The DroidX UML config enables `CONFIG_CGROUPS`, `CONFIG_MEMCG` and cpusets. The adapter stays behind detection until that guest and k3s are present. |
| `appine` | Separate AGPL module. | Optional module, not a linked library. |

Unavailable backends stay registered and report why they cannot run. The UI lists them so a later module can appear without changing the API.

### API sketch

Authenticated controller routes, forwarded to the worker:

* `GET /api/v1/nodes/{node}/containers/backends`
* `GET|POST /api/v1/nodes/{node}/containers/images` and `POST .../images/pull`
* `GET|POST /api/v1/nodes/{node}/containers`
* `POST /api/v1/nodes/{node}/containers/{id}/start|stop`
* `DELETE /api/v1/nodes/{node}/containers/{id}`
* `GET /api/v1/nodes/{node}/containers/{id}/logs`
* `GET|POST /api/v1/nodes/{node}/containers/volumes`
* `POST /api/v1/nodes/{node}/containers/compose`

Compose support is a small subset: `services`, `image`, `command`, `environment`, `ports` and `volumes`. Build, secrets and swarm keys are rejected.

### Isolation and ports

The userspace backend does not claim Docker-equivalent isolation. Containers share the Android app identity. Port publishing binds on the worker. LAN exposure stays an explicit operator choice, matching the existing guest port policy.

Images are pulled by digest or by tag from a registry the operator names. DroidVE does not vendor container images.

### What this run implements

The Containers control plane, userspace backend, optional local Docker/Podman backend, unavailable stubs for Podroid, Rosetta and Linxr, web navigation, and API tests. Device testing still has to confirm process lifetime, storage and port publishing inside the Android app sandbox.

## Owner decisions

Recorded on 2 January 2027:

* DroidVE stays GPL-3.0.
* AGPL engines run only as separate modules with their own source offer and network-source handling.
* GPL-2.0-only Podroid runs only as a separate process.

Still open:

* Whether Sailfish can be reconsidered after a license appears.
* Whether software-emulated QEMU guests from Vectras are acceptable when KVM is missing. Current product direction says no for the ISO workflow.
* Whether Windows 10 Mobile, HarmonyOS, fnOS, Symbian and classic Mac sessions should ship once user-import flows exist.

## Device testing still required

Every new guest or container backend needs an Astra run: install, start, a functional check, restart, and cleanup. This roadmap does not record those results. Ubuntu 26.04.1 and the userspace container runner can be built and unit-tested on a Linux host. Their Android process, storage and network behavior remain unverified until that device pass.
