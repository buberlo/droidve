# Set up a DroidVE home server

[Documentation](README.md) · [Operations and troubleshooting](operations.md) · [Application requirements](catalogue.md)

Use an ARM64 Android device on a trusted LAN. The APK requires Android 8 or later. Check individual runtime requirements in the Store. Keep the device charged and leave room for downloads, extracted data and backups.

## First launch

1. Install the combined DroidVE APK from the [published preview](https://github.com/buberlo/droidve/releases/tag/v0.9.11-rc.1) after checking `SHA256SUMS.txt`, or from a trusted local build. The published `v0.9.11-rc.1` APK has not been installed on the reference REDMAGIC Astra. For an existing server, back up first and update in place with the same signing identity. If Android rejects the update, stop and check the package and signer. Uninstalling can erase server data. The published preview uses a different signing identity from earlier debug builds.
2. Open **Set up your home server**. Check the server name and free storage. Select whether to start at boot. Review notifications and battery settings. Android may still stop background work.
3. Choose **Start server** to run the controller and worker on Android. **Join a server** connects a worker to an existing controller. For a replacement device, read [Server recovery](server-recovery.md) before choosing **Restore**.
4. The local dashboard signs in automatically. Anyone with access to the unlocked app can administer the server. Keep the device protected.

## Connect a browser

Copy the HTTPS address shown on the tablet with **Copy URL**. Open it in a desktop browser on Linux, Windows or macOS on the same LAN. The usual address is `https://<tablet-ip>:8443`. If Wi-Fi changes, check the address again.

Before entering credentials, compare the SHA-256 fingerprint of the browser's server certificate with **Host → Node settings → Dashboard certificate · SHA-256**. Compare every byte. If they differ, stop. The fingerprint display and setup wizard are in the newer development build. On builds without the display, use a previously verified cluster CA or manage locally until you can verify the certificate.

Sign in as `admin` with the generated password from **Host → Node settings → Copy Pass**. Keep passwords out of recordings and clear the clipboard after use.

## First service

Open the Store, review the app's test result and requirements, then install it on the local node. If Gitea or llama.cpp is missing its image, the controller downloads the pinned archive and shows progress before the guest is created. Wait for the service to become ready and open it from the dashboard. Use **Manage** for service controls. Apps may have their own accounts. Check both the service and its saved data after a restart. Keep the device online for that first download.

Keep dashboard and service ports off the public internet. See [Remote access](remote-access.md) for connectivity options and [Current test results](v1-current.md) for device limitations.

## Revoke an API token

In builds with **Host → API tokens**, match the token ID and creation date to the client you want to disconnect. Names can repeat. Choose **Revoke** and confirm. Existing consoles using that token close on the next credential check. Other tokens remain active. Update the client with a new credential before using it again. The list never shows the secret value.
