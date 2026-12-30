# DroidVE (v0.1.2-mvp)

**DroidVE** is a rootless, Proxmox-like cluster and appliance manager for running headless Linux guests on Android phones and tablets — designed around **"install, join, manage from PC"** with no root access, unlocked bootloader, or developer options required.

See the full design document in [docs/konzept.md](docs/konzept.md).

> **Early MVP, tested on hardware.** On a RedMagic Astra (NP05J, Android 16, ARM64), Debian 13.8 and Gitea 1.23.6 ran together under the Android app UID. The Mac controller managed both over Wi-Fi. See the [Astra test report](docs/astra-0.1.2.md) for reproduction steps and limits. Physical-device llama.cpp testing is still pending.

![DroidVE Web UI](docs/webui-screenshot.png)

---

## Architecture

```text
+----------------------------------------------------------+
| Mac / Linux / PC (or Android Local Controller)           |
|  droidve controller (:8443 HTTPS + Web UI)               |
|  • Embedded Proxmox-style Web UI & REST API              |
|  • Cluster CA TLS, pairing codes & QR join URIs          |
|  • Appliance Image Server (/api/v1/images/* + SHA-256)   |
|  • Dedicated Per-Guest Root-Path Proxy Ports (20000+)    |
|  • UDP LAN discovery responder (:48443)                  |
|  • WebSocket agent hub & interactive PTY console         |
+----------------------------^-----------------------------+
                             | Outbound WSS + HTTPS image fetch
+----------------------------+-----------------------------+
| Android Phone / Tablet (de.droidve.app)                  |
|  • Minimal dark-slate UI + Foreground Service            |
|  • libdroidve_core.so (GOOS=android arm64 Bionic PIE)    |
|    - Auto-downloads & caches verified appliance tarballs |
|    - Local status API: http://127.0.0.1:48444            |
|  • libdroidve_runtime.so (headless Linux guests)         |
|  • libdroidve_extract.so (gzip/zstd rootfs extractor)    |
|  • Isolated per-instance rootfs & LAN port forwarding    |
+----------------------------------------------------------+
```

### Key Features in v0.1.2-mvp
- **Automatic Controller → Node Image Delivery**: Point the controller at `--appliance-dir <dir>` (default: `<data-dir>/appliances`, fallback: `./appliances` or `DROIDVE_APPLIANCE_DIR`). When you click **Deploy** in the Web UI, the target agent automatically resolves `{arch}` (`arm64` / `amd64`), downloads `controller:///api/v1/images/<file>` over authenticated HTTPS (`X-DroidVE-Node-ID` + `X-DroidVE-Node-Token`), verifies `X-DroidVE-SHA256`, caches the tarball under `<agent-data-dir>/cache/images/`, and extracts it into the guest's `rootfs/`.
- **Dedicated Per-Guest Root-Path Proxy Ports**: Each running guest with exposed ports automatically gets a dedicated HTTP listener port on the controller (configurable via `--proxy-port-start 20000` / `--proxy-port-end 20999`), forwarding `/` directly over the agent WebSocket tunnel to the guest's `127.0.0.1:<guest_port>`. The Web UI's **Open Service ↗** button opens `http://<controller-host>:<port>/` so web apps like **Gitea** and **llama.cpp** work cleanly without path-prefix breakage (the legacy `/proxy/{node}/{id}/{port}/` endpoint also remains available).
- **Native Android Bionic PIE Core**: `libdroidve_core.so` is cross-compiled with `GOOS=android GOARCH=arm64 CGO_ENABLED=1 -buildmode=pie` against NDK r29 (API 29), linking only standard Android NDK/Bionic libraries (`libc.so`, `libdl.so`, `liblog.so`). Go networking guards `net.Interfaces()` against Android 11+ SELinux netlink `EACCES`/`EPERM` with UDP-dial LAN IP detection and `255.255.255.255` broadcast fallback, and all temp/cache paths stay inside app-private storage (`TMPDIR`, `HOME`, `XDG_CACHE_HOME`).
- **Built-in Appliances (`droidve/v1`)**:
  - `gitea` — Self-hosted Git server (`/opt/gitea/start-gitea.sh`, `fakeroot: false`, port `13001` -> LAN `3000`).
  - `llama-cpp` — OpenAI-compatible local GGUF LLM server (`/opt/llama.cpp/start-llama.sh`, port `18001` -> LAN `8080`, **CPU inference only**).
  - `debian-shell` — Minimal headless Debian 13 userspace Linux guest with interactive PTY shell (`/bin/bash -l`).

### Repository Layout

| Path | Description |
| :--- | :--- |
| `core/` | Go single binary (`droidve controller` / `droidve agent`), embedded Web UI, image server, per-guest port tunnel manager, cluster store, TLS/QR helpers, UDP discovery, and runtime adapter. |
| `runtime/` | Headless multi-instance userspace Linux runtime (`droidve-runtime`) and gzip/zstd rootfs extractor (`droidve-extract`). |
| `android/` | Pure Java 17 rootless Android Node App (`de.droidve.app`, `minSdk 26`, `targetSdk 35`) built without Gradle. |
| `appliances/` | `droidve/v1` appliance manifests (`debian-shell`, `gitea`, `llama-cpp`). |
| `scripts/` | Build scripts for core binaries, runtime, appliances, and the Gradle-free APK pipeline. |
| `docs/konzept.md` | Detailed architecture and MVP concept specification (German). |

---

## Quickstart: Mac + Android Phone (End-to-End)

### Step 1: Prepare Appliance Tarballs on the Controller Host
Download the pre-built ARM64 appliance tarballs from the [GitHub Releases](https://github.com/buberlo/droidve/releases) page, **or** build them directly from official upstreams (Debian 13, Gitea, llama.cpp, Hugging Face) on Linux:

```bash
# Build ARM64 appliances (gitea, llama-cpp, debian-shell)
./scripts/build_appliances.sh --arch arm64 --target all
```

Place the resulting `gitea-debian13-arm64.tar.gz`, `llama-cpp-debian13-arm64.tar.gz`, and `debian13-minimal-arm64.tar.gz` files in your controller's `--appliance-dir` (default: `<data-dir>/appliances` or `./appliances`).

### Step 2: Start the Controller on Your Mac (Apple Silicon)

```bash
./droidve-darwin-arm64 controller \
  --listen :8443 \
  --data-dir ./controller-data \
  --appliance-dir ./appliances \
  --proxy-port-start 20000 \
  --proxy-port-end 20999
```

- On first launch, the controller prints the generated `admin` password (or pass `--admin-password <secret>` / `DROIDVE_ADMIN_PASSWORD`).
- Open `https://<your-mac-lan-ip>:8443` in Safari/Chrome and accept the self-signed Cluster CA certificate.
- Click **+ Add Node (QR)** to display the **6-digit pairing code**, **QR code**, and `droidve://join?...` URI.

### Step 3: Sideload & Join Your Android Phone / Tablet

1. Sideload `DroidVE.apk` onto your ARM64 Android device (Android 8.0+ / API 26+; Android 10+ recommended).
2. Open **DroidVE** and complete the one-time setup checklist:
   - Tap **Allow Notifications** (Android 13+).
   - Tap **Disable Battery Optimization** (keeps the foreground node service alive 24/7).
   - For 24/7 operation, keep the device plugged in and enable **Bypass Charging** or **Battery Protect (80% cap)** if supported.
3. Select **Worker Node (Recommended)**:
   - Tap your Mac controller auto-discovered on LAN (UDP `:48443`), or paste the `droidve://join?...` URI / enter the Mac IP + 6-digit pairing code.
   - Tap **Join Cluster & Start Node**.

### Step 4: Deploy an Appliance & Open the Service

1. In the Mac browser Web UI, select **Datacenter** and click **Deploy** on **Gitea Git Server**, **llama.cpp Inference Server** (CPU inference), or **Debian 13 Shell**.
2. Choose your Android phone as the **Target Node** and click **Create Guest**:
   - The phone automatically downloads the verified `.tar.gz` image from your Mac controller (`/api/v1/images/...`), caches it locally, extracts the rootfs, and starts the guest (passing `--fakeroot 0` automatically for Gitea).
3. Once running, click **Open Service ↗** on the guest's Summary tab to open Gitea or llama.cpp directly at its dedicated root-path controller port (e.g. `http://<your-mac-lan-ip>:20000/`).

### Optional: Controller + Worker on One Android Device

At first launch on Android, select **Controller + Worker on this device** to run both the control plane and local worker agent directly on the phone/tablet. The app opens the embedded dashboard and signs in locally using the app-private cluster CA. Anyone with access to the unlocked app has controller privileges. The top strip shows the current LAN URL (`https://<device-ip>:8443`). Tap **Copy URL** to copy it, or **Node settings** to reach the worker controls and copy the generated admin password. The **Dashboard** button returns to the console.

The Android controller starts dedicated guest ports with `--proxy-tls` and uses its own cluster certificate. Use the service URL shown in the guest summary. A browser without the cluster CA may show a certificate warning. Guest applications handle their own login. Only expose them to trusted networks. Direct LAN forwarding is separate and can be disabled by setting the LAN port to 0.

A local controller creates a separate cluster. To switch an existing worker, stop its guests, back up their data, leave the old cluster in node settings, then select the combined role. Start the existing instances from the inventory. Existing controller sessions, tasks and pairing tickets remain with the old controller.

---

## Status: Verified vs. Device-Pending

### Verified in Build & Host Tests
- **Go Control Plane & Agent (`core/`)**: Cross-compiled for `linux/amd64`, `linux/arm64`, `darwin/arm64`, and native Android ARM64 PIE (`GOOS=android GOARCH=arm64 CGO_ENABLED=1 -buildmode=pie` -> `libdroidve_core.so`, verified Bionic-only dependencies via `file` and `readelf -d`). Unit and end-to-end integration tests cover pairing, `/api/v1/images` authenticated streaming & agent auto-fetch with SHA-256 verification, dedicated per-guest root-path proxy ports, `--fakeroot 0` propagation, PTY console, snapshots, and UDP discovery.
- **Headless Multi-Instance Runtime (`runtime/`)**: Adapted from [PocketLinux](https://github.com/GHDD02/PocketLinux) / [PocketNT](https://github.com/everettjf/PocketNT). Built for Linux host and Android `arm64-v8a` (NDK r29, API 29); multi-instance isolation, real Debian 13 Gitea 1.23.6 (`/api/healthz` + Web UI) & llama.cpp b13810 (`/v1/chat/completions`) live E2E via dedicated proxy ports, and `qemu-aarch64` smoke tests of the ARM64 runtime and appliance binaries all pass.
- **Android Node App (`android/`)**: Built via Gradle-free pipeline (`aapt2` + `javac --release 17` + `d8 --min-api 26` + `zipalign` + `apksigner`), packaging `classes.dex` plus all three ARM64 native binaries (`libdroidve_core.so`, `libdroidve_runtime.so`, `libdroidve_extract.so`), verified with `apksigner verify`.

### Pending Physical Android Device Testing
- End-to-end sideload install (`DroidVE.apk`) and execution of full Debian 13 appliances (`gitea`, `llama-cpp` CPU inference, `debian-shell`) on physical Android 10–15 ARM64 hardware across OEMs (battery management, Wi-Fi multicast/broadcast reception, 16 KB page-size devices, and SELinux behavior).
- Optional camera/QR scanner handoff and boot auto-start (`RECEIVE_BOOT_COMPLETED`) verification across Android vendors.

---

## Building from Source

All build intermediates, temporary files, and the debug keystore are kept under `DROIDVE_WORK_DIR` (defaults to `./.droidve-work` inside the workspace, overrideable via `DROIDVE_WORK_DIR=/path/to/work`).

### Prerequisites
- **Go 1.24+** (for `core/`)
- **CMake, Ninja, C++20 compiler, zlib-dev** (for host `runtime/`)
- **Android SDK** (`ANDROID_HOME` / `ANDROID_SDK_ROOT` with platform `android-35`, build-tools `35.0.0`, and **NDK 29.0.14206865**)
- **JDK 17+** (`javac`, `keytool`) and `zip` / `unzip`

### Build Commands

```bash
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
