# DroidVE · v0.9.11-dev

DroidVE turns an ARM64 Android device into a home server. The tablet can run the controller, the worker and the applications together. Open the same dashboard on Android or in a browser on your Mac. Once the tablet is set up, the Mac can disconnect and the services keep running while Android allows the worker to run.

**Development preview.** The current Android manifest identifies the main app as `de.droidve.app`, version code 9. The 1.0 release is on hold. The separate `1.0.0-rc.2` rehearsal package uses disposable signing and test data. Do not install it as an upgrade to an existing server.

[Install and connect](docs/install.md) · [Operate the server](docs/operations.md) · [All applications](docs/catalogue.md) · [Backup and migration](docs/server-recovery.md) · [Remote access](docs/remote-access.md) · [Documentation index](docs/README.md)

## Start with one device

1. Use a trusted combined APK and a trusted Wi-Fi network. The manifest minimum is Android 8 (API 26). The ARM64 runtime build targets API 29, so the manifest alone does not establish compatibility with older devices. The reference device is a REDMAGIC Astra NP05J running Android 16. Individual engines have additional requirements.
2. Select **Start server**. Review the device name, available storage, notifications, battery policy and boot settings. **Join a server** is for a worker managed by an existing controller.
3. On Android, open **Overview**. Use **Copy URL** for the current address. On the Mac, open that HTTPS address, usually `https://<tablet-ip>:8443`. Verify the certificate fingerprint on the tablet before entering the generated administrator password.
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

```text
Android dashboard                    Mac browser
         |                               |
         +----------- HTTPS -------------+
                       |
            Controller on Android
          inventory, API, CA, service proxy
                       |
           authenticated worker connection
                       |
              Local Android worker  + optional paired workers
                |             |
       application data    consoles and service ports
```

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

## Alternative setup with a Mac controller

### Step 1: Prepare Appliance Tarballs on the Controller Host
Download the pre-built ARM64 appliance tarballs from the [GitHub Releases](https://github.com/buberlo/droidve/releases) page, **or** build them directly from official upstreams (Debian 13, Gitea, llama.cpp, Hugging Face) on Linux:

```bash
# Build ARM64 appliances (gitea, llama-cpp, debian-shell)
./scripts/build_appliances.sh --arch arm64 --target all
```

Place the resulting `gitea-debian13-arm64.tar.gz`, `llama-cpp-debian13-arm64.tar.gz`, and `debian13-minimal-arm64.tar.gz` files in your controller's `--appliance-dir` (default: `<data-dir>/appliances` or `./appliances`).

### Step 2 — Start the controller on Apple Silicon

Run this from the repository root after building the controller. Adjust the binary path if you changed the output directory. Keep the controller data directory outside any shared or version-controlled folder.

```bash
./.droidve-work/out/droidve-darwin-arm64 controller \
  --listen :8443 \
  --data-dir "$HOME/Library/Application Support/DroidVE/controller" \
  --appliance-dir ./appliances \
  --proxy-tls \
  --proxy-port-start 20000 \
  --proxy-port-end 20999
```

- On first launch, the controller prints the generated `admin` password (or provide `DROIDVE_ADMIN_PASSWORD` through a private environment).
- Open `https://<your-mac-lan-ip>:8443` in Safari/Chrome and verify the certificate against the controller’s cluster CA.
- Choose **Host → Add node** to display the **6-digit pairing code**, **QR code**, and `droidve://join?...` URI.

### Step 3: Sideload & Join Your Android Phone / Tablet

1. Sideload `DroidVE.apk` onto your ARM64 Android device (Android 8.0+ / API 26+; Android 10+ recommended).
2. Open **DroidVE** and complete the one-time setup checklist:
   - Tap **Allow Notifications** (Android 13+).
   - Tap **Disable Battery Optimization** (helps reduce background interruptions).
   - For 24/7 operation, keep the device plugged in and enable **Bypass Charging** or **Battery Protect (80% cap)** if supported.
3. Select **Join a server**:
   - Tap your Mac controller auto-discovered on LAN (UDP `:48443`), or paste the `droidve://join?...` URI / enter the Mac IP + 6-digit pairing code.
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

DroidVE is licensed under the **GNU General Public License v3.0 (GPL-3.0)** — see [LICENSE](LICENSE) and [NOTICE](NOTICE).

- **Runtime & extractor**: Adapted from [GHDD02/PocketLinux](https://github.com/GHDD02/PocketLinux) (GPL-3.0), which is based on [everettjf/PocketNT](https://github.com/everettjf/PocketNT) v0.2.5 (GPL-3.0). In accordance with PocketNT additional terms, DroidVE is an independent distribution with its own name and identity.
- **Zstandard decoder**: `runtime/setup/third_party` includes [facebook/zstd](https://github.com/facebook/zstd) v1.5.7 under the **BSD-3-Clause** license option.
- **Appliances**: Appliance definitions reference upstream projects such as Debian (DFSG), Gitea (MIT), and llama.cpp (MIT), packaged separately via `scripts/build_appliances.sh`.

See the [experimental DroidX ARM64 guest guide](docs/droidx.md) for installation, console access and limitations.

### First sign-in for new Gitea servers

Choose a unique 16–128 byte password in the installation form. Once the service is ready, open it in DroidVE and sign in as `server-admin`. New deployments disable public registration. Use Gitea administration to create other accounts. Existing deployments retain their own accounts and registration policy. API clients must supply `env.DVE_INITIAL_PASSWORD` over HTTPS and omit raw LAN forwarding. Update the worker and controller together before creating a new server.
