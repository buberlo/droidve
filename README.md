# DroidVE

**DroidVE** is a rootless, Proxmox-like cluster and appliance manager for running headless Linux guests on Android phones and tablets — designed around **"install, join, manage from PC"** with no root access, unlocked bootloader, or developer options required.

See the full design document in [docs/konzept.md](docs/konzept.md).

---

## Architecture

```text
+--------------------------------------------------+
| PC / Mac / Linux (or Android Local Controller)   |
|  droidve controller (:8443 HTTPS + Web UI)       |
|  • Embedded Proxmox-style Web UI & REST API      |
|  • Cluster CA TLS, pairing codes & QR join URIs  |
|  • UDP LAN discovery responder (:48443)          |
|  • WebSocket agent hub, PTY console & HTTP proxy |
+------------------------^-------------------------+
                         | Outbound WSS (NAT/Wi-Fi friendly)
+------------------------+-------------------------+
| Android Phone / Tablet (de.droidve.app)          |
|  • Minimal dark-slate UI + Foreground Service    |
|  • libdroidve_core.so (Go agent + local status)  |
|    - Local status API: http://127.0.0.1:48444    |
|  • libdroidve_runtime.so (headless Linux guests) |
|  • libdroidve_extract.so (zstd/tar rootfs setup) |
|  • Isolated per-instance rootfs & LAN port proxy |
+--------------------------------------------------+
```

### Repository Layout

| Path | Description |
| :--- | :--- |
| `core/` | Go single binary (`droidve controller` / `droidve agent`), embedded Web UI, cluster store, TLS/QR helpers, UDP discovery, and runtime adapter. |
| `runtime/` | Headless multi-instance userspace Linux runtime (`droidve-runtime`) and rootfs extractor (`droidve-extract`), adapted for isolated concurrent guests. |
| `android/` | Pure Java 17 rootless Android Node App (`de.droidve.app`, `minSdk 26`, `targetSdk 35`) built without Gradle. |
| `appliances/` | `droidve/v1` appliance manifests (`debian-shell`, `gitea`, `llama-cpp`). |
| `scripts/` | Build scripts for core binaries, runtime, appliances, and the Gradle-free APK pipeline. |
| `docs/konzept.md` | Detailed architecture and MVP concept specification (German). |

---

## Status: Verified vs. Device-Pending

### Verified in Build & Host Tests
- **Go Control Plane & Agent (`core/`)**: Cross-compiled for `linux/amd64`, `linux/arm64`, `darwin/arm64`, and Android ARM64 (`libdroidve_core.so`); controller/agent pairing, WebSocket RPC, proxy, discovery, and runtime adapter tests verified.
- **Headless Multi-Instance Runtime (`runtime/`)**: Built for Linux host and Android `arm64-v8a` (NDK r29, API 29); multi-instance isolation (separate rootfs, abstract UNIX socket prefixing `droidve:<id>:`, SysV SHM isolation, process-group `SIGTERM`) implemented and host-tested.
- **Android Node App (`android/`)**: Built via Gradle-free pipeline (`aapt2` + `javac --release 17` + `d8 --min-api 26` + `zipalign` + `apksigner`), packaging `classes.dex` plus all three ARM64 native binaries (`libdroidve_core.so`, `libdroidve_runtime.so`, `libdroidve_extract.so`). Signature verified with `apksigner verify` (v2 + v3 schemes) and audited via `dexdump` with zero unguarded APIs above API 26.

### Pending Physical Android Device Testing
- End-to-end sideload install (`DroidVE.apk`) and execution of `libdroidve_core.so` / `libdroidve_runtime.so` on physical Android 10–15 ARM64 hardware (including OEM-specific battery management, Wi-Fi multicast/broadcast reception, and SELinux behavior).
- Running full Debian 13 appliances (`gitea`, `llama-cpp`, `debian-shell`) under `libdroidve_runtime.so` on real Android devices, including 16 KB page-size devices.
- Optional camera/QR scanner handoff and boot auto-start (`RECEIVE_BOOT_COMPLETED`) verification across Android vendors.

---

## Quickstart

### 1. Start the Controller (Linux or macOS)

Run the controller binary on your PC, Mac, or home server:

```bash
./droidve controller --listen :8443 --data-dir ./controller-data --appliance-dir ./appliances
```

- On first start, the controller prints a generated `admin` password (or pass `--admin-password <secret>` / `DROIDVE_ADMIN_PASSWORD`).
- Open `https://<your-pc-ip>:8443` in a browser (accept the self-signed Cluster CA certificate).
- Click **Add Node / Pair** in the Web UI to generate a **6-digit pairing code**, **QR code**, and `droidve://join?...` URI.

### 2. Join an Android Tablet or Phone

1. Sideload `DroidVE.apk` onto your ARM64 Android device (Android 8.0+ / API 26+; Android 10+ recommended for `droidve-runtime`).
2. Open **DroidVE** and complete the one-time setup checklist:
   - Tap **Allow Notifications** (Android 13+).
   - Tap **Disable Battery Optimization** (keeps the foreground node service alive 24/7).
   - For 24/7 operation, keep the device plugged in and enable **Bypass Charging** or **Battery Protect (80% cap)** in device settings if supported.
3. Select **Worker Node (Recommended)**:
   - Tap a controller auto-discovered on LAN (UDP `:48443`), or tap **Paste Join URI** / **Scan QR** / enter the Controller URL and 6-digit pairing code manually.
   - Tap **Join Cluster & Start Node**.
4. Manage guests, logs, snapshots, and PTY consoles directly from your PC browser!

### Optional: Controller + Worker on One Android Device

At first launch, select **Controller + Worker on this device** to run both the control plane and local worker agent directly on the Android tablet/phone. The Status screen shows the LAN Web UI URL (`https://<device-ip>:8443`) and generated `admin` password so you can manage the device from any browser on your LAN.

---

## Building from Source

All build intermediates, temporary files, and the debug keystore are kept outside the git repository under `/workspace/droidve-work/` (configurable via `DROIDVE_WORK_DIR`).

### Prerequisites
- **Go 1.22+** (for `core/`)
- **CMake, Ninja, C++20 compiler, zlib-dev** (for host `runtime/`)
- **Android SDK** (platform `android-35`, build-tools `35.0.0`, **NDK 29.0.14206865**; defaults to `/opt/blur-android-work/sdk`)
- **JDK 17+** (`javac`, `keytool`) and `zip` / `unzip`

### Build Commands

```bash
# 1. Build Go controller/agent binaries (linux/amd64, linux/arm64, darwin/arm64, android-arm64)
./scripts/build_core.sh

# 2. Build headless Linux runtime + extractor (host and Android ARM64)
./scripts/build_runtime.sh --all

# 3. Build & sign DroidVE.apk without Gradle
./scripts/build_apk.sh
# Outputs:
#   /workspace/droidve-work/out/DroidVE.apk
#   /workspace/droidve-release/DroidVE.apk

# 4. (Optional) Build local appliance rootfs archives (debian-shell, gitea, llama-cpp)
./scripts/build_appliances.sh --arch arm64 --target all
```

### Verify the APK

```bash
apksigner verify --verbose /workspace/droidve-release/DroidVE.apk
unzip -l /workspace/droidve-release/DroidVE.apk
```

---

## Security & Isolation Note

- **Cluster transport**: Controller HTTPS uses a generated per-cluster CA with SHA-256 fingerprint pinning (carried automatically in LAN discovery packets and `droidve://join?...` URIs). Worker agents connect strictly outbound over WebSocket (`wss://`).
- **Guest isolation**: `droidve-runtime` is a rootless userspace compatibility layer for **trusted guests**. Because all guests run under the Android app's UID, it provides instance namespace hygiene (separate rootfs, abstract socket prefixing, SHM separation) rather than a kernel-enforced multi-tenant security boundary.

---

## License & Attribution

DroidVE is licensed under the **GNU General Public License v3.0 (GPL-3.0)** — see [LICENSE](LICENSE) and [NOTICE](NOTICE).

- **Runtime & extractor**: Adapted from [GHDD02/PocketLinux](https://github.com/GHDD02/PocketLinux) (GPL-3.0), which is based on [everettjf/PocketNT](https://github.com/everettjf/PocketNT) v0.2.5 (GPL-3.0). In accordance with PocketNT additional terms, DroidVE is an independent distribution with its own name and identity.
- **Zstandard decoder**: `runtime/setup/third_party` includes [facebook/zstd](https://github.com/facebook/zstd) v1.5.7 under the **BSD-3-Clause** license option.
- **Appliances**: Appliance definitions reference upstream projects such as Debian (DFSG), Gitea (MIT), and llama.cpp (MIT), packaged separately via `scripts/build_appliances.sh`.
