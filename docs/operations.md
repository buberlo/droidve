# Operating a DroidVE server

[Documentation](README.md) · [First installation](install.md) · [Service results](catalogue.md)

This guide follows the development source at the January 2027 checkpoint. An older installation can show different controls. Check the installed version, signer and backup coverage before changing an existing system.

## Choose the role

| Situation | Action | Where the data lives |
| --- | --- | --- |
| One Android home server | Choose **Start server** | Controller state and local guest files are on this Android device. The Mac is a client. |
| More capacity on another Android device | Pair it using **Join a server** | Controller inventory stays on the server. Guest data stays on the selected worker. |
| Already using a Mac controller | Keep the current pairing until a handover is planned | Closing the Mac controller interrupts cluster management. Installing an Android controller creates a separate cluster. |
| Replacement or device loss | Use **Restore** on an empty installation | Choose the identity policy during recovery. Do not start a second copy of a live controller identity. |

A local server backup cannot collect another worker's private filesystem by implication. Protect each worker's data separately. A configuration that lists a guest is insufficient to reconstruct its root filesystem.

## Read the dashboard

* **Overview** is the shared home view. Use the inventory to select a node or guest. On a narrow display, expand the navigation menu first.
* **Edit dashboard** opens a draft. Add, move or resize widgets, then choose **Save dashboard**. The layout adapts to the available width. Favorites are shortcuts to the underlying objects. If another client saved a newer layout, review that version before reapplying local edits.
* **Attention** links to failures and pending updates. Look at the affected guest, its dependency links and the last task together. An online worker can still have stopped applications.
* **Open** displays a service inside DroidVE when the application supports embedding. **Manage** opens its controls alongside the running view. **Console** is for shell or guest interaction. A service may require a separate login.
* **Keep open** protects an inactive app view from DroidVE's own memory cleanup. Under pressure the app can drop other inactive views while services continue to run. Save drafts before switching. Android can still terminate processes.
* **Host** contains administrative tools. Use the address shown on this tablet. A loopback address belongs to the device where it is opened.

## Install a service

1. Choose **App Store**, find the service and expand its Astra test. Check the exact operation tested and the limitations in the [catalogue](catalogue.md).
2. Select the destination worker. Check space for the download, extraction, live data, temporary snapshot and a second copy. A memory target is a planning value. It does not guarantee a service will fit.
3. Review the generated name, credentials and ports. Prefer the normal service URL. Choose a raw LAN port only for a protocol and client that need it. Never reuse an administrator password for a guest.
4. Follow the task through download, verification, unpacking and startup. An image registry may throttle downloads. If the browser times out, check the guest list and task log before creating another instance.
5. Exercise a real operation from the intended client. Create a file, push a commit or query a record. Stop and start the guest and repeat the read. Keep the original until a separate restore passes the same check.

### Prove that data survives

In the console of a newly created **test** Linux shell, create a unique directory. Record the printed path.

```sh
cat /etc/os-release
sample=$(mktemp -d /root/droidve-check.XXXXXX) || exit 1
printf '%s\n' "$sample"
printf 'DroidVE persistence check\n' > "$sample/result.txt"
sha256sum "$sample/result.txt"
```

Use **Stop** and then **Start**. Open a fresh console. Substitute the actual directory printed earlier for the example below. Check the text and compare the digest.

```sh
cat /root/droidve-check.EXAMPLE/result.txt
sha256sum /root/droidve-check.EXAMPLE/result.txt
```

Stop the guest. Create a snapshot and export an encrypted backup. Restore into an independent guest and repeat the read there. A green process indicator only proves that the launcher is running. For a database, use a query through its client protocol.

## Ports and trust

| Connection | Default or example | What to check |
| --- | --- | --- |
| Dashboard | HTTPS 8443 | Compare the certificate fingerprint on the device before signing in. |
| Worker discovery | UDP 48443 | Discovery is local. Use the controller address and pairing workflow if broadcasts are unavailable. |
| Guest web proxy | Controller ports 20000–20999 by default | Use the current guest URL. The Android controller enables TLS. A CLI controller needs the corresponding proxy setting. |
| Raw application port | Per application | Distinguish the guest loopback listener from the LAN forward. Check the protocol as well as the number. |
| WireGuard | Configurable UDP port | The tunnel dashboard usually uses 10.210.77.1. Use the address and port in the active grant. |

Keep direct administration on a trusted network. For temporary access use [WireGuard](remote-access.md). Start with dashboard-only scope. Add a private /32 for a single LAN host or a subnet for broader access. The gateway supports TCP and UDP. Broadcast discovery and general internet routing are outside its scope.

A relay connection indicator measures the server's link to the relay. Verify the destination from the client. Revoke the grant, then confirm that a new request fails. Remote desktop sharing, browser authentication, API tokens and WireGuard each have their own lifetime. End each one that is no longer needed.

## Choose the right backup

| Need | Use | Verify |
| --- | --- | --- |
| Undo a service change | Stopped guest snapshot or local incremental recovery point | Open a trial restore and inspect a known record. |
| Move a single service | Encrypted service export | Restore with a unique guest name and a free port. Check every linked service. |
| Recover the whole device | Offline server archive outside the tablet | Check controller identity, inventory, credentials, app data and startup order on an empty installation. |
| Retain only a storage reference | Mount only | Reconnect the original target. The archive has no copy of that target's contents. |
| Include external contents | Explicit drive and folder selections | Check the recovered local files before writing anything back to external media. |

Store the password and the separate Recovery Kit secret away from the backup. A kit only unlocks an archive encrypted to its matching recipient. Test the chosen recovery paths before losing access to the source.

For a **planned migration**, enable the option during export, make a final archive after access changes and keep the original offline during cutover. For **device loss**, restore without migration, authorize clients again and rotate service credentials separately. See [server recovery](server-recovery.md) for exclusions, archive limits, partial transfers and external paths.

### Storage compatibility

Keep a separate copy before testing a new target. For a live disk, identify the exact target before allowing writes. For a backup, decide whether the archive should contain the files or only a reference.

| Target | Evidence on this project | What remains open |
| --- | --- | --- |
| Internal Android storage | Real service installs, encrypted exports, separate restores and data readback | Free space and provider behavior vary by device. |
| USB | Directory fixtures and a physical hard disk attached through a Mac bridge | A directly attached USB SSD on the Astra has not been qualified. |
| SMB and NFS | Android adapters spoke to disposable Mac servers through ADB reverse. Tests cut the connection after 50 MiB, checked the partial transfer and retried. | A separate NAS, its permissions and real network failure behavior need validation. |
| iSCSI | A disposable Mac loopback target exercised disk identity checks, interrupted I/O and offline recovery of a 1 GiB image. | A dedicated external target and physical failover remain unverified. |
| Replacement Android device | Separate clean installations on the same Astra exercised identity and recovery paths. | Hardware changes, vendor-specific storage and a second device remain unverified. |

See the protocol-specific [SMB](server-recovery.md#smb-folder-backup), [NFS](server-recovery.md#nfs-folder-backup) and [iSCSI](server-recovery.md#iscsi-disk-backup) procedures. If a target disappears, preserve the original disk and confirm its identity before resuming. Another volume at the same path may have different contents.

### Dependencies and updates

Start PostgreSQL and Redis before Immich. Start llama.cpp before Open WebUI. For a consistent backup, stop writers first and dependencies last. A replacement database on the old port may have the wrong instance identity. Review the dependency selection after rebuilding a stack.

The worker compares launchers with its bundled catalogue on the first available minute tick and then every six hours. **Startup and updates** shows the affected revision. Manual installation is the default. Automatic installation applies to eligible stopped guests when enabled individually. Upstream software releases, launcher changes and APK updates have different procedures.

If the recovery point fails, free space or reconnect the destination and select **Retry backup and install**. A one-time approval bypasses that protection for one request. **Roll back launcher** changes the script and disables automatic launcher installation. It does not revert application data. Follow the [update recovery procedure](server-recovery.md#update-safety) for database or binary changes.

## Troubleshooting

| Symptom | First checks |
| --- | --- |
| The Mac cannot open the dashboard | Verify that the tablet is the controller, check the current Wi-Fi address and port, then check whether the LAN isolates clients. Copy the address again after a network change. |
| The browser certificate changed | Stop before entering credentials. Check the fingerprint on the tablet. A new LAN address can trigger certificate reissue. |
| Debian installation fails on an empty controller | Check the exact ARM64 filename and checksum in Image Store. Confirm the build bundled the base or the controller has a provisioned appliance directory. An HTTP 400 alone does not identify the cause. |
| Gitea or llama.cpp fails on a fresh controller | Keep the device online and retry. The controller downloads the pinned release archive and verifies it against the signed image store. An offline or checksum error names the archive. Do not copy an unverified tarball into the appliance directory. |
| An installation looks stuck | Inspect the reported layer, bytes and task error. Allow time for retries. Before repeating, check for an existing guest and sufficient temporary disk space. |
| Service opens from Android only | Use its displayed controller URL on the Mac. Check the worker, the application login, proxy TLS, LAN scope and port conflicts. |
| A restored guest will not start | Check the restored name, ports, dependency IDs and attached storage. Keep the source stopped while testing duplicate identities. |
| The console is busy | End an existing share on Android and reauthorize the intended client. Check grant expiry and whether Android is locked. |
| An ISO appears but does not boot | Check **Host → Virtualization** on the selected device. A valid image signature does not supply KVM access. |

## Release checklist

1. Identify the exact source revision, APK hash, version code, signing certificate, device model and firmware. Keep the main app and disposable rehearsal packages separate.
2. Run each [catalogue check](catalogue.md) on the same candidate. Record the expected result, actual result, last successful step, failure reason, log and sanitized capture. Retest failed starts. A UI label cannot count as a service run.
3. Exercise encrypted service restores, offline server recovery, planned migration, loss recovery, upgrade and rollback with disposable data. Verify credentials and data before and after each transition.
4. Separate Android device results from private display tests, Mac loopback targets, LAN checks, simulated outages and real off-site access. Record which external devices were physically present.
5. Complete the uninterrupted locked 72-hour candidate run. Keep timestamped health samples. An unlocked interval or maintenance restart disqualifies that interval from the locked claim.
6. Review production signing, package origins, licenses and distribution rights. Keep signing keys, private archives, raw captures and local credentials out of version control. Review the evidence before publishing a release.
