# DroidVE · v0.9.11-rc.1

DroidVE turns an ARM64 Android device into a home server. The tablet can run the controller, the worker and the applications together. Open the same dashboard on Android or in a desktop browser on Linux, Windows or macOS. Once the tablet is set up, the computer can disconnect and the services keep running while Android allows the worker to run.

![DroidVE web dashboard overview from a local controller with sample Alpine guests](docs/webui-screenshot.png)

![DroidVE App Store in the same local dashboard capture](docs/webui-store.png)

The screenshots are local controller captures of the current dashboard with sample Alpine guests. They are not Astra device recordings. Addresses in the images are loopback only.

**Development preview.** The latest published package is [v0.9.11-rc.1](https://github.com/buberlo/droidve/releases/tag/v0.9.11-rc.1) (`de.droidve.app`, version code 10). Download `DroidVE.apk` and `SHA256SUMS.txt` from the [GitHub Releases](https://github.com/buberlo/droidve/releases) page. That exact APK has not been installed on the reference REDMAGIC Astra. Earlier Astra results in this repository come from development builds. The repository default manifest and controller version string remain `0.9.11-dev` with version code 9, so a local source build without release version overrides does not reproduce the published preview identity. The 1.0 release is on hold. The separate `1.0.0-rc.2` rehearsal package uses disposable signing and test data. Do not install it as an upgrade to an existing server.

[Download the preview APK](https://github.com/buberlo/droidve/releases/tag/v0.9.11-rc.1) · [Install and connect](docs/install.md) · [Operate the server](docs/operations.md) · [All applications](docs/catalogue.md) · [Backup and migration](docs/server-recovery.md) · [Remote access](docs/remote-access.md) · [Corresponding source](docs/corresponding-source.md) · [Documentation index](docs/README.md)

## Start with one device

1. Download the published preview APK from [GitHub Releases](https://github.com/buberlo/droidve/releases/tag/v0.9.11-rc.1) and check it against `SHA256SUMS.txt`, or use a trusted local build. Use a trusted Wi-Fi network. The manifest minimum is Android 8 (API 26). The ARM64 runtime build targets API 29, so the manifest alone does not establish compatibility with older devices. The reference device is a REDMAGIC Astra NP05J running Android 16. Individual engines have additional requirements. The published `v0.9.11-rc.1` APK has not yet been installed on that Astra.
2. Select **Start server**. Review the device name, available storage, notifications, battery policy and boot settings. **Join a server** is for a worker managed by an existing controller.
3. On Android, open **Overview**. Use **Copy URL** for the current address. On a computer, open that HTTPS address in a desktop browser, usually `https://<tablet-ip>:8443`. Verify the certificate fingerprint on the tablet before entering the generated administrator password.
4. Open **App Store**, select a service and read its test details. For a first check, install Alpine, open its console and follow the [persistence test](docs/operations.md#prove-that-data-survives).
5. Create an encrypted backup outside the device. Restore a separate copy and read a known file before relying on the server.

**Existing server?** Keep the package name and signing identity. Back up before updating. Uninstalling or clearing app storage can remove your guests, settings and controller identity.

## What runs where

| Goal | Choose | Execution on the Astra |
| --- | --- | --- |
| Host Git, databases, file services or local AI | App Store or New Guest → Linux service | Linux userspace on Android's kernel |
| Run a graphical Linux desktop with its own kernel | [DroidX](docs/droidx.md) | Arch Linux ARM with User-Mode Linux and Aurora on compatible 4 KiB systems |
| Run Windows applications | New Guest → Interactive session → Windows 11 apps | Integrated PocketNT runtime with compatibility support for translated applications |
| Use an Apple session | New Guest → Interactive session | Integrated iDroid-based runtime with separate system downloads and per-platform limitations |
| Boot an installer with a guest kernel | [ISO virtual machine](docs/vm-testing.md) | Requires compatible KVM access, unavailable on the tested Astra |
| Manage another Android worker | Join a server | The worker runs its own services. The controller provides the inventory and routes management traffic |

The integrated modules share the Android app identity. Use only trusted software. Separate filesystems, process tracking and desktop windows do not provide a security boundary between tenants. The unlocked local app has administrator access.

## What has been tested

The Store lists **26 home-server entries plus DroidX**. The latest recorded Store comparison found 21 Passed and five Limited development reports among the 26, with DroidX separately Limited. These labels describe specific checks across several builds. They do not measure live availability.

On a single signed rehearsal APK, **eight entries** completed a fresh functional test, restart, encrypted recovery and cleanup. The remaining entries need more evidence on that build. The [catalogue](docs/catalogue.md) distinguishes those results from earlier work. The [device log](docs/v1-current.md) records failed attempts, simulations, build hashes and release gates.

A production signing and distribution review, a complete candidate matrix and an uninterrupted locked 72-hour test remain open. Full Windows 11 ARM64 and Debian hardware VMs are a separate research track. No firmware modification is required to run the home-server applications.

## Architecture

[![DroidVE architecture](docs/diagrams/architecture.png)](docs/diagrams/README.md#server-architecture)

[Feature map](docs/diagrams/README.md#feature-map) · [Interactive architecture](docs/diagrams/README.md#server-architecture) · [Linux deployment sequence](docs/diagrams/README.md#linux-deployment)

The controller manages pairing, state, tasks and image delivery. The worker starts guests and owns their local files. A worker connects outbound over WSS. A web service can have its own controller port and its own login. Use the address in the guest summary. A raw LAN port is a separate exposure decision.

## Repository layout

| Path | Description |
| :--- | :--- |
| `core/` | Go single binary (`droidve controller` / `droidve agent`), embedded Web UI, image server, per-guest port tunnel manager, cluster store, TLS/QR helpers, UDP discovery, and runtime adapter. |
| `runtime/` | Headless multi-instance userspace Linux runtime (`droidve-runtime`) and gzip/zstd rootfs extractor (`droidve-extract`). |
| `android/` | Pure Java 17 rootless Android Node App (`de.droidve.app`, `minSdk 26`, `targetSdk 35`) built without Gradle. |
| `appliances/` | `droidve/v1` appliance manifests (`debian-shell`, `gitea`, `llama-cpp`). |
| `scripts/` | Build scripts for core binaries, runtime, appliances, and the Gradle-free APK pipeline. |
| `docs/konzept.md` | Detailed architecture and MVP concept specification (German). |

---

### Optional offline Debian base for Android builds

Set `DROIDVE_SERVICE_BASE` to the absolute path of the pinned `debian13-minimal-arm64.tar.gz` before running `scripts/build_apk.sh`. The build verifies the archive against the expected SHA-256. On first local controller startup DroidVE checks the bundled copy and installs it only if the controller has no file with that name. Existing controller images are preserved. Omitting the variable leaves image provisioning to the controller operator. Other service packages and model files may still require network access.

## Alternative setup with a desktop controller

The controller binary is built for Linux amd64, Linux arm64 and Apple Silicon. A Windows controller binary is not part of the current build. Any of those desktop controllers can be managed from a Linux, Windows or macOS browser.

### Step 1: Prepare Appliance Tarballs on the Controller Host
Older MVP releases published ARM64 appliance tarballs. The current preview release publishes the APK and checksums. Build the appliance archives directly from official upstreams (Debian 13, Gitea, llama.cpp, Hugging Face) on Linux:

```bash
# Build ARM64 appliances (gitea, llama-cpp, debian-shell)
./scripts/build_appliances.sh --arch arm64 --target all
```

Place the resulting `gitea-debian13-arm64.tar.gz`, `llama-cpp-debian13-arm64.tar.gz`, and `debian13-minimal-arm64.tar.gz` files in your controller's `--appliance-dir` (default: `<data-dir>/appliances` or `./appliances`). A controller that is missing a catalogue archive with a pinned download URL fetches it from the matching GitHub Release, verifies the signed SHA-256, and stores it in that directory. See [Catalogue appliance images](docs/appliance-images.md).

### Step 2 — Start the controller on Linux or Apple Silicon

Run this from the repository root after building the controller. Use `droidve-linux-amd64`, `droidve-linux-arm64` or `droidve-darwin-arm64` to match the controller host. Adjust the binary path if you changed the output directory. Keep the controller data directory outside any shared or version-controlled folder.

```bash
./.droidve-work/out/droidve-linux-amd64 controller \
  --listen :8443 \
  --data-dir "$HOME/.local/share/droidve/controller" \
  --appliance-dir ./appliances \
  --proxy-tls \
  --proxy-port-start 20000 \
  --proxy-port-end 20999
```

On Apple Silicon, use `droidve-darwin-arm64` and a data directory such as `$HOME/Library/Application Support/DroidVE/controller`.

- On first launch, the controller prints the generated `admin` password (or provide `DROIDVE_ADMIN_PASSWORD` through a private environment).
- Open `https://<controller-lan-ip>:8443` in a desktop browser and verify the certificate against the controller’s cluster CA.
- Choose **Host → Add node** to display the **6-digit pairing code**, **QR code**, and `droidve://join?...` URI.

### Step 3: Sideload & Join Your Android Phone / Tablet

1. Sideload `DroidVE.apk` from the [published preview](https://github.com/buberlo/droidve/releases/tag/v0.9.11-rc.1) or a trusted local build onto your ARM64 Android device (Android 8.0+ / API 26+; Android 10+ recommended).
2. Open **DroidVE** and complete the one-time setup checklist:
   - Tap **Allow Notifications** (Android 13+).
   - Tap **Disable Battery Optimization** (helps reduce background interruptions).
   - For 24/7 operation, keep the device plugged in and enable **Bypass Charging** or **Battery Protect (80% cap)** if supported.
3. Select **Join a server**:
   - Tap the desktop controller auto-discovered on LAN (UDP `:48443`), or paste the `droidve://join?...` URI / enter the controller IP + 6-digit pairing code.
   - Tap **Join Cluster & Start Node**.

### Step 4: Deploy an application

Open **App Store**, select the Android worker and install an application. Check the task result and open the service from its summary. The controller must be available for remote administration. The worker needs access to the selected image and upstream packages.

### Controller + Worker on One Android Device

At first launch on Android, select **Start server** to run both the control plane and local worker agent directly on the phone/tablet. The app opens the embedded dashboard and signs in locally using the app-private cluster CA. Anyone with access to the unlocked app has controller privileges. The top strip shows the current LAN URL (`https://<device-ip>:8443`). Tap **Copy URL** to copy it, or **Node settings** to reach the worker controls and copy the generated admin password. The **Dashboard** button returns to the console.

The Android controller starts dedicated guest ports with `--proxy-tls` and uses its own cluster certificate. Use the service URL shown in the guest summary. A browser without the cluster CA may show a certificate warning. Guest applications handle their own login. Only expose them to trusted networks. Direct LAN forwarding is separate and can be disabled by setting the LAN port to 0.

A local controller creates a separate cluster. To switch an existing worker, stop its guests, back up their data, leave the old cluster in node settings, then select the combined role. Start the existing instances from the inventory. Existing controller sessions, tasks and pairing tickets remain with the old controller.

---

## Building from Source

All build intermediates, temporary files, and the debug keystore are kept under `DROIDVE_WORK_DIR` (defaults to `./.droidve-work` inside the workspace, overrideable via `DROIDVE_WORK_DIR=/path/to/work`).

### Prerequisites
- **Go 1.25+** (for `core/`)
- **CMake, Ninja, C++20 compiler, zlib-dev** (for host `runtime/`)
- **Android SDK** (`ANDROID_HOME` / `ANDROID_SDK_ROOT` with platform `android-35`, build-tools `35.0.0`, and **NDK 29.0.14206865**)
- **JDK 17+** (`javac`, `keytool`) and `zip` / `unzip`

### Build commands

The integrated APK build also stages the Apple, Windows and DroidX components. Plan for network downloads and substantial temporary disk usage. Review the [build and device notes](docs/vm-testing.md#build-and-installation) and the [release checklist](docs/operations.md#release-checklist) before distributing any artifacts. Building local appliance archives is a separate step. To bundle Debian, supply the verified archive **before** invoking the APK build.

```bash
# Prepare the VM-enabled build on macOS with Xcode, the iPhoneOS SDK and ANDROID_HOME set.
python3 scripts/prepare_vm.py

# 1. Build Go controller/agent binaries (linux/amd64, linux/arm64, darwin/arm64, android/arm64 PIE)
./scripts/build_core.sh

# 2. Build headless Linux runtime + extractor (host and Android ARM64)
./scripts/build_runtime.sh --all

# 3. Build & sign DroidVE.apk without Gradle
./scripts/build_apk.sh

# 4. Build local appliance rootfs archives (debian-shell, gitea, llama-cpp)
./scripts/build_appliances.sh --arch arm64 --target all
```

### Verify Artifacts

```bash
file .droidve-work/out/android-arm64/libdroidve_core.so
readelf -d .droidve-work/out/android-arm64/libdroidve_core.so | grep NEEDED
apksigner verify --verbose .droidve-work/out/DroidVE.apk
```

---

## Security & Isolation Note

- **Cluster transport**: Controller HTTPS uses a generated per-cluster CA with SHA-256 fingerprint pinning (carried automatically in LAN discovery packets and `droidve://join?...` URIs). Worker agents connect strictly outbound over WebSocket (`wss://`) and authenticate image downloads using `X-DroidVE-Node-ID` + `X-DroidVE-Node-Token`.
- **Guest isolation**: `droidve-runtime` is a rootless userspace compatibility layer for **trusted guests**. Because all guests run under the Android app's UID, it provides instance namespace hygiene (separate rootfs, abstract socket prefixing, SHM separation) rather than a kernel-enforced multi-tenant security boundary.

---

## License & Attribution

DroidVE is licensed under the **GNU General Public License v3.0 (GPL-3.0)** — see [LICENSE](LICENSE) and [NOTICE](NOTICE). Corresponding source for packaged copyleft binaries is listed in [docs/corresponding-source.md](docs/corresponding-source.md).

- **Runtime & extractor**: Adapted from [GHDD02/PocketLinux](https://github.com/GHDD02/PocketLinux) (GPL-3.0), which is based on [everettjf/PocketNT](https://github.com/everettjf/PocketNT) v0.2.5 (GPL-3.0). In accordance with PocketNT additional terms, DroidVE is an independent distribution with its own name and identity.
- **Zstandard decoder**: `runtime/setup/third_party` includes [facebook/zstd](https://github.com/facebook/zstd) v1.5.7 under the **BSD-3-Clause** license option.
- **User-Mode Linux kernel**: The combined package includes the DroidX ARM64 UML kernel and stub under GPL-2.0. Complete corresponding source is Linux 7.2-rc4 from [zalexdev/linux-um-arm64 at `32e5e10b81d8882bdaf77b71e4106a941840c750`](https://github.com/zalexdev/linux-um-arm64/tree/32e5e10b81d8882bdaf77b71e4106a941840c750), the [DroidX kernel patches and configuration at `bc0e3cc6db913328006a3f4760c62a4f32731f27`](https://github.com/ecooxai/droidx/tree/bc0e3cc6db913328006a3f4760c62a4f32731f27/kernel), and the config fragments in [`docs/uml-kernel/`](docs/uml-kernel/).
- **Optional VM runtime**: VM-enabled builds can package QEMU 11.1.4 and elfutils/libdw 0.197. Corresponding source pins are in [`scripts/vm-sources.json`](scripts/vm-sources.json).
- **Pi-hole FTL**: The worker embeds a patched FTL v6.9.1 executable under the EUPL-1.2. See [`core/internal/runtime/pihole/`](core/internal/runtime/pihole/).
- **Appliances**: Appliance definitions reference upstream projects such as Debian (DFSG), Gitea (MIT), and llama.cpp (MIT), packaged separately via `scripts/build_appliances.sh`. Missing Gitea and llama.cpp archives are downloaded from the pinned release and checked against the signed image store. Corresponding source for those archives is listed in [docs/corresponding-source.md](docs/corresponding-source.md).

See the [experimental DroidX ARM64 guest guide](docs/droidx.md) for installation, console access and limitations.

### First sign-in for new Gitea servers

Choose a unique 16–128 byte password in the installation form. Once the service is ready, open it in DroidVE and sign in as `server-admin`. New deployments disable public registration. Use Gitea administration to create other accounts. Existing deployments retain their own accounts and registration policy. API clients must supply `env.DVE_INITIAL_PASSWORD` over HTTPS and omit raw LAN forwarding. Update the worker and controller together before creating a new server.
