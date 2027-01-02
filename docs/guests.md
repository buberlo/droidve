# Guest environments on Android

[Documentation](README.md) · [Hardware findings](vm-testing.md#hardware-acceleration-on-the-tested-astra) · [Image Store](image-store.md)

Choose the workload first. A desktop that resembles a full operating system can run through a compatibility runtime. A separate Linux kernel can run as an Android process. Neither result proves that a hardware hypervisor is available.

## Linux services

Use **App Store** or **New Guest → Linux service** for the [server catalogue](catalogue.md). The PocketLinux-derived runtime gives each instance its own root filesystem and process context. System calls still use the host kernel. A guest shell reporting root does not give the app Android root permissions. Check actual device access before designing around privileged networking, hardware discovery or kernel modules.

## Linux desktop with its own kernel

Install **DroidX** from the Store on an ARM64 worker with 4 KiB pages. It boots Arch Linux ARM through User-Mode Linux. The guest kernel executes in userspace. This path does not require the Android app to open KVM. The Aurora desktop uses a browser display and pointer input. Change the initial root and user passwords before use. See [DroidX setup](droidx.md) for storage, the optional Wine ARM64 environment and orderly shutdown.

Wine runs compatible Windows applications inside this Linux environment. It does not boot a Windows kernel. The independent [NT executive prototype](nt-executive.md) exercises selected NT semantics with test fixtures. Its desktop preview and worker tests do not establish Windows binary compatibility for arbitrary software.

## Integrated Windows and Apple sessions

On Android choose **New Guest → Interactive session**. Use trusted installation media and review the terms shown on the device. The combined package contains runtime components. Guest system data is downloaded separately. Existing standalone PocketNT or iDroid app data remains in its original Android sandbox. Keep that installation until a separately verified migration exists.

| Selection | Demonstrated in earlier Astra development runs | Scope |
| --- | --- | --- |
| Windows 11 apps | Explorer, file exchange, an ARM64 executable and browser audio tests | PocketNT application environment. This path does not consume your Windows ISO. |
| iOS | Home, Settings, browser control, clipboard grants and restarts | Some icons showed rendering artifacts. Standalone and integrated guests have separate storage. |
| iPadOS | Files, pointer input, frame delivery and audio samples | Only the exercised apps and interactions were checked. |
| macOS | Desktop, file exchange and persistence across a restart | Large firmware and temporary extraction space are required. |
| watchOS | Watch interface, Timers, Accessibility and shutdown | A working UI does not establish support for physical watch hardware. |
| tvOS | Home, directional navigation and Settings | Streaming service compatibility was not established. |

The evidence spans different builds and profiles. See [device results](vm-testing.md) for firmware versions, exact interactions and remaining restrictions. No claim is made that these environments can all run simultaneously.

### Share a console

1. Start the intended guest locally and sign in to the dashboard from the other device.
2. Open that guest's console. Review and approve the sharing request on Android. Grant file or clipboard access only when needed.
3. Check basic navigation first. A second viewer can receive a busy response while one session is active.
4. End sharing on the tablet. Confirm that the browser no longer receives frames or input access. Close any temporary network grant separately. Stop the guest when finished.

A closed browser tab is insufficient proof that a guest has shut down. A file copied into a guest can remain there after sharing ends. Keep passwords, clipboard contents and personal files out of test recordings.

An experimental, hardware-untested path can place a guest console on a USB-C DisplayPort monitor. See [External display](external-display.md).

## ISO virtual machines and hardware limits

Use **New Guest → ISO virtual machine** for installation media. Supported import routes include the file picker, an HTTPS URL with a digest and selected catalogue entries. Review [media import and VM profiles](vm-testing.md) before allocating a disk. Matching a digest verifies the selected bytes. It does not grant Android permission to execute a custom kernel.

On the tested NP05J firmware, the app could not open KVM or the Gunyah devices. The Android virtualization interface offered protected Microdroid. Sequential Microdroid launches demonstrated that specific supported guest path. They did not supply a Windows UEFI platform or a boot path for a custom Debian kernel. The source's ISO workflow requires a compatible CPU and usable KVM. Earlier emulation experiments are historical.

For this device, use Linux services for a home server, DroidX for the separate Linux kernel, or the integrated Windows application environment for supported applications. A complete hardware-accelerated Windows 11 ARM64 VM and a hardware-accelerated Debian VM with a custom kernel remain unverified. Hardware virtualization is independent of the home-server release decision.
