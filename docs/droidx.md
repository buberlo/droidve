# DroidX on DroidVE

In **App Store**, search for **DroidX**, choose **Install** and select an ARM64 Android worker with 4 KiB pages. Keep the 1 GiB memory default for the first boot. Allow at least 3 GiB free before starting and more for future disk growth. The worker downloads the [Arch Linux ARM disk](https://github.com/ecooxai/droidx/releases/tag/v0.1-beta) over HTTPS, checks the pinned SHA-256 and creates a separate sparse 4 GiB disk for each guest.

Open **Desktop** for the Aurora session at 1280 × 720. Click the display to focus it. Ctrl+Alt+T opens a terminal. The mouse acts as a single touch contact. Use **Full screen** to enlarge the display. The client polls for new JPEG frames over the authenticated HTTPS dashboard. It does not forward audio.

Select **Windows ARM64 apps with Wine 10** during creation to download three digest-checked Debian packages. Allow at least 4 GiB free. After guest setup completes, type `dve-wine notepad.exe` in the desktop terminal. The first launch initializes a Wine prefix and can take several minutes. Only trusted ARM64 applications should be used. This runs Wine's ARM64 Windows programs on Linux. It does not boot Windows or provide x86 translation.

Use **Console** to sign in as the guest's initial root user. The beta image starts with a blank root password. Change it with `passwd` and change the default user password with `passwd droidx`. Type passwords directly in the focused terminal with guest echo disabled. Avoid the visible Send Line input for sensitive information. Never expose a console or an unchanged image to untrusted users.

**Stop** asks systemd to shut down through the private UML management socket. If it times out, check the guest console and use `poweroff` inside the guest. Keep the worker running until shutdown completes.

## Outbound web access

Networking defaults to off. Select **Outbound web access** when creating the guest to connect its virtual Ethernet device to a per-guest userspace gateway. It permits TCP and UDP to public IPv4 addresses on ports 80 and 443 and directs DNS from 192.168.127.1 to Cloudflare at 1.1.1.1. It does not publish guest ports. This is a destination and port policy, with no inspection of application traffic. The guest still runs with the host application's Android identity.

The guest image includes application suggestions. A visible browser icon does not guarantee an installed executable. The graphical web test used Dillo installed separately through signed Arch Linux ARM packages in the test guest. Dillo is not packaged with DroidVE.

## Boundaries

* A separate Linux kernel executes in user mode with the DroidVE app's Android identity. This is experimental and provides no hardware VM isolation. Only run trusted workloads.
* Graphics acceleration and user file sharing are unavailable. The private hostfs mount supplies only guest installation files.
* The packaged GPLv2 kernel and stub come from the pinned upstream beta. The build downloads the upstream archive to its private cache and packages only those two checked components, license text and source references. It does not install DroidX. Complete corresponding source is Linux 7.2-rc4 from [zalexdev/linux-um-arm64 at `32e5e10b81d8882bdaf77b71e4106a941840c750`](https://github.com/zalexdev/linux-um-arm64/tree/32e5e10b81d8882bdaf77b71e4106a941840c750), the [DroidX patches at `bc0e3cc6db913328006a3f4760c62a4f32731f27`](https://github.com/ecooxai/droidx/tree/bc0e3cc6db913328006a3f4760c62a4f32731f27/kernel/patches), and the configuration fragments in [`docs/uml-kernel/`](uml-kernel/). See [Corresponding source](corresponding-source.md) and [upstream licensing](https://github.com/ecooxai/droidx#licences).

## Evidence

The isolated Astra runtime test used an app-private disk and the production provisioning, launch, console and stop methods. The first run synced a probe to Btrfs. A new process then booted the same disk, found the probe and shut down. The device reported Arch Linux ARM and kernel 7.2.0-rc4-g5d51d8deb7e6-dirty. Private transcripts are uml-024430.txt and uml-024505.txt. The lab instrumentation in scripts/uml-lab is solely for development.

A second isolated test used the Android controller, worker, runtime and kernel binaries from the combined APK. The Mac used a loopback USB forward and the test controller's HTTPS endpoint. The web store returned HTTP 201 after the tablet fetched the 331,228,265-byte image. A fresh command over the browser WebSocket returned the expected split challenge and filesystem type. Stop returned HTTP 200 and systemd synced the disk before the kernel reported power down. See dxstore.log, dxconsole.log and dxstop.log. The guest logged a failed namespace resource manager socket and masked systemd units during boot. The shell still worked. This does not qualify every systemd service.

The primary host was left installed and running during the lab work. The instrumentation package has no launcher and does not ship with DroidVE.

The earlier console-only development APK SHA-256 is `dca1e0aed8e97154f9c98959c9f8adffb03fdc8e5e007a0a8e911ce386b83754`. A second browser run in a fresh controller profile reused the verified cache and repeated installation, login, a new shell challenge and orderly shutdown. See final-store.log, final-console.log, final-stop.log and dx-power.log. The temporary lab and its disposable disks were removed after the tests.

## Desktop acceptance

The combined development APK with SHA-256 `ae2fb6cdf36d7a2e0066292875f2738a9d24fb0124016df22280b06f1e50a537` supplied the controller, worker and kernel binaries for a separate Android app profile on the Astra. The Mac used a loopback USB forward. The store installed Arch from the checked cache and fetched the optional Wine packages from Debian. The guest verified each package, installed Wine 10.0 and started Aurora. Desktop input opened a terminal and launched `dve-wine notepad.exe`. The PE32+ ARM64 application accepted two lines, saved a file via Ctrl+S and the independent guest console read the same text from /home/droidx/astraprobe.txt. Wine logged startup warnings during the initial manual experiment. This is coverage for the bundled Wine editor only. General Windows app compatibility, a Windows OS boot and hardware virtualization remain unverified.

Private evidence includes wineinstall.log, frame-test.log, verifywine.log, wine-auto.png and saved.png. The Android instrumentation test exercised the frame descriptor, sequence acknowledgment, JPEG dimensions and keyboard event. The shell sandbox did not permit a filesystem socket and macOS lacks the required Unix packet socket. The test passed in Android app storage.

The browser restart returned HTTP 200. After the new boot the console read both saved lines, the launcher reported Wine 10.0 and systemd confirmed the Aurora service was active. See guicycle.log.

## Web access acceptance

The network build SHA-256 is `32e91c71fdbba003a08d57ed9c247f27cc9899c6f1da0003d8410ab83033cd2e`. In an isolated Android app profile on the Astra, the guest resolved example.com, obtained HTTP 200 over TLS, downloaded signed Arch packages, and displayed the page in Dillo before and after a guest restart. Aurora and Wine 10.0 remained available. See netinstall.log, netcheck.log, netcycle.log, dillo.png and dillo-restart.png. The Mac provided the browser client via USB forwarding. The guest ran on the tablet.

The guest could not reach a private test server on a high port. That test mixes address and port restrictions. Binding the Mac fixture to port 80 was denied, so the private-address check on standard web ports currently has unit test coverage only. No public inbound endpoint was configured.

## Desktop streaming and reconnection

The Astra lab used the binaries from build `da9bdac4ee1a72f6105a12b35da9cccb68cef049f7faf70505ec225d96272149`. The primary installation was left running. The Linux guest booted from the existing test disk and displayed Aurora at 1280 × 720. The display reader still copies and acknowledges each guest buffer before reuse. Only a viewer requesting a newer frame triggers BGRA conversion and JPEG compression. A slow viewer skips intermediate frames. Disconnecting all viewers preserves the most recent screen and leaves the guest running.

The Android socket test checked idle encoding, unchanged sequences, resolution and input validation (frame-test114.log). A separate Go race test checked eight concurrent viewers sharing one JPEG. Neither test measures battery life or interactive frame rate. A toolbar contrast adjustment followed the build.

Wine took over a minute to open Notepad after boot and logged virtual memory allocation warnings. The first shortcut attempt typed into Aurora search. On retry the guest console launched the ARM64 Wine editor. After window detection the browser typed "hello from droidve", reloaded DroidVE and reopened Desktop. The text was still visible (reopen114.png). This tests session continuity, not Windows 11 or persistence across power loss.

## One-click Windows application launch

Wine-enabled guests refresh the bundled /host/run.sh on boot. The guest service advertises readiness with a regular file. The authenticated desktop handler accepts a fixed Notepad request and creates a single pending directory. No command text or executable path crosses the API. The service removes readiness while the program runs. A successful response means queued, not visible.

Astra lab build `e0e09ed1d0aab7f4734dab52a4d73a2fb401f1bc5833e0be65e4f520d4e8e011` booted the existing disk and launched Wine Notepad through the browser without console login. The text “arm64 on droidve” remained visible after reloading the page (typed115.png). A CSS rule to hide the busy launcher and a focus adjustment were tested with updated browser assets against the live guest (hidden115.png), outside this APK. Chrome fixture tests cover availability, launch payload and focus.

### Linux application launch

The shared guest launcher detects Dillo and a supported terminal independently of Wine. Each ready marker enables one fixed command. The controller accepts only known identifiers. In the Astra lab, Dillo and the terminal both opened on the existing Wine-enabled Arch disk (dillo116.png and terminal116.png). Linux-only boot without Wine still needs device verification.
