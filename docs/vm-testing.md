# DroidVE ISO virtual machines · development build

[Choose a guest environment](guests.md) · [Current home-server results](catalogue.md)

This record includes historical emulation tests and earlier standalone app builds. Check the stated device and package before applying a result to the integrated preview.

Select **New Guest** in the tablet dashboard or authenticated Mac browser. Choose **Linux service** for a template, **Interactive session** for Windows apps or Apple systems, or **ISO virtual machine** to import installation media. Expand **Runtime options** to override a recommendation where available. Native ARM64 environments use the Android CPU directly. Linux shares the host kernel. [iDroid](https://github.com/tiann/iDroid) implements Apple kernel interfaces in ikernel. [PocketNT](https://github.com/everettjf/PocketNT) handles NT calls for Windows programs. x86 and x64 applications in PocketNT use translation. These environments cannot boot an arbitrary kernel or import an installed ISO disk. They share the app UID and offer no protected VM boundary.

For ISO boot, use a controller with a compatible CPU and working KVM. Choose an installer from a file picker, an HTTPS URL with its SHA-256 digest, or a pinned catalog entry. Mounted USB and network files selected through the picker are copied to the internal media library. Multiple VMs can attach the same read-only ISO.

For direct network import, expand **Import ISO from SMB or NFS**. Enter the server IPv4 address and share or export. Use SMB credentials or the NFS UID and GID. Choose **List ISOs**, select a file from the share root and enter the publisher’s SHA-256 if available. **Import ISO** copies the file to the tablet. The source can go offline after import. A duplicate filename is rejected. iSCSI is a disk target.

Choosing Windows 11 ARM64 or x64 under **ISO virtual machine** keeps the ISO workflow selected. Switching to **Windows 11 apps** uses a separate ARM64 download and does not install from the ISO.

For automatic Debian installation, select the internal disk and **Debian 13.8 ARM64 · Auto**. The tablet checks the exact netinst SHA-256 before asking for the root password. Changing the ISO or selecting external storage clears the password and restores manual setup. The controller checks the image again during VM creation. Passing the media check does not enable KVM.

Use **Create VM**, then **Start**. Choose **Console** for the graphical screen or **Serial** for a text installer. Debian ARM64 can move from the graphical boot menu to the serial port. Disconnect before switching clients. Shut down the guest, eject the ISO and start it again to boot from disk. **Force stop** can lose unsaved writes.

QEMU requires KVM and uses the host CPU model. Software CPU emulation is disabled. Install trusted media only. There is no KVM access on the tested Astra. The virtual disks are sparse and can run out of physical space. Android system backup and device transfer are disabled for the host app. A live filesystem copy can interrupt all guests. Use separate backups of stopped guests and protect the controller credentials. Do not update the APK during an installation. Android stops app processes during replacement.

## Milestone acceptance

As of 31 December 2026 on RedMagic Astra NP05J. These are development results across builds. The installed APK is a development build. Earlier software-emulated boots do not qualify as KVM passes. The user ended further x86 and x64 system installs, retained their profiles and required native execution or KVM.

| Milestone | Evidence on the Astra and Mac | Remaining acceptance |
| --- | --- | --- |
| v0.2.0 | Manual Debian reached the installer. A separate assisted installation persisted a file across two cold boots. | Complete one manual ARM64 installation with KVM, console handoff, disk-only restart, digest, RSS and time measurement. |
| v0.3.0 | Earlier Alpine Intel guests cold-booted. Android, Chrome, USB HDD, SMB and NFS shares, HTTPS and catalog imports were exercised. Runtime overrides and incompatible media checks passed. | Physical USB SSD import. Intel reinstalls were dropped. |
| v0.4.0 | The unattended Debian probe reached a disk-only login. Earlier installer handoff, graphical input, serial access, audio buffers, file and clipboard tests are detailed below. | KVM install, manual intervention and both-device end-to-end console tests. Audio samples alone do not verify speakers. |
| v0.5.0 | Mac SMB, NFS and iSCSI test targets and a USB HDD bridge retained sectors. Outage and replacement checks ran independently of KVM. | Direct physical USB SSD and real NAS targets. Boot from each system disk under KVM and repeat outage and recovery. |
| v0.6.0 | ARM64 Windows 11 reached 20% and x64 reached 25% before cancellation. TPM files existed after restart. Windows 10 media was checked. Temporary disks and media removed. | Windows 11 ARM64 KVM installation, disk boot, in-guest TPM continuity and application benchmark. Intel installs are outside the revised device test scope. |
| v0.7.0 | Integrated PocketNT desktop, app picker, three CPU builds, remote input, audio, files, clipboard, restart and removal tested. | Comparable launch and memory measurements across full Windows guests remain unavailable. |
| v0.8.0 | Both integrated guests reached Home. iOS retained a setting. iPadOS retained a file across restart. Both received Mac input. Both iPhone installations remain. | Confirm settings persistence in integrated iPadOS and repeat clipboard after the helper fix. The standalone settings test and Simulator test are separate evidence. |
| v0.9.0 | Integrated macOS, watchOS and tvOS launched apps, accepted Mac input and retained settings after restart. Temporary guests removed. | Chrome received watchOS stereo audio at 48 kHz on both boots. Physical speaker output remains unverified. watchOS and tvOS have no file or clipboard bridge. Display and input limitations appear in the console summary. |

### Hardware acceleration on the tested Astra

NP05J, Android 16, kernel 6.6.92-android15-8-g3637f4904cf5-ab13944661-4k. The kernel configuration includes CONFIG_KVM=y and CONFIG_GUNYAH=y. Both the shell and the DroidVE app UID saw no /dev/kvm. The Android virtual machine tool reported only protected VMs and listed only microdroid. DroidVE could not access /dev/gunyah or /dev/qgunyah. The precise boot-time reason for the missing KVM device is unconfirmed. The earlier ARM64 test used two TCG vCPUs before the native/KVM policy took effect. At 20% Windows installation progress, QEMU sampled 200% CPU and the guest wrote 373,645,312 bytes in about one minute. This does not measure storage bandwidth in isolation.

On 30 December 2026 the Windows 11 ARM64 installer reached disk setup and 20% installation progress with about 6.18 GB cumulative writes. The test stopped at the policy change. The temporary disk and installer were removed. The stock protected Microdroid payload reached ready under adb shell. This did not provide KVM access to DroidVE. All three saved ISO guests subsequently returned HTTP 409 on direct start. No emulator ran. Debian and Gitea ran through the native runtime. Earlier ISO results below describe development builds with software emulation. A successful KVM boot remains untested.

Read-only checks on an authorized device include the following.

```sh
adb shell /apex/com.android.virt/bin/vm info
adb shell 'zcat /proc/config.gz | grep -E "^CONFIG_(KVM|GUNYAH)="'
adb shell run-as de.droidve.app ls -l /dev/kvm /dev/gunyah /dev/qgunyah
```

Run `python3 scripts/check_android_kvm.py` from the Mac with the development APK installed and the controller initialized. This starts the packaged ARM64 QEMU paused under the DroidVE UID in a temporary directory, with no guest media or networking. It checks QMP for active KVM and exits. A successful result only establishes accelerator initialization. OS installation and cold boot still require separate tests.

### Protected guest test

On NP05J EU firmware REDMAGICOS11.0.8 the shell reported protected VMs only, with Microdroid as the sole available OS. The Android Terminal package was present but its launcher did not resolve. Neither the shell nor DroidVE had a KVM device. No firmware or permission changes were made.

The Android VM service logged a non-protected guest for raw JSON without an explicit protected field, even when invoked with `vm run -p`. This failed with ENODEV at both 768 and 256 MiB. Setting `"protected": true` in the raw JSON and checking the actual virtmgr event confirmed a protected VM. Gunyah started pVM firmware. The ordinary Debian ARM64 netinst kernel lacked valid Android boot metadata and the firmware rejected it before Linux started. Do not treat a CID or the STARTING state as a successful boot.

Repeat the independent protected workload test after building the development APK. Select the Astra explicitly via ANDROID_SERIAL and set ANDROID_HOME. The script uses the existing development keystore, build tools 35.0.0 and NDK 29 by default.

```sh
bash scripts/check_android_avf.sh
```

The test compiles the project's snapshot archive and extraction code as a native ARM64 Microdroid payload. A temporary signed payload archive is transferred over ADB without installing a second app or replacing DroidVE. The script starts A, B, A and B in sequence. On first boot each guest creates a synthetic snapshot containing a random marker on its encrypted disk. The script compares the two initial digests and requires each guest to report its original digest on restart. All four boots must report protected firmware, a guest-side KVM diagnostic, zero payload exit and orderly shutdown. The test removes its own temporary images.

On 31 December 2026 both 256 MiB instances completed the sequence on NP05J. Gunyah reported four orderly exits. A restored digest prefix a07f14be71b0 and B restored 0e30b30b7a68. The guest KVM device was absent on every boot. The larger diagnostic package containing all app libraries crashed before payload launch at 256 and 512 MiB. The cause remains unresolved. The successful test used the Android shell as launcher with a compact payload. The compact shell probe is independent of the installed app test. Microdroid provides a native workload environment, not arbitrary ISO boot. Keep KVM preflight enabled.

### Embedded Android launcher

The development build packages the ARM64 payload directly in the installed APK as an uncompressed, aligned native library. Android rejected the earlier copy under private app storage as an invalid VM partition. The app uses VirtualMachineManager with the installed package as the payload source. The declarations in `android/avf-api` are compile-only. Android supplies the implementation.

On NP05J both development grants below were tested on the installed package. Each applies to the entire app. Changing grants can terminate running app processes and services. The Microdroid sequence needs only the management grant. Schedule downtime and stop guests cleanly first. Use an authorized development device and explicitly select it with ANDROID_SERIAL.

```sh
adb shell pm grant --user 0 de.droidve.app android.permission.MANAGE_VIRTUAL_MACHINE
# Optional custom VM compatibility test
adb shell pm grant --user 0 de.droidve.app android.permission.USE_CUSTOM_VIRTUAL_MACHINE
```

On 31 December 2026 both grants were confirmed in PackageManager. The app showed “Custom VM permission · Granted” and “Android VM types · Protected only”. AVF still listed only Microdroid. The same app process reported EACCES for direct Gunyah access, corroborated by the SELinux audit record. Both Microdroid instances passed A/B/A/B. The Debian ARM64 and Windows 11 ARM64 ISO profiles remained disabled at preflight. Neither installer executed.

On 31 December 2026 after the reboot, NP05J EU 11.0.8 reported both CONFIG_KVM=y and CONFIG_GUNYAH=y. The shell saw /sys/class/misc/gunyah and /dev/gunyah. Neither /sys/class/misc/kvm nor /dev/kvm was visible. The installed QEMU binary listed KVM but failed initialization under the application UID with ENOENT. The build flags alone do not establish that an accelerator is available. The reason for the absent device remains unconfirmed.

### Direct Android API image test

On the development Astra, open **Host → Virtualization → Test Debian and Windows via Android VM API**. The test appears when both VM permissions are granted and the Debian installer kernel has been staged in the app's private files/avf-test directory. It uses the original Debian ARM64 installer vmlinuz and initrd.gz, the ARM64 EDK2 firmware file, and the two read-only ISO files debian-arm64.iso and win11-arm64-de-test.iso. No QEMU process or writable guest disk is used. This is a bounded diagnostic, not an installer. A running VM alone would not demonstrate that the OS booted.

On 31 December 2026 on NP05J EU 11.0.8 the app verified that all five inputs were present. Host and tablet hashes matched. Android denied linking the VirtualMachineCustomImageConfig.Builder constructor with api=blocked on each attempt. Both calls raised NoSuchMethodError before VirtualMachineManager.create or VirtualMachine.run. Neither guest reached firmware. Both permissions were still granted and the same process passed the Microdroid sequence immediately afterwards. See [Android restrictions on non-SDK interfaces](https://developer.android.com/guide/app-compatibility/restrictions-non-sdk-interfaces).

### Gunyah on the Astra

Open **Host → Virtualization** on Android. The APK requests read/write access to /dev/gunyah from its own process and closes a successful descriptor without sending any VM commands. Set ANDROID_SERIAL to the tablet and run `python3 scripts/check_android_gunyah.py` to collect the most recent in-app result for the current PID and a separate read-only development check.

On NP05J EU 11.0.8 the installed app reported EACCES. The matching SELinux record denied read and write for de.droidve.app in untrusted_app. The run-as check also failed, in a different domain. The installed ARM64 QEMU 11.1.4 listed nitro, kvm and tcg. Its no-media test rejected gunyah as an invalid accelerator. The [separate Android Gunyah fork](https://github.com/AnyLaySys/qemu-gunyah) requires direct device access and is not included. Neither ISO booted. The same APK passed all four protected Microdroid boots via [Android AVF and crosvm](https://www.qualcomm.com/developer/blog/2024/01/gunyah-hypervisor-software-supporting-protected-vms-android-virtualization-framework).

### Integrated guest sequence

**Host → Virtualization → Run in sequence** creates two temporary protected Microdroid instances from the embedded ARM64 payload. Each has a separate instance name, a 32 MiB encrypted disk and 512 MiB of RAM while running. The app waits for clean shutdown before starting the next guest. The test visits A, B, A and B in order. Each guest creates a snapshot with its own random marker. Pass requires distinct initial digests, the correct digest on both restarts and successful cleanup. This is a hardware virtualization diagnostic. It does not install a persistent guest or run a custom kernel.

The installed APK passed the sequence on NP05J EU 11.0.8 on 31 December 2026. DroidVE received two different creation digests (prefixes b972543d810a and 220dc6adb314), matched them on the next two boots and reported cleanup. Mac health probes for the controller, Debian service and Gitea passed throughout the test. ADB was used for UI automation and recording. The app launched the guests via Android's VM service.

On NP05J EU 11.0.8 the second concurrent 512 MiB VM failed during crosvm initialization with ENODEV. A reboot interrupted the 256 MiB trial and its cause was not established. The shipped test only uses sequential starts. Android reports protected VMs only, with Microdroid as the sole listed OS.

Open **Host → Virtualization → Storage test**. No ADB connection, desktop worker or shell command is part of this launch path. Each test starts one protected Microdroid guest twice with 512 MiB RAM and 32 MiB of disposable encrypted storage. The payload creates a synthetic snapshot, checks restored content and sends the digest over local vsock port 4050. On reboot it must reopen the snapshot. The host checks both receipts, exit codes and shutdown reasons and then removes the instance. Use the same command with `revoke` instead of `grant` to remove access.

On 31 December 2026 the grant survived process restarts and APK updates. A full device reboot was deferred during sampling. After two failed launches of an intermediate build, the installed APK (SHA-256 `133010f1796833d9e82d361302a9820cfa6d26a085ccf255c4d63031609bcff1`) passed two consecutive runs with matching digest pairs. Both memory and packaging changed, so neither change alone is established as the fix.

The development grant authorizes Android VM management. It does not expose /dev/kvm or grant custom kernel privileges. Debian 13.8 continues to use the native service adapter. Windows ARM64 and Debian ISO boot remain unavailable on this firmware.

### Stock boot media review

On NP05J EU 11.0.8 the installed AVF package advertised only Microdroid. The available guest configurations did not include a Windows UEFI platform or a Debian guest. The presence of Terminal, U-Boot and Rialto files alone does not establish support. Android 16 checks for non-protected VM capability before making Terminal available. This host reported only protected VMs. The REDMAGIC public Astra download page listed an older EEA build with no documented guest support. No system update was applied.

* [Android 16 Linux Terminal availability check](https://android.googlesource.com/platform/packages/apps/Settings/+/refs/heads/android16-release/src/com/android/settings/development/linuxterminal/LinuxTerminalPreferenceController.java)
* [Android 16 protected guest boot requirements](https://android.googlesource.com/platform/packages/modules/Virtualization/+/refs/heads/android16-release/guest/pvmfw/README.md)
* [Windows 11 platform requirements](https://learn.microsoft.com/en-us/windows/whats-new/windows-11-requirements)
* [REDMAGIC Astra downloads](https://help.redmagic.gg/hc/en-us/articles/54941218111641-REDMAGIC-Astra-Gaming-Tablet)

An additional two protected boots from the installed APK completed with matching snapshot digests. Both guests exited cleanly. The Debian ISO start remained disabled. The Linux service and Gitea stayed online. Retest after a platform update that exposes a compatible guest or non-protected virtualization capability.

The [Google ARM64 Terminal archive](https://dl.google.com/android/ferrochrome/latest/aarch64/images.tar.gz) inspected on 31 December 2026 identified itself as `ferrochrome/aarch64/hourly-6422-Thu Jan 22 00:01:39 UTC 2026`. The bundled Debian vm_config.json sets `protected` to false and requests 4096 MiB RAM. Its archive SHA-256 was `765cec51cd3e16ea1745b7ac8f9b3816d21ab3ed069bea355a59e3ade6bdfc41`. The download URL can change. Run `python3 scripts/check_terminal_image.py images.tar.gz` on a new download before testing. A true value would require separate checks for firmware compatibility and host authorization.

## Build and installation

Prepare the dependencies before building the Go core. Install Xcode with the iPhoneOS, macOS and watchOS SDKs to compile and locally sign the ARM64 clipboard helper and watch audio driver from the pinned guest sources. On macOS, set ANDROID_HOME and JAVA_HOME as described in the README. Run these commands from the repository root.

```sh
python3 scripts/prepare_vm.py
./scripts/build_core.sh
./scripts/build_runtime.sh --all
./scripts/build_apk.sh
```

The preparation script uses the NDK ELF reader and macOS tar to extract pinned Termux ARM64 packages, Debian AAVMF firmware, noVNC and xterm.js. It verifies the SHA-256 values in scripts/vm-packages.lock and packages the native binaries and firmware separately from guest media. Keep the existing signing key for upgrades. A development APK is for local testing. Before distribution archive the matching sources and licensing notices for all included components.

## Installation profiles

- **Linux** uses a full QEMU guest for an ISO. PocketLinux uses a prepared ARM64 filesystem via the existing appliance dialog.
- **Debian automatic setup** accepts only the pinned Debian 13.8.0 ARM64 netinst. The one-time boot attaches an installer kernel and a preseed archive with a salted password hash. The default disk is 16 GiB. If installation fails, inspect the console. Automatic partitioning does not repeat on restart.
- **Windows XP and 7** use BIOS profiles. **Windows 10** uses x64 UEFI. Windows 10 and 11 can attach a temporary read-only USB volume with Autounattend.xml. This experimental Windows PE step only prepares a new internal disk. Select the Windows edition, confirm terms and complete first-run setup interactively. The two **Windows 11** profiles use 4 GiB RAM, a 64 GiB virtual disk, per-VM firmware variables and swtpm state. The ARM64 profile uses ramfb and Debian AAVMF Secure Boot with the Microsoft variable template. Check guest drivers and installation separately. TPM support alone does not establish Windows compatibility.
- **Built-in Windows apps and Apple systems** use code from [PocketNT 0.3.1](https://github.com/everettjf/PocketNT/tree/v0.3.1) and [iDroid 0.14.1](https://github.com/tiann/iDroid/tree/v0.14.1). On Android select **Windows 11 apps** or an Apple system and choose **Download and set up**. Complete the license and firmware steps inside DroidVE. The button changes to **Open** when the corresponding system file is present. This does not establish a successful boot. Select **Apple guest settings** to manage integrated devices. Separate installations are untouched and their private data cannot be imported automatically.

The combined APK uses separate processes and files/apple and files/windows directories under **one Android UID**. Only run trusted programs. An engine operating with the app’s privileges may access controller data and other guests. Use a separate device for untrusted workloads. The original iOS installation in the standalone app must be retained until migration is verified.

The build always runs scripts/prepare_engines.py. Before publishing the local build, scripts/check_modules.py checks the merged manifest, DEX descriptors and native libraries and rejects nested APKs. It checks SHA-256 for both source archives, original APKs and the API 37 compile library. It compiles adapted Android sources and includes the ARM64 binaries and guest assets from the corresponding releases. No original APK is installed by DroidVE. Standalone updaters are disabled. Update the combined build as a unit. Runtime activities are private. The two document providers require the Android MANAGE_DOCUMENTS permission and expose selected guest files through the system picker. Optional features requiring original external integrations or extra Android permissions may be unavailable. The test build is for local use. Review the upstream [additional terms](https://github.com/everettjf/PocketNT/blob/v0.3.1/ADDITIONAL-TERMS.md), [trademark notice](https://github.com/tiann/iDroid/blob/v0.14.1/TRADEMARKS.md), all component notices and corresponding source before distribution.

## Built-in guest console over the network

1. Open a running guest in DroidVE on the tablet. Choose **Share** in the top bar. File and clipboard permissions are optional and start unchecked. Keep the guest in the foreground.
2. Select **Share for 30 minutes**. The first signed-in administrator to connect can see and control the guest. Only enable sharing on a trusted host.
3. On the Mac, open the tablet management URL, sign in and wait for **Share on tablet** to change to **Connect** in the guest row. Choose **Connect**. The tablet reports availability every five seconds. Click the picture to send keyboard input. Choose **Enable audio** for playback in the browser. Windows sends stereo playback at 48 kHz. No microphone input is taken by the bridge. Windows and macOS accept right-click, the mouse wheel and Ctrl or Command letter shortcuts. The browser maps these shortcuts to Ctrl in Windows and Command in macOS. For macOS, use the ABC keyboard layout for direct ASCII entry. The Windows guest can send clipboard text copied during a shared session when **Guest clipboard text** is allowed.
4. Use **Disconnect** in the browser or **Stop sharing** on Android to end the session. Leaving the guest activity also ends sharing.

Use **Remote** to hide or show the guest keypad. On tvOS, use the arrows to navigate, Enter to select, Escape to go back, Home to return to the Home Screen, and Space for play or pause. On watchOS use the wheel or Up and Down to turn the Digital Crown, Enter to press it and Escape for the side button. On the Series 9 profile, the side button put the display to sleep. Use the Digital Crown to wake it. Opening Control Center this way is unverified. On iOS and iPadOS use **Home** to return to the Home Screen.

The file exchange uses a DroidVE folder in local Files storage or Downloads, with a 16 MiB limit per file. Use a new filename for each upload. The clipboard panel transfers text explicitly and requires a working guest clipboard helper. On iOS or iPadOS, open **Share → Set up clipboard** on the tablet and install the bundled iDroid Assistant inside the guest. For an older iPad installation choose **Update assistant**. Wait for installation, reopen **Share** and check **Guest clipboard text** for this session. Installation alone grants no access. When reading text copied from another app, respond to the paste request inside the guest. iPadOS clipboard support is experimental pending a hardware retest. Neither option is available for watchOS or tvOS. The Android guest view takes its inventory from the dashboard when opened. Return to Overview to refresh other guests.

### Local checks for the native console

After building the APK on an Apple Silicon Mac with an iPad Simulator runtime installed, run `python3 scripts/check_ipad_clipboard.py`. This compiles the staged helper for Simulator and creates a disposable iPad mini. Two launches must each return identical Unicode and 4,087-byte payloads via the helper pipes. The script removes its simulator on exit. This tests the UIKit clipboard path independently of Android, the in-guest launcher and the controller.

Run `python3 scripts/check_guest_ui.py` with Playwright and Chrome installed. The offline fixture checks input packet encoding and prevents a disconnected external target from falling back to the internal disk. To test the packaged Windows mixer after building, use `bash scripts/windows-check/audio/test.sh` with Android SDK 35, the NDK and an authorized ARM64 device. The test drives playback through the mixer with local sound diverted to /dev/null and checks two connections with known stereo samples. It does not install Windows or verify the speakers.

For a Windows ARM64 guest, build `GOOS=windows GOARCH=arm64 go build -ldflags="-H windowsgui" -o playback.exe scripts/windows-check/audio/play_windows.go`. Launch the program in the guest with browser audio enabled. Check for five isolated low-level pulses on alternating channels and a successful PlaySound result.

## Optional USB diagnostics for PocketNT and iDroid

Connect the unlocked tablet to the Mac using an authorized ADB connection. Run one of the following from the repository root.

```sh
python3 scripts/app_console.py windows
python3 scripts/app_console.py apple
```

Open the guest on Android first. The commands above check both the DroidVE package and the selected activity namespace. The console accepts only the internal modules. The helper opens a temporary loopback page in the Mac browser. It captures the tablet screen while the selected Android package has focus. Notifications and other overlays may be visible. Use it only in a private session. Focus is checked before each input and on both sides of each capture. The page supports taps, swipes, full screen, ASCII letters, digits and basic navigation keys. Audio and clipboard are unavailable over USB. Close the page and press Ctrl+C in Terminal to end the session. The helper also exits after 30 minutes.

For optional USB file exchange, add `--files windows` to the Windows command or `--files ios`, `--files ipados` or `--files macos` to the Apple command. Select the same system on the tablet. The option fixes the transfer target for the entire session, even if the Apple panel switches systems. Close the console before switching. The debug APK and authorized ADB are required. Open **Files** in the browser. The guest folder is DroidVE under Downloads on Windows and macOS, or under local Files storage on iOS and iPadOS. Open Files in the guest once if its local storage has not been initialized. Use new filenames of at most 100 ASCII letters, digits, dots, underscores or hyphens, beginning with a letter or digit. The limit is 16 MiB per file. An interrupted write may leave a partial file. No watchOS or tvOS folder is exposed.

## Guest exchange

The Linux helper in guest/droidve-exchange.py needs Python 3 and access to /dev/virtio-ports/org.droidve.exchange. Run it as the intended desktop user only during a trusted session. File exchange is limited to the user's DroidVE Exchange directory. Uploads require new names and a maximum file size of 256 MiB. Clipboard actions need xclip under X11 or wl-clipboard under Wayland. The browser uses an explicit text field so that local clipboard content is not read automatically.

On Windows 10 and 11 the experimental helper expects Python 3.12+, a matching signed virtio serial driver and the [Windows global port naming convention](https://github.com/scorpion81/vd_agent). Run `py -3 guest/droidve-exchange.py` from an interactive desktop. It opens the exchange port and calls Windows PowerShell in STA mode for explicit Unicode text transfers. No clipboard contents are put on the command line. Stop the helper when done. Local tests cover framing, partial reads and writes, name validation and clipboard input handling. The Windows device path and driver still require in-guest validation.

## External disks

App-accessible removable volumes with a UUID appear under **Storage**. The controller refreshes the mounted volume list at startup and on its regular status update. Leave the guest stopped before unplugging a disk. Each volume carries a marker. An offline or changed volume blocks startup and resume. While a directly attached removable disk is active the controller checks its marker and file size every two seconds and requests a pause if the check fails. Reinserting a device may leave a stale open file handle. Inspect the guest and restart it if necessary. External files survive VM deletion.

A Mac can export a dedicated image on a USB volume or a mounted SMB, NFS or iSCSI filesystem. This requires Python 3 with requests and websocket-client, qemu-nbd and the trusted controller CA. The helper serves one disk through a private Unix socket and an authenticated TLS WebSocket. The Mac must stay connected. It never formats a raw LUN. The direct Android clients described below work independently of this bridge.

```sh
python3 scripts/storage_peer.py --ca /path/to/ca.crt https://TABLET:8443 --new SMB --gib 16 /Volumes/VMs
```

Select the generated label in **Storage**. For later sessions omit --new and --gib and supply the full path of the original generated .dve file. The first 4096 bytes identify the image and are excluded from the guest disk. The peer rejects a renamed disk or a different identity or size. Never rename or replace that file while attached. Automatic partitioning is disabled for these exports.

### Direct network storage

Use a private IPv4 address on a trusted network. Prepare a **new** disk in the share root on the server or via a mounted directory. The preparation command needs requests and websocket-client. For example, for an SMB share mounted on macOS, run

```sh
python3 scripts/storage_peer.py prepare --new SMB --gib 16 /Volumes/VMs
```

Choose **Connect SMB, NFS or iSCSI storage** in the controller. Enter the generated filename including its extension. Connect before every boot. An unused connection expires after 15 minutes. Keep a single writer per image. The header checks for an accidental volume swap and does not authenticate the server.

- SMB requires signing, a share name and user credentials. Port 445 is the default.
- NFS uses NFSv3 AUTH_SYS with an absolute export path and nonzero UID and GID. Leave the port blank for rpcbind. Set a port only for a server combining MOUNT and NFS at one endpoint.
- For iSCSI prepare with `--new iSCSI` and export the **entire** resulting file as an exclusive LUN with 512-byte logical sectors. Enter the target and initiator IQNs, LUN number and optional CHAP credentials. Port 3260 is the default. Never point this workflow at a physical disk or shared filesystem.

Run `python3 scripts/test_storage_peer.py` to check the Mac relay on peer loss, send failure and disk EOF. The Mac storage bridge checks the peer every 10 seconds and closes a connection after 30 seconds without a pong. This detects a lost peer even on an idle disk. A responsive peer does not prove that the underlying drive is healthy. SMB sets a 20-second deadline per read, write and flush. NFS requests a commit after each write and closes the transport after 20 seconds of blocked I/O. The RPC client can take additional time to return. A failed acknowledgment leaves the final write uncertain.

If a connection drops, verify the original image, reconnect it and inspect the console before resuming. A pause can fail during outstanding I/O. Stop and check the filesystem if guest I/O errors persist.

## Device evidence · 2026-12-31

### Installed KVM runtime

On NP05J the previous ARM64 QEMU 11.1.4 binary listed kvm, nitro and tcg. Its i386 and x86_64 system binaries offered only tcg. Removing those two executables reduced the APK from 91,731,046 to 84,009,914 bytes. The installed base.apk matched 1137f1be471c1f770d3c8c650567fec309d588581cfcf1d1ff8bf6c805b188f1. The installed ARM64 executable listed kvm but failed KVM initialization with “No such file or directory” under the app UID. Android reported protected Microdroid only. No fallback was attempted.

The saved Alpine i386, Alpine x86_64 and Debian 13 Auto guests remained stopped. Three direct start requests returned HTTP 409. SHA-256 values for the three full disk images, configuration files and ISOs matched before and after the requests. Chrome confirmed all five Windows ISO profiles were selectable with creation disabled and the relevant host reason displayed. PocketNT remained available for interactive sessions. All three Windows test binaries retained their architecture recommendations. Debian 13.8 aarch64, Gitea health and database integrity passed. Integrated iOS remained Ready.

### Windows architecture recommendation

The installed APK matched df4ab7c540780cfd6303f1786137f9bfbb6d3244f3c0599fbb36b5497ac05749. Chrome on the Mac inspected all three Windows benchmark programs against the dashboard served by the Astra. It recommended ARM64 and identified translation for x86 and x64. No non-GET requests were observed while choosing the files. Android’s file picker returned the ARM64 sample (SHA-256 34db0603f4570eccf358ef5ed4d376587fda1f46a2cb41aa0e6a3355133f87c7) and the tablet displayed the ARM64 recommendation. The temporary copy was removed. Windows was not reinstalled. These are header checks, separate from the earlier execution measurements. Debian 13.8 aarch64 and Gitea passed with SQLite integrity ok and 112 tables. iOS stayed Ready.

### Apple guest power controls

On the tablet, select a running Apple guest in Inventory and choose **Shut down**. Save work before confirming. The shared Apple runtime stops every active Apple guest, including a paired watch. The confirmation checks the selected guest again and refuses shutdown while downloading firmware. **Ready** means installed and available to start.

For browser shutdown, select **Share → Allow shutdown of all Apple guests** on the tablet. This optional permission applies only to the current session. In the authenticated browser, choose **Connect → Shut down** and confirm. Check the guest status in Inventory after disconnect. Screen, file and clipboard access alone do not grant shutdown.

On NP05J the installed development APK matched 81b7dccc9e62a724e9c7a303c965d18098dc8ac3f2b9f3c76190b8c3d743c6d8. Chrome on the Mac connected twice in succession using the inventory. In the first session an ungranted shutdown packet was ignored. The second session granted only shutdown. A malformed packet and Cancel left iOS running. Confirmation returned the guest to Ready with zero ikernel processes. Both sessions reported shared then connected. An earlier build retained a stale client between shares. All 47 paired controller and Gitea probes passed. Debian responded and Gitea database integrity returned ok. Device coverage for this permission is limited to iOS.

On NP05J the installed APK matched bdf186c607a5abb0c17e583ac21827075050ab2ad6ca9556a5a468b2b2873484. Integrated iOS reached Home. Cancel left the guest running with 176 ikernel processes. Confirm returned the dashboard to Ready with zero ikernel processes. The Mac observed Ready → Running → Ready and 48 consecutive successful controller and Gitea probes during this test. Debian 13.8 aarch64 responded and Gitea database integrity returned ok. The Mac browser did not expose the Android-only shutdown link. Other Apple profiles and a paired watch were not exercised in this test.

### Debian automatic setup

Installed development APK c6c8a9bf1e3707b63d22f030db2b8568ea632b775b8190cffdb8ff5568465c40 matched the Mac build. Chrome submitted only the ISO filename for preflight. Alpine x64 and a sparse test image with a Debian-like name, optical signature and the exact 737,456,128-byte size returned 400. The original Debian ARM64 ISO returned 200 with the pinned SHA-256. Only then did the password field appear. Switching ISOs restored manual mode. The test image was removed. KVM remained unavailable and no VM boot was attempted. Debian 13.8 and Gitea passed the shell and health checks after the update. SQLite reported ok across 112 tables. Integrated iOS was shut down and remained installed in Ready state.

### Media and interactive console

Installed development APK SHA-256 `3d0bd06ee81e0baaec0e222b8f21c0c3d3523255b4951e09ac88cda512743c54` matched the Mac build.

| Check | Result on the Astra |
| --- | --- |
| ISO via HTTPS and catalog | Alpine virt 3.25.1 aarch64, 106,985,472 bytes. The manual HTTPS import and then the catalog import matched the independent Mac download, SHA-256 `cf1d3e11b10a910f56c09f5c72209f895ad568cc1bf05518958c3d1675bd4ebd`. Both detected aarch64, blocked boot without KVM and offered native Linux. |
| Direct SMB and NFS import | Chrome used temporary Mac shares over USB port forwarding. A wrong digest returned 400. Each 5,271,552-byte ISO imported with identical source and tablet hashes. A duplicate returned 409. Temporary media removed, three prior ISOs retained. |
| Disk reconnection | Separate SMB and NFS tests withheld write acknowledgements during an outage, rejected a different disk at the same path with 409 and recovered the original sector hash on reconnect. No independent NAS or USB SSD was available. |
| iOS console | The existing integrated guest started inside DroidVE. Chrome over LAN opened Settings and returned Home. A second client received 409. FaceTime and Photos icons showed artifacts on both screens. Sharing stopped on the tablet. |
| Existing services | Debian 13.8 aarch64 shell responded, Gitea health passed and SQLite integrity returned ok across 112 tables. |

## Device evidence · 2026-12-30

On the NP05J running Android 16, the controller and worker ran together. The Mac reached the existing Debian 13.8 shell and the Gitea health endpoint. The original guests survived in-place updates. The 11:24 development APK tested with Chrome on the Mac was 42,985,628 bytes (SHA-256 62197285fb704bcfa72fa1797d654706e32fc99d9c9c3b75e7dbed181e9d4274).

| Check | Observation |
|---|---|
| Mac USB bridge outage | Installed SHA-256 10c5e458566d8a39fe5c5e40985d5d2a11a7e363fb4756961a8e59971c16b9a0. A fresh 1 GiB image on the Mac USB HDD was exported via qemu-nbd and the TLS peer. A client on the controller NBD socket wrote sector 64 and verified it after 34 idle seconds. Suspending the Mac peer left the HDD mounted. The pending write received EOF without acknowledgment after 25.61 seconds. An earlier build dropped the inventory entry but left the socket blocked beyond 45 seconds. The Mac refused the wrong same-size replacement and re-exported the original. Sector 64 matched on disk and through the new connection (SHA-256 6f6b8201fbda796f288bd36d1ec0b96d061b14207f4e7d860c2b6c24a53520fb). No export remained. This exercises the Mac bridge, not direct Android USB SSD access. |
| Concurrent network storage failures | NP05J APK 8d788b12c09fa38bc5ae0d4bbef073e51711c7bf064182d6f097a0f38e6e9f6b. Three isolated loopback servers on the Mac via ADB reverse, each with a fresh 1 GiB disk. A test client connected through the installed controller's local NBD sockets. The Mac verified sector 64 independently. All servers were suspended with TCP open. The Debian shell, controller and Gitea still responded. SMB, NFS and iSCSI each dropped the pending write without a success reply after 20.01, 29.67 and 30.01 seconds respectively. Before the fix a stalled NFS write exceeded 45 seconds. Each replacement disk with the same filename and size but a different header received HTTP 409. Each original reconnected and returned the original sector. This checks block I/O without a guest CPU, not automatic VM pause or physical NAS recovery. |
| Sector 64 SHA-256 after reconnect | SMB 608345f9e1aa15fc42e7271d20ccc8663a1799dfd6d63be9bb1e0ff1c6f6a227, NFS 02b728fe81af09743d15a5e0bcf18fb1c0372c1bf3e043aee642756d52cb95a0, iSCSI 671a2c549479785a6f00136897211e832eb5b8cc029a063d89082290eef9f857. |
| iOS install and service availability | Integrated iPhone 14 profile, iOS 27.2.1 (24B156), 10.8 GB. Download started around 21:10, extraction at 23:19, Ready at 23:21. Across 96 one-minute Mac LAN samples from 21:46 through 23:21, the controller returned guest state, the authenticated Debian terminal returned 13.8 and Gitea returned pass. This interval included tablet lock. It excludes APK upgrades and is not a 72-hour test. |
| Unified dashboard | Installed b3c811d09b7e7cb53c7179774f51a5c9f7692a94072a47d7f03dac0f352a9fcf. Chrome tested six rows, three creation modes, the Gitea configuration handoff, cancellation, a narrow viewport and unavailable KVM controls. The Mac saw Ready, shared and connected states. A second browser showed Connected without a Connect button. Both devices entered and exited full screen. |
| iOS LAN console | First boot reached Home in about a minute. The iPhone image initially appeared sideways on the landscape tablet. APK 50338c499b4d06f6502830842a994bac321ab34d106989ac56288d937b95702f kept the guest upright on both displays. Mac pointer and swipe input opened Settings and confirmed Arpeggio after shutdown and restart. The 1 MiB plus header test file matched SHA-256 feffc632cbefa982f129225f4711f5113583be941754c755c5c1a571e7c886f9 on upload, download and a new files-only session after restart. Clipboard send and read failed before installing the guest helper. See the later retest below. FaceTime and Photos showed icon artifacts. Switching to the default sound exposed an Apple module crash on cancelVibrate. |
| iOS haptics regression | Installed APK SHA-256 57ea8b64b074d8378899189afb2f44d56da2db16d05b2c8bca57fd4e478f253e matched base.apk. Android granted VIBRATE. With neither file nor clipboard access granted, Chrome hid both panels. Mac keyboard input found Ringtone in Settings. Selecting Arpeggio and then Reflection → Default kept the same Apple process alive. Chrome scheduled 885,792 audio frames including 2,522 non-silent buffers. Home, browser and tablet full screen worked. Shutdown returned Ready with zero host Apple kernel processes. Both iOS installations were retained. Debian 13.8 aarch64 responded, Gitea health passed and database integrity was ok with 112 tables. |
| iOS clipboard | Installed APK fb4654e9f6d493cdfc4e41a335449803f3c889c90d2a3a927b5a6138b2cb9973. The new Share dialog installed the bundled Assistant (build 15) in the integrated iPhone guest. Both grants were unchecked after installation. A text-only session hid file controls. Chrome sent “DroidVE – iOS 60 ✓”, cleared the input and read back identical text. A separate copy of “AstraGuest” via Spotlight and the guest Copy menu matched after approving the iOS paste prompt. |
| iOS clipboard after restart | Installed SHA-256 a3abcf85833cb1ca20d29aebb43ba37d0b7ed3ae50f97b29ec85ed2dfee68b37. After shutdown and in-place update the helper remained installed and both grants reset. A new clipboard-only session showed the waiting message and disabled conflicting buttons until a reply. Unicode round trip passed. A second authenticated WebSocket received HTTP 409. The inventory showed Connected after the next heartbeat. Shutdown returned Ready, with Debian 13.8 aarch64 and Gitea healthy and database integrity ok (112 tables). |
| Shared iPhone and iPad helper | APK 67eb5eee9631ce7adc8e7b70eab1965ceac5c5bb5fbc836a1fe02566e5502ce9 matched the installed base.apk. Updating the integrated iPhone helper preserved its container. The APK and installed executable matched SHA-256 c203073c2ba7aecdf2cebd6053e40adcdca0bdfa0d659f3fc92ccaf51a62ea7f. Chrome passed the Unicode clipboard round trip. A second authenticated connection received HTTP 409. Debian 13.8, Gitea and database checks passed. |
| iPad clipboard, Simulator only | On the Mac, the iPad mini (6th generation) Simulator running 26.5 (23F77) passed two launches with both Unicode and maximum-length payloads. NP05J had 37.7 GB free. Installing the iPadOS 27.2.1 guest again needs 50 GB for online setup or about 39.5 GB free with an existing local IPSW. Both iPhone guests were retained. No device pass for iPad clipboard. |
| macOS LAN console on NP05J | Installed SHA-256 0e48cbfb7b0860a9fc015391ae250cbce0fb219541cbfb1ae0d3ff4e7c78188d. The integrated MacBook Air profile downloaded and installed 13.7 GB of firmware in about 43 minutes. Direct keyboard input fixed the ABC login field receiving four characters per key. From Chrome, Terminal returned arm64 and macOS 27.2.1 (26B131). Right-click opened the Finder menu, the wheel scrolled Settings and Command+V pasted a test string. A second string copied by pbcopy matched browser readback. The Glass system sound produced 222 Web Audio buffers with nonzero samples. Full screen worked on the Astra and in Chrome. |
| macOS restart on NP05J | Shutdown left zero host-UID libikernel processes. A second session with only file access hid clipboard controls. After restart the 1 MiB plus header file matched SHA-256 82269c63fcc3e0c32f145838de1dd6a2aa1af56fba264599870e32d8e835d6ec. The guest reported Dark via defaults and tablet touch confirmed the selection in Appearance. Restored six download connections and removed the temporary MacBook Air guest. |
| watchOS audio on NP05J | APK 9c865abb0494bbb9a62efb98d54f859c2f7f10828443bb810f1008a8388a8645. Chrome received 723 audio packets and 1,049 after restart. The second session used stereo float32 at 48 kHz and scheduled 384,336 frames in Web Audio. Input sounds were present in the captured signal. The side button failed to open Control Center during the navigation tutorial. |
| watchOS LAN console on NP05J | APK 91f5bc12b85b2762d12cfc330d8572069c1757b882d44c1e77a90e57fdfe78b6. The watchOS 27.2 firmware download resumed after Wi-Fi loss. The Mac displayed the watch screen without the strap. Chrome opened Timers and Settings, scrolled via wheel and crown controls, and changed App View to List View. After full shutdown and restart, List View remained checked in Settings although the launcher still used the grid. A single icon in the grid showed rendering artifacts. The temporary Watch system was removed. The side button slept the display and the crown woke it. No audio packets were observed during this test. |
| tvOS inside DroidVE | Apple TV 4K, tvOS 27.3 (24K312). The 5 GB OTA download took about 12 minutes. APK 37690ae9 reached Home. In Chrome on the Mac the directional pad opened Settings, changed Appearance from Dark to Light, and returned with Back and Home. Full screen and keypad collapse worked. Web Audio scheduled 530 buffers with nonzero samples in the first session. After shutdown, no host-UID ikernel process remained. After restarting and sharing again, Mac arrow keys and Enter opened General and confirmed Light. |
| Apple shutdown on NP05J | Installed SHA-256 799632f26c898194412d44339e0b5b6538077d4b7e828988fcb83fbb5c587c82. tvOS returned to its light Home Screen after the upgrade. On shutdown the API switched to Ready at the first one-second poll, previously at 16 seconds. No host-UID ikernel processes remained. Removed the test guest. Original Debian and Gitea passed shell, health and database checks. |
| Combined APK on NP05J | SHA-256 dbccd06f0a2030b33c321595de3d0eb3feed7b306c014d17d1802dd0ecf080d9. The original host upgrade kept Debian and Gitea. Gitea health passed, database integrity returned ok with 112 tables and the Mac checked all 13 profile selections. The first combined build had omitted the documents provider. Windows extraction completed but the installer could not notify Android. Both guest document providers were restored under unique authorities with MANAGE_DOCUMENTS. |
| Installed build after storage changes | APK 39941de26089543a1a9a9532a3ec6df4f6c4527c4afd1a6b0d591546ce2d3b26 matched base.apk on NP05J. The English PocketNT desktop started again. A new files-only grant kept clipboard controls hidden. The original test file matched after restart. Windows shut down via Chrome and its temporary root and logs were removed. The host showed 60.9 GiB free, two running Linux guests and three stopped ISO guests. The Mac reached Debian 13.8 aarch64 and Gitea. HTTP health passed and SQLite integrity returned ok with 112 tables. |
| Windows ARM64 browser session | APK 3546e1cd9580c0b192e0efaac786662c1ea838b22e5cfb0db08ec7c7aa0dc00b matched the tablet. English Windows 11 Pro 26H2 ARM64 ESD from Microsoft, 6,439,436,127 bytes, SHA-256 72a1aa95966f4b077f97a048dcdbdc09166a9bb0b8a43effd384f3976783c77a. Paused at 1,037,008,582 bytes, resumed across an APK update. Browser reported Downloading, Verifying, Installing, Ready and Running. ESD deleted. All-files access declined. This is a PocketNT desktop, not a KVM boot. |
| Windows desktop controls | macOS Chrome over Wi-Fi opened Explorer, located both test files in Downloads/DroidVE, ran an ARM64 executable and opened a context menu. Android and Chrome both entered and exited full screen. Explicit text transfer to Windows, Ctrl+V, keyboard edits, Command+A, Command+C and browser readback returned the edited string. The 1 MiB plus header transfer matched SHA-256 82269c63fcc3e0c32f145838de1dd6a2aa1af56fba264599870e32d8e835d6ec. Stop sharing closed the client. A fresh grant without file permissions hid transfer controls and rejected file listing with HTTP 403. |
| Windows playback | Two PlaySound runs, one launched by browser double-click and one by Android touch, reported success. Chrome scheduled 567,360 stereo frames in total, including the ten expected nonzero pulse buffers. The packaged mixer test also verified both channels in two 9,600-frame runs. Acoustic output remains unchecked. |
| Storage tests | Mac race tests passed. A controller test binary on NP05J passed temporary-directory volume removal and swap checks, QMP acknowledgment with a simulated monitor, and upload cancellation across reconnect. Android lacked qemu-io for the NBD client test. It passed on the Mac. No physical removable SSD was available. |
| Earlier dashboard check | Installed development APK a080368a952cdd141ed80fff0f4fcdad594bb48573131cae3e082f834a804a3c matched the local build. The iPad test system was removed and the separate iOS installation retained. The final inventory showed two running Linux guests and three stopped ISO guests. Chrome navigation, Linux shell, Gitea health and database checks passed again. |
| Single-host dashboard | APK a73653c028e08bb191df3f8b63e2ef65b81f586a451c032424cb25a57e7117fc matched the installed base.apk. Chrome on the Mac showed six guests at 1066 × 610 and 390 × 844. The desktop test checked all six rows above Recent Tasks, navigation, New Guest, and disabled Start for an incompatible VM. Debian 13.8 aarch64 and Gitea passed restart, shell, HTTP health and SQLite integrity checks (112 tables). |
| iPadOS in DroidVE | The built-in installer downloaded and unpacked iPadOS 27.2.1 (24B156). The Mac received frames and nonzero audio samples over the controller WebSocket. Pointer input opened Files → On My iPad → DroidVE. A 1 MiB test file plus a short header round-tripped with SHA-256 a3214178ef98445de091e81ba81ee7097fbb0bcd5122e6ffb1c33239be45fca8. A duplicate upload returned HTTP 409. The digest matched again after guest shutdown and APK update. After restart, typing from Chrome entered Dve in Files search through the virtual HID keyboard. Nested settings opened inside the same task. The FaceTime icon showed visible artifacts. The iPad helper failed a clipboard write even after installation, so the subsequent build hides that option. |
| Mandatory modules | Build 8473c18d7b007433824aaa15fdc5a655240441237ea6b0f782acdf504e6707e1 matched the sole installed DroidVE base.apk on NP05J. Both setup activities opened from the Android dashboard under de.droidve.app. Processes :apple and :windows shared UID u0_a329. Debian 13.8 aarch64, Gitea health and SQLite integrity (112 tables) passed. |
| Module USB file transport | Chrome on Mac sent and retrieved 1 MiB via the foreground Windows module in this build. SHA-256 fbbab289f7f94b25736c58be46a994c441fd02552cc6022352e3d86d2fab7c83 matched. Reusing the filename returned 409. This was an isolated temporary directory at the Windows Downloads path, removed afterwards. It does not establish visibility in a running guest. The initial hard-link implementation failed on Android and was replaced by exclusive file creation. |
| Windows apps inside DroidVE | The standalone Windows app was absent. The Android dashboard downloaded the German Windows 11 Pro 26H2 ARM64 image. After the provider fix the built-in installer verified the existing 6.5 GB download and installed 7.2 GB on a fresh root. The Mac USB browser opened the desktop. All-files access was declined. The dashboard changed to Open and offered the .exe picker. Three separate binaries launched through that picker. Each result was acknowledged over USB. Windows shut down, reopened from the dashboard and shut down again. The test roots, ESD and test program copies were removed. |
| watchOS inside DroidVE | The tablet dashboard selected watchOS 27.2 (24S118) and downloaded the firmware. From Chrome over USB the Mac opened Timers and enabled Show Borders in Accessibility. Apple guest shutdown left zero libikernel processes and the host dashboard open. Open watchOS started a new session. The Mac confirmed Show Borders was still enabled. An icon in the grid showed artifacts. Deleting the watch through the built-in settings reported 14.5 GB freed. Standalone iOS was outside the integrated list. |
| Combined APK probe | An isolated package on the Astra opened both built-in setup screens. Selecting watchOS opened the Watch profile. Its CPU, storage and GPU checks passed. The Windows language picker appeared. Separate apple and windows directories were present. The test package was removed. Results below for standalone Apple systems and PocketNT do not establish full integrated guest operation. |
| Android host recovery | In-place upgrade to the 44,505,795 byte APK (SHA-256 e22bd808646bfc27cbd43caf8219c1be42c49453bbb4bd95d5d826beb32c1e4d) removed ALLOW_BACKUP from the installed package flags. A separate disposable Alpine i386 VM held a lock during execution. An independent Android flock failed while it was running and succeeded after stop. The probe was deleted. Chrome rechecked the 13 profiles. Debian 13.8 aarch64, Gitea health and SQLite integrity passed. No actual repeat of the system backup was forced. |
| ARM64 manual ISO | Debian GRUB and the installer opened. Input worked from the Mac. The first run ended before partitioning. |
| ARM64 automatic ISO | The 8 GiB test disk was too small for the default atomic layout. After manual partitioning the installation completed. Debian 13.8 booted twice without an ISO. Serial login took 193.5 s and 136.4 s. The second sample showed QEMU RSS of 801,432 KiB and guest memory use of 121 MiB. The graphical and serial checks of /root/proof both returned SHA-256 568194ecbd532a6408a236fa03cff92b1a5f932df604cb52b0b8989e2adf7b12. A virtio GPU warning appeared on shutdown. |
| Unattended ARM64 on 16 GiB | A separate Android probe ran Debian 13.8.0 ARM64 netinst with preseed from 10:34 to 11:33, with no installation prompts answered. After poweroff, a disk-only cold boot reached the serial login in 159.4 seconds. QEMU RSS was 799,216 KiB. Login confirmed Debian 13.8 aarch64 with 133 MiB used and 856 MiB swap configured. The hostname copy matched the 8 GiB guest digest. The disposable probe was shut down and removed. |
| x86 and x64 | Alpine 3.25.1 installed on two independent 2 GiB disks. Both booted without ISO and mounted /dev/sda2 as ext4. An architecture marker per VM had the same SHA-256 before and after a second cold boot. DNS required a manual WLAN resolver in the guests. |
| Android and Mac consoles | The Android WebView displayed the x86 login. Mac graphical and serial input worked. |
| Android and USB browser import | A 5,271,552 byte data ISO with the three benchmark programs was imported from a Mac USB HDD using Chrome and separately through Android Downloads in the DroidVE WebView. Both copies matched SHA-256 4deea4d4a48a29df5c6bf17a5bef2da48add24687922ce01f75bf5c709d89d23. This did not exercise a physical USB SSD or a mounted NAS picker. |
| Windows 11 x64 | The Astra copy matched the Microsoft x64 digest. The first boot missed the DVD key prompt. After reset and a space key, Windows Setup appeared in about three minutes. The Android WebView accepted the locale selection by touch. After Disconnect, Chrome on the Mac operated the keyboard layout and edition selections on the same guest. Windows 11 Pro passed the hardware check. After license acceptance, the answer file partitioned the blank SATA disk. Read-only GPT inspection confirmed 300 MiB EFI, 16 MiB MSR and 65,218 MiB of basic data. Setup showed 5% at 14:11 and 25% at 14:53. The user ended this test for performance reasons. The VM, its disk and installer were removed. No disk boot or app benchmark was completed. |
| Android full screen | The original WebView ignored Full screen. Added custom-view callbacks. A separate Android test app using the same ConsoleFullscreen class entered full screen and restored normal layout on Back. The test app was then removed. On the combined APK, the Windows 11 ARM64 firmware screen filled the Android display. Back restored the toolbar and Disconnect returned to the dashboard. |
| Windows x64 media | Verified German Windows 11 26300.9457 (9,052,962,816 bytes, SHA-256 193bbde65ec84e298a1c798959489c8375ed501cf973c6d37fa52bb22ee8d43b) and Windows 10 22H2 (6,154,278,912 bytes, SHA-256 d1a41a09e9ae09631a087edf95d7f4eecab622f88b3c824d856cfea47fcc0b4c) against the Microsoft download pages on the Mac. |
| Isolated Android probe | Both Windows 11 hardware profiles launched with a separate TPM state file. Both profiles restarted with a TPM state file. State continuity inside Windows is unverified. |
| Mac USB bridge | An Alpine x64 guest wrote a marker to an external HDD. Sector SHA-256 matched on the Mac and after restart on the Astra. Disconnect blocked Resume. Reconnecting restored reads. Automatic pause was inconclusive. The .dve identity test rejected a replacement with an incorrect header. On the second USB disk, sector 64 matched on the Astra, on macOS and after another cold boot (SHA-256 5f57f5bc0c32cab29db3ce7b778965a5b25ac7bb43c0cbe6f5b05b90f04f2517). |
| Guest tools | The test guest returned all 65,536 bytes unchanged. Chrome scheduled 162,816 frames with non-silent audio from an ALSA signal. X11 clipboard text with Unicode round-tripped via the browser. Physical speaker output remains unverified. |
| Dashboard | Chrome on the Mac loaded all 13 profile selections against the Android controller. Switching Windows 11 x64 to PocketNT, selecting Debian ARM64, toggling the password field and changing NFS and iSCSI fields succeeded. |
| Catalog | From Chrome on the Mac the Alpine 3.25.1 x86 catalog entry downloaded on the main Android controller. HTTP 201 and on-device SHA-256 267606022be1de0c214b9414b787292cf1e5101952c621071a3fb735657c20af matched the Mac copy. HTTPS failed in the separate probe build. |
| Direct NFS | The first run exposed a final-sector EOF handling error. After the fix, two Alpine x64 boots over NFSv3 and a Mac file check returned SHA-256 29e59169500bd4f8a8539df11b3701b259d100a96e00da3c2ad8c21ab6714165 for sector 64. The server used ADB reverse and a dedicated 1 GiB image. |
| NFS outage | Stopping the isolated server during a guest read caused a confirmed pause after about 20 seconds. Resume without storage returned HTTP 409. After reconnecting the original export the first attempt remained paused. The next Resume completed the pending read and the marker hash matched again. Both SMB and NFS rejected a same-size substitute carrying another image ID with HTTP 409. |
| Direct iSCSI | Two cold starts using the same 1 GiB, 512-byte-sector LUN on the Mac and ADB reverse. Sector 64 matched on the host and guest both times (SHA-256 036ca17a699aad63e128ef5096599ab4a1a50baae0fb506d11fcc45db6678405). The first attempt lost the connection. The passing runs used a 120-second initiator keepalive. Before the second boot the lab target was corrected to preserve ExpCmdSN for immediate NOP-Out. An incorrect LUN image identity was rejected with HTTP 409. CHAP and hardware SAN interoperability remain untested. |
| Direct SMB | Alpine x64 on the Astra wrote a test sector on a dedicated 1 GiB image served by a Mac loopback server over ADB reverse. Both boots and the Mac returned SHA-256 cd7024ffc3b340a4ffd43d567613a454e23029f0e87a68d46fd7a93a2b19eb0d. |
| iOS | iDroid 0.14.1 loaded iOS 27.2.1. From Chrome on the Mac, Settings switched appearance to light. It persisted across an app restart and was restored to dark. Rendering artifacts were visible on some icons. |
| iPadOS | iDroid 0.14.1 on the Astra, iPad mini (6th generation), iPadOS 27.2.1 (24B156). Home appeared after about 90 seconds. Chrome on the Mac opened Settings, switched to light appearance, and confirmed the selected light setting after a full app restart. Books and Photos icons showed artifacts. The iPad test profile was deleted and the iPhone profile remained installed. |
| tvOS | iDroid 0.14.1 loaded tvOS 27.3 (24K312) for Apple TV 4K. Home appeared within 30 seconds. Chrome on the Mac opened Settings with the keyboard, switched Appearance from Dark to Light, then confirmed Light in General after restarting iDroid. The Apple TV profile was removed. iOS remained installed. |
| macOS | Standalone iDroid 0.14.1, MacBook Air, macOS 27.2.1 (26B131). 66.3 GB available at preflight. The 13.7 GB download and extraction took about 34 minutes. Login appeared in the Mac USB browser within one minute and the desktop appeared around 15:30. Chrome opened System Settings and selected Dark. After stopping and relaunching iDroid and logging back in, Chrome confirmed Dark was still selected. Only the MacBook Air profile was deleted. The iPhone 14 profile still showed installed. |
| watchOS | iDroid 0.14.1 loaded watchOS 27.2 (24S118) for Apple Watch Series 9. The watch face, app grid and Settings opened. Chrome on the Mac enabled Show Borders in Accessibility. It was still enabled after a full iDroid restart. One app icon showed artifacts. The Watch profile was deleted and the iPhone remained installed. |
| Windows 11 Pro ARM64 | Microsoft German 26300.9457, SHA-256 10cb224a54aee8022ed250da75b00cc8e614b0336d975100a0f80dbbc38ecdc2 on Mac and tablet. With virtio-gpu-pci the boot stalled. With ramfb the installer appeared in about 442 s. Mac input worked. Setup rejected the original firmware for lack of Secure Boot. Debian AAVMF 2026.11 stopped at a synchronous exception on Android. AAVMF 2025.02 with the 2026.11 Microsoft variable template loaded WinPE. Setup passed the hardware check. After interactive locale, edition and licensing steps, the answer file partitioned the blank 64 GiB NVMe disk without user input. Read-only GPT inspection confirmed a 300 MiB EFI system partition, a 16 MiB Microsoft reserved partition and a Basic data partition. DiskPart saw the 64 GiB GPT disk and a separate 504 MiB answer volume. At 12:52 the installer reached 22%. Android FullBackup reported a failed preflight size check of 92,114,783,744 bytes at 12:53:33. The host received SIGKILL in the same second. The partial Windows installation did not reach a desktop and was removed. The installer was retained temporarily on the Mac USB HDD and its SHA-256 matched again. The existing Debian shell and Gitea restarted, Gitea health passed and PRAGMA integrity_check returned ok on the database (112 tables). |
| PocketNT | PocketNT 0.3.1 reached the Windows 11 Pro ARM64 desktop. The three test programs displayed the expected digest. The Mac acknowledged the dialogs via USB. The test installation and tablet copies were removed. The subsequent dashboard file picker change still needs a device run. |

### Checking a Windows program

Choose **New Guest → Interactive session → Windows 11 apps → Check a Windows app before setup**. Choose a trusted .exe. The browser reads the DOS and PE headers locally without executing or uploading the program. ARM64 is preferred. Intel builds require translation. For managed assemblies, consult the publisher for the supported CPU and .NET runtime. The header alone cannot establish that an app will run, detect every hybrid binary or verify software authenticity.

### PocketNT single-run measurements

The binaries in scripts/windows-check were built for Windows with Go. Each processed the same 32 MiB workload with SHA-256 86508abcc826b555b24fac2fd0d3052e5dd3f72508e040433274058e6cb3bfe8. RSS is a process sample about 4.5–4.7 seconds after launch. These results measure the workload only. They do not measure launch time or establish a full VM comparison.

| Program | Workload | Go heap | RSS |
|---|---:|---:|---:|
| ARM64 | 32 ms | 1,175 KiB | 56,536 KiB |
| x64 | 172 ms | 1,197 KiB | 67,416 KiB |
| x86 | 455 ms | 1,128 KiB | 68,756 KiB |

On December 30 the user dropped further x86/x64 installations on the Astra, including Windows XP, 7 and 10. Their profiles remain available. Prefer PocketNT for compatible Windows applications. The two Linux x86 and x64 cold-boot results still apply.

The integrated runtime repeated the same 32 MiB workload, with the same digest in all three dialogs. These are separate single-run measurements from the combined APK, without a full Windows VM baseline.

| Program | Workload | Go heap |
|---|---:|---:|
| ARM64 | 31 ms | 1,175 KiB |
| x64 | 235 ms | 1,197 KiB |
| x86 | 581 ms | 1,129 KiB |

No physical NAS or USB SSD was available. XP and 7 installation media were unavailable.

See the [accepted plan](iso-vms.md) for all remaining acceptance tests.

### Windows 11 ARM64 hardware preflight on NP05J

With ANDROID_SERIAL set to the tablet, run `python3 scripts/check_android_kvm.py --windows11`. This asks the installed ARM64 QEMU for a paused KVM-only virt board with GICv3, two host vCPUs, 4096 MiB, AAVMF, private EFI variables, ramfb, a disposable sparse 64 GiB NVMe disk, USB input and a fresh TPM 2.0. No user disk, ISO or external network is connected. A successful QMP query would establish accelerator initialization only. The development UID uses the run-as domain. Verify the actual app separately.

On 1 January 2027, REDMAGICOS11.0.8_NP05J_EU advertised only protected Microdroid. Both development VM grants remained present. The TPM socket became ready, then QEMU failed KVM initialization with ENOENT on both the Windows configuration and the minimal control. No firmware or Windows code executed. No scratch directories or TPM processes remained. See board116.log and the Windows-KVM-profile recording. Repeat on a firmware exposing an authorized general-purpose VM interface before allocating Windows installation media.

### App-domain Windows 11 hardware check

Choose **New Guest → ISO virtual machine → Windows 11 ARM64 → Test Windows 11 hardware**. The authenticated controller runs its bundled QEMU with KVM only, two host vCPUs, 4096 MiB, a paused virt board, USB input, ramfb, private AAVMF variables, a fresh TPM and a 64 GiB discard-only NVMe device. It attaches no ISO, network adapter or existing guest storage. Only a matching query-kvm reply with both present and enabled counts as success. This is a hardware check, not an OS boot or a Secure Boot validation.

On 1 January 2027 the isolated Android test package ran the controller and bundled native libraries in untrusted_app on the NP05J. The production package remained running under a different UID in the same SELinux domain. The test received HTTP 422 after TPM initialization because /dev/kvm was absent. The creation button remained disabled. The disposable directory and TPM process were gone after the request. See board117.png and the Windows-11-KVM-app recording. The positive QMP parser tests use simulated responses only.

### VM package inventory and release review

A VM-enabled build needs the original pinned archives in the VM work directory as well as the prepared APK files. Run the preparation command above after updating the package lock. The collector reads the local archives, verifies their SHA-256 digests and compares uncompressed members with the files destined for the APK. It resolves Termux copyright links using the separately pinned termux-licenses package. No guest media or build-host paths are included in the report.

To review a changed VM build, generate an independent copy and inspect the differences before updating the tracked inventory.

```sh
work=$(mktemp -d)
python3 scripts/collect_vm_notices.py "${DROIDVE_WORK_DIR:-.droidve-work}/vm" "$work/notices"
diff -u scripts/vm-components.json "$work/notices/components.json"
```

The packaged inventory is assets/licenses/vm/components.json. Its file keys are APK paths. Each binary package records its download URL and digest, matching archive paths and notice filenames under assets/licenses/vm. Identical bytes can occur in multiple archives. The links table is generated by prepare_vm.py and is pinned separately in the inventory. The release checker compares the inventory to the repository copy and checks actual APK payload and notice bytes. The local test_payload.py harness mutates these entries in memory.

**Distribution review remains open.** The libdw 0.197 and qemu-system-aarch64-headless 1:11.1.4 binary packages contain no individual copyright file. The report links the matching libelf and qemu-common versions for review. Corresponding source for those packaged binaries is the upstream QEMU 11.1.4 and elfutils 0.197 archives plus the Termux patches and recipe tree pinned in `scripts/vm-sources.json`. See [Corresponding source](corresponding-source.md). The binary inventory does not include a source archive, attest to upstream ownership or cover downloaded guest operating systems. Firmware terms still need a separate review.

For the two split packages the inventory now includes upstream notice files, the pinned Termux recipe tree, patch filenames and archive hashes. Reproduce the evidence with Python 3.11 or later from the repository root.

```sh
python3 scripts/verify_vm_sources.py .droidve-work/vm-sources --fetch --export .droidve-work/source-notices > .droidve-work/source-report.json
cmp scripts/vm-sources.json .droidve-work/source-report.json
diff -rq scripts/vm-notices .droidve-work/source-notices
```

Omit --fetch to check cached inputs offline. Matching release archives and recipes do not prove which sources produced a historical binary.

Run `python3 scripts/test_vm_sources.py .droidve-work/vm-sources` after populating the cache. It compares the extracted bytes against the checked-in notices and both inventories, checks notice coverage for every matched package and verifies rejection of truncated QEMU and elfutils archives in a temporary directory.

### Interrupted iSCSI transfer on Android

Use the loopback-only gotgt testtarget2 fixture on the Mac and select the disposable test device with ANDROID_SERIAL. Build from core with `GOOS=android GOARCH=arm64 CGO_ENABLED=0 go test -c -o ../.droidve-work/controller.test ./internal/controller`. From the repository root run

```sh
python3 scripts/check_iscsi_backup.py /path/to/testtarget2 .droidve-work/controller.test --transfer
python3 scripts/check_iscsi_backup.py /path/to/testtarget2 .droidve-work/controller.test
```

Each invocation creates its own sparse 1 GiB LUN with a random identity and a 4096-byte header. The transfer test stops the target between writes at 50 MiB, checks that offline I/O fails, checks the entire backing image, restarts the fixture and explicitly opens a new connection. Android reads back 100 MiB and the host checks the full image again. The default test checks a separate read-only backup and offline restore. Allow more than 1 GiB free on the device. Both use an Android shell test process over ADB reverse. These tests cover the storage adapter, not File Browser, automatic recovery of in-flight requests or physical SAN equipment.

### Interrupted SMB and NFS transfers on Android

Use the Android controller test binary from the iSCSI instructions above. For NFS build the loopback fixture in scripts/nfs-fixture. For SMB use the disposable go-smb2 fixture supporting the Fixture share and test login in smb_rehearsal_test.go. The script starts the server on a temporary Mac loopback port and exports a new temporary directory only.

```sh
(cd scripts/nfs-fixture && go build -o ../../.droidve-work/nfs-fixture .)
python3 scripts/check_smb_disk.py --protocol NFS .droidve-work/nfs-fixture .droidve-work/controller.test
python3 scripts/check_smb_disk.py --protocol SMB /path/to/go-smb2 .droidve-work/controller.test
```

The harness takes the share offline after 50 acknowledged 1 MiB writes. Both read and write must fail before it starts a fresh server. The host checks the full image, including the header and untouched regions, at the interruption and after completion. The Android test explicitly opens the disk again, finishes the transfer and requests a second restart. Stale handles must fail. A fresh connection must read back all 100 MiB. Finally the test checks read-only media and restores a selected folder from an encrypted archive while the server is offline. This tests adapter behavior between writes. It does not simulate loss of a reply during a single write or test physical NAS hardware.
