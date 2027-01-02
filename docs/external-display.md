# External display guest output

**Experimental. Untested on hardware.** This prototype has not been run on a REDMAGIC Astra, a USB-C DisplayPort monitor, or any other physical device. Treat every step below as a first hardware check, not as a supported feature.

[Guest environments](guests.md) · [Documentation](README.md)

DroidVE can place a guest's interactive screen on a secondary display connected over USB-C DisplayPort alt mode. The tablet stays on DroidVE controls. A USB or Bluetooth keyboard and mouse can then drive the guest on the monitor.

## What the prototype does

| Guest surface | How it is shown |
| --- | --- |
| Windows 11 apps, iOS, iPadOS, macOS, watchOS, tvOS | The existing guest activity is launched on the external display with `ActivityOptions.setLaunchDisplayId`. The activity uses that display's resolution and density. |
| DroidX desktop, Linux consoles, other dashboard guest screens | `ExternalConsoleActivity` opens the same authenticated local dashboard on the external display and restores the selected guest console or desktop. |
| Display that cannot host an activity | A `Presentation` fallback is used. Web consoles load in that presentation. Native guest activities stay on the tablet and the presentation reports that the display cannot host the guest window. |

A `DisplayManager` listener watches for plug and unplug. The **Show on external display** action appears only while a live secondary display is present.

On Android 16 connected-display / desktop mode, a phone keeps its own state and starts a desktop session on the monitor. A tablet may extend one desktop across both displays, with a shared cursor. The prototype still asks for an explicit **Show on external display** action instead of moving the guest automatically.

When the monitor is unplugged, Android normally moves a secondary-display activity back to the tablet. The dashboard presentation is dismissed. Native guest chrome returns to the tablet layout.

## Limits

* No hardware run has been recorded. USB-C DisplayPort detection, activity launch, input routing and density changes are unverified.
* Guest engine activities keep the DroidVE task affinity required by the combined APK. Some Android builds may move the whole task to the monitor. The prototype then pins the dashboard back onto the tablet display.
* A presentation-only display cannot host the Windows or Apple `SurfaceView`. Those guests stay on the tablet in that fallback.
* Keyboard and mouse events go to whichever window Android focuses. Click the guest on the monitor before typing. On a tablet desktop session the cursor can cross between displays.
* Guest sharing (**Share**) still captures the tablet guest panel. Stop sharing before moving the guest if the remote viewer should not see a paused or background surface.
* This path does not add a second GPU surface, change guest resolution inside DroidX (still 1280 × 720 frames), or claim support for every USB-C hub.

## Build

Use the existing Gradle-free APK pipeline. No new library is required.

```bash
./scripts/build_core.sh
./scripts/build_runtime.sh --android
./scripts/build_apk.sh
bash scripts/test_external_display.sh
```

`scripts/test_external_display.sh` compiles `ExternalDisplays` with the desktop JDK and checks display selection, launch-versus-presentation routing, unplug fallback and guest path mapping. It does not exercise Android `DisplayManager`.

## On-device test

Use a trusted development APK, an unlocked tablet, a USB-C DisplayPort cable or hub, and a USB or Bluetooth keyboard and mouse. Keep the tablet on the local controller dashboard.

### 1. Confirm that Android sees the monitor

Connect the monitor, unlock the tablet and run:

```bash
adb devices
adb shell dumpsys display
```

Look for a second display besides `mDisplayId=0` / the built-in panel. Useful lines include `Display Id=`, `mDisplayId=`, `FLAG_PRESENTATION`, `mState=ON`, uniqueId, width, height and density. Example shape only:

```text
Display Id=2
mDisplayId=2
mBaseDisplayInfo=... real 1920 x 1080 ...
mFlags=FLAG_PRESENTATION
mState=ON
```

If `dumpsys display` still lists only the tablet panel, Android has not entered DisplayPort alt mode. Try another cable, a powered hub, or the monitor's USB-C input. The in-app **Show on external display** action stays hidden until a live secondary display exists.

Also check connected windows after a launch:

```bash
adb shell dumpsys window displays
adb shell dumpsys activity activities
```

### 2. Native Windows or Apple guest

1. Start the guest and open its console on the tablet.
2. Confirm **External** / **Show on external display** is visible in the guest bar.
3. Choose it. The monitor should show the guest. The tablet should return to the DroidVE dashboard.
4. Click the guest on the monitor, then type with the external keyboard and move the mouse or trackpad.
5. Choose **Show on tablet** on the monitor, or unplug the cable. The guest should return to the tablet without a crash. Reopening the dashboard should still work.

### 3. DroidX desktop or Linux console

1. Open the running guest's **Desktop** or **Console** tab on the tablet dashboard.
2. Choose **Show on external display** in the Android dashboard bar.
3. The monitor should load the same guest view. The tablet dashboard should stay usable.
4. Focus the monitor window and check keyboard and pointer input.
5. Unplug the monitor. The external console should close or return to the tablet, and the dashboard should remain available.

### 4. Fallback and failure cases

* Unplug while the guest is on the monitor. Confirm the tablet is usable and the guest is still running.
* Plug the monitor back in. The action should reappear. It should not move the guest until you choose it again.
* If the monitor stays blank, capture `adb shell dumpsys display`, `adb shell dumpsys window displays` and `adb logcat -d | grep -E 'External|ActivityTask|Display'`. Record whether the second display had `FLAG_PRESENTATION` and whether the guest activity appears on that display id.

Do not treat a successful compile or the desktop policy checks as hardware evidence.
