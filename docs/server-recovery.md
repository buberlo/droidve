# Back up and restore DroidVE

[Documentation](README.md) · [Choose a backup type](operations.md#choose-the-right-backup) · [Dependencies and updates](operations.md#dependencies-and-updates)

Use an encrypted copy outside the tablet. A snapshot or an incremental repository on the same tablet does not protect against loss of the device. Keep the Recovery Kit secret separately. A person holding it can decrypt the backup. Test both recovery methods before deleting any source data.

## One service

1. Stop the application and any writers. For a database-backed stack stop the front end first, then its database and cache. Preserve all three and record their connection settings.
2. Open the guest's **Snapshots** tab. Create a snapshot and download an encrypted backup. Use a unique password and the public key from a separate Recovery Kit. Do not send the kit with the archive.
3. For local incremental points choose **Incremental backups**. Choose 1–30 copies and an interval of 1–720 hours, or 0 for manual backups. The scheduler records a missed attempt if the service is running. It never silently stops a live application. The repository retains an encrypted identity and its public recipient.
4. Use **Test restore** with the password or kit secret. This requires temporary space for the extracted files. It checks the archive and guest identity without publishing or booting a guest. The weekly background check only verifies encrypted blocks. Test application behavior separately.
5. Choose **Restore copy** and a unique guest name. Supply a free port for network services. The copy starts stopped with autostart and automatic updates off. Check identity, port exposure and database endpoints before starting it. Keep replicated services such as Syncthing isolated until their device identity is resolved.
6. Verify a known record or file after restart. A successful health response alone does not establish data integrity.

Service imports allow up to 8 GiB compressed and 16 GiB expanded including extraction overhead, subject to available space. The worker reserves 512 MiB when calculating the restore budget. If an import is interrupted, check the task result and verify the source before retrying.

## Offline server archive

1. In the Android app stop all guests, integrated desktops and the server. Open **Server backup and recovery**. Use a trusted destination with enough space for the encrypted archive. Choose a destination outside the folders selected for backup. The app streams the encrypted archive to the document provider. Some providers may buffer files locally. During restore, allow space for the full expanded data and at least 512 MiB of headroom. The transferred byte count measures the encrypted stream, not the expanded size.
2. Enter the password twice and provide the Recovery Kit public key. For each mounted removable DroidVE disk folder, leave the field empty to exclude it, enter a dot to include it in full, or enter one relative folder per line. Under **Mount only**, list relative folders whose paths should be retained without copying files. For example, include `.` and enter `Movies` under **Mount only** to keep Photos and omit Movies. Match spelling and case exactly. Use up to 32 entries across all drives. Missing paths, links and conflicting selections stop the export. The selection applies to this export. After restoring, open **Server backup and recovery** and choose **Review recovered mount-only sources** to see the latest saved list. Reconnect these folders manually. For dedicated iSCSI disks see the block backup instructions below.
3. Enable **Planned migration** only for a controlled handover. Make a fresh export after the final access changes. An older archive can reactivate credentials revoked after export. This retains controller access on the destination. Keep the source offline when the replacement starts. Save the archive in the Android file picker. Treat partial exports as unusable.
4. On an empty installation choose **Restore** in the setup assistant. Enter the backup password or the kit secret. Select **Planned migration** only if it was approved during export. To keep the controller identity and pairing while invalidating all browser sessions and API tokens, select **Sign out all sessions and discard all API tokens**. This option keeps the archived admin password. If that password or device permissions have changed since export, use a fresh archive or leave migration off. Choose the trusted archive. DroidVE decrypts and checks it in temporary private storage. In **Review server backup**, check the host version, guest list, missing dependency warnings, copied files, reference-only paths and access policy. Older archives may lack a guest list. Choose **Cancel** to discard the staged copy or **Restore server** to activate it. Occupied application directories block an import.
5. For loss recovery leave migration off. Register a new administrator, trust the new certificate and authorize devices again. Review guest credentials and rotate them separately. Verify autostart, LAN ports, removable drives and pairing before restarting applications. WireGuard grants are ephemeral.
6. Restored drive files are staged under a timestamped recovered-drives directory inside private storage. No external disk is overwritten. Reconnecting physical targets and moving those files back is a separate operation. Check directory rules, launch dependencies first, and verify data from a second client.

The archive covers DroidVE's local files and settings. Android caches, scratch space, stale Unix sockets, temporary Apple quick-action, inbox and clipboard pipes, APK loader links and other apps' private storage are excluded. Test integrated runtime compatibility on the destination before retiring the source.

## Update safety

**Startup and updates** compares the service launcher to the one bundled with the installed APK. Automatic launcher installation is opt-in. When a recovery point cannot be made, the update pauses. **Approve once without backup** applies to the selected revision and only the current request. **Roll back launcher** restores the previous launcher and disables automatic updates. To recover application data use a known recovery point. Application image upgrades and irreversible database changes require a separate migration procedure.

Gitea uses its dedicated start script. For a stopped service, **Retry backup and install** saves the recovery point again, reopens its index and checks the stored blocks before replacing the launcher. If storage remains unavailable the update stays paused. The separate one-time exception expires after five minutes, applies to the specific guest and both launcher revisions, and is consumed on use. Rechecking a paused update replaces the previous approval. A worker restart also clears it.

### Gitea ARM64 compatibility patch

**Startup and updates** offers an explicit 1.23.6 to 1.23.8 binary change for the recognized ARM64 image. Both are historical releases. This narrow compatibility path does not track current upstream releases. Unknown binary hashes receive no offer. Automatic launcher settings and the one-time backup exception do not apply to binary updates.

Save an independent export, configure incremental backups and stop Gitea. Choose **Back up and install 1.23.8**. The worker downloads the pinned file from dl.gitea.com, checks its length and SHA-256, captures the stopped guest, reopens and audits the saved recovery point and verifies the staged executable before replacement. The update requires at least 1,280 MiB of free space at preflight. Actual needs depend on changed data. The service remains stopped until started. Verify login, repository contents and Git access after startup.

Starting a new application version can change the database. Use **Restore Gitea pre-update copy** while that point is retained. Restore to a new name and port. The old copy contains only changes made before the upgrade. Keep subsequent writes on the upgraded instance and reconcile them before redirecting clients. **Roll back launcher** alone cannot restore the Gitea executable or database.

### Recover after a failed launcher update

In **Startup and updates**, choose **Restore pre-update copy**. This opens the exact verified recovery point for that installation, even if a more recent scheduled backup exists. Use **Test restore** with the backup password or Recovery Kit secret. Enter a different guest name and a free port, then unlock again and select **Restore copy**. The copy starts out stopped with automatic startup and automatic updates disabled. Check its data and service before switching clients. The original remains in place.

If a service exits unexpectedly after a launcher change, open **Service failed · Review recovery**. Check **Last Error** and the logs. If the failed start may have changed a database, restore a separate copy before trying the old launcher against the modified data. The worker allows rollback of a failed guest only after the process has exited and any backup or snapshot has finished.

**Roll back launcher** disables automatic launcher updates before switching scripts. If the setting cannot be saved, both scripts stay in place. If the switch fails after saving, automatic updates remain off. Check storage and retry the rollback. Service data stays as it is. After a successful rollback the button disappears. A repeated rollback request cannot swap the failed script back into service. The recovery shortcut survives a launcher rollback while its point is retained. If the point expired or the installation had no verified backup, review **Incremental backups** or restore an independent export. The shortcut never picks a different snapshot automatically.

### Internal virtual disks

The Android restore worker preserves empty regions of internal VM disks as sparse files. The archive still describes every logical byte. Only complete zero-filled chunks in recognized internal disk images can be skipped. Ordinary files and external drive copies count at full size. The worker allows up to 256 GiB of skipped zero regions across an import. Additional regions count against the normal budget. Leave enough headroom for the filesystem and future writes by the guests. A sparse disk can grow to its full configured size.

### Immich with PostgreSQL and Redis

Stop Immich first, then its PostgreSQL and Redis services. Back up all three from this stopped state. The Immich archive alone does not include its databases.

1. Restore PostgreSQL and Redis as separate copies on free ports on the same worker. Keep the originals stopped for validation.
2. Restore the Immich backup under another name and port. Expand **Immich database connections** and select both restored copies. For an incremental restore, choose the copies in the recovery form. Make sure their stored credentials match the ones used by Immich at backup time. Selecting an original database can change live data.
3. Start the restored PostgreSQL and Redis services first, then Immich. Confirm that the originals are still stopped. Check login, metadata search and byte-for-byte downloads before switching users over.

Use a controller and worker that both support dependency selection. If either database is missing, restore the dependency first. Existing host-wide archives use the original server layout and are restored through the Android recovery assistant.

Restored Immich copies also remember the selected worker-local database IDs. Starting a copy requires both selected instances to be running with the same ports. A new PostgreSQL or Redis guest reusing the port cannot replace the original selection. Restore again with the correct dependencies if a selected guest was removed. Stop the dependent application before deleting its database.

For startup after a reboot, enable automatic startup on each dependency as well as the application. The worker starts enabled standalone services first. Immich waits up to 20 seconds for its two local TCP ports. A listening port does not guarantee that database initialization or authentication succeeded. Check application health after startup.

### Open WebUI with llama.cpp

Start the local llama.cpp server and check its guest port. Select it in **Local llama.cpp service** when creating Open WebUI. For a backup import, expand **Open WebUI model connection** and select the restored model server on the same worker. An incremental restore offers the same choice. A copy with an existing model binding requires an explicit selection. Older unbound launchers default to port 18001.

Selecting a model upgrades the original bundled launcher on the copy when necessary. A custom launcher blocks automatic remapping. The original guest is left intact. The launcher supplies the default loopback API URL. Open WebUI's saved connection settings can override it. Check those settings and request a reply from the intended model before retiring the old server.

## SMB folder backup

In **Server backup and recovery**, select **Add SMB folder** for each source. Enter the private IPv4 address, port (default 445), share and an exact relative path. A dot selects the whole share. Use a trusted, read-only account, stop writers first and save the archive outside the source. SMB signing is required. This is a file copy, not a consistent snapshot of a running database.

For example, select `Photos` with credentials and add a second entry for `Movies` with **Mount only**. Mount-only rules save the endpoint and path without connecting, so check the spelling yourself. They require no credentials. Overlapping paths on the same share are rejected. Select sibling folders explicitly rather than combining a share root with a nested exclusion. Up to 32 SMB entries are supported. Login fields are passed to the backup process over standard input and excluded from the inventory. Provide them again for each export.

Restore works offline. Each copied selection goes to a separate private `files/recovered-smb-<timestamp>-<entry>` folder, preserving the selected relative path. Review the saved mount-only list and reconnect manually. Recovery never writes to the original share.

## NFS folder backup

Choose **Add NFS folder**, enter a private IPv4 address, an absolute NFSv3 export path and a relative folder. Use a dot for the full export. Leave the port blank for RPC discovery or enter a shared mount and NFS service port. Supply nonzero numeric UID and GID for a copy. Use a trusted network and a read-only export. AUTH_SYS identities do not encrypt traffic. Stop writers before copying.

**Mount only** records the source without reading it or saving IDs. The form allows 32 combined network selections. Overlapping NFS paths on one endpoint are rejected. Only regular files and directories are supported. Restore locally under files/recovered-nfs-<timestamp>-<entry> even if the server is offline. Reconnect references manually.

## iSCSI disk backup

Choose **Add iSCSI disk** for an existing dedicated DroidVE image with 512-byte sectors. Supply the private server IPv4, target IQN, LUN (default 0), port (default 3260) and exact disk ID including the iSCSI- prefix, without .dve. **Mount only** records the target, unit and disk ID without connecting or retaining login details.

For a full copy, stop all writers on all hosts, provide the initiator IQN and optional CHAP pair, then confirm shutdown. Use a read-only target mapping on a trusted network. DroidVE does not acquire an exclusive reservation or create a live snapshot. The exporter checks the image identity and capacity before copying and rechecks the header afterwards. A header check cannot detect concurrent writes to other blocks. The archive includes every sector, including unused space and deleted data.

Restore creates a private copy under files/recovered-iscsi-<timestamp>-<disk ID>/<disk ID>.dve. Allow space for the full logical size plus the 4096-byte header even when most sectors are zero. No target is written or automatically attached. Keep the original offline if reusing the copied identity.

## Encrypted guest inventory

New DVE-HOST-1 backups index each compatible worker configuration by instance directory. Each record contains the appliance and runtime adapter, SHA-256 of the original configuration, and any bound PostgreSQL, Redis and model instance IDs. The image digest is recorded when available. CatalogueVersion is the catalogue label for a matching image digest at export time. It does not report a live application version or changes made inside the guest. The inventory excludes environment variables, launch commands and source URLs. The encrypted backup itself still contains the original settings.

Restore checks the record against the saved configuration before applying migration or device-loss policy. Older archives without a guest index remain readable. Individual guest settings files are limited to 4 MiB during export and the encrypted inventory to 64 KiB. Server backups require a stopped host.

The dashboard shows transfer progress. After an interruption, reopen **Startup and updates**. Check the cached byte count on the worker and choose **Resume, back up and install**. The count measures saved data, not verified content. If no bytes remain, the normal install button starts a fresh download. The worker requests the missing range and can restart from zero if the server ignores the range. It verifies the complete file before creating the recovery point. The download cache is outside guest backups.

During the transfer, other guests can use the backup engine. Only one Gitea patch can use the shared cache at a time. The stopped target remains reserved. Once the transfer finishes, the patch waits for any active backup before capturing and checking its own recovery point.

### Background update checks

The worker checks installed appliances against the bundled launcher catalogue on its first available minute tick and every six hours thereafter. Select an update notice in **Attention** or the guest list to open the affected application’s update controls. The Guest Status panel also shows the notice. If a launcher update pauses, fix the backup problem and choose **Retry backup and install**. The notice clears after the worker reports success. A recognized Gitea binary can also show an optional compatibility patch. These are local comparisons, not upstream release discovery. Open **Startup and updates** to refresh the check and review the details. Background checks never authorize an exception. Automatic installation covers only eligible bundled launchers on stopped guests with automatic updates enabled.

If a backup can be opened but cannot be written or verified, reopening the update dialog shows the last failure for that launcher revision while the worker remains active. Check storage access and available space before retrying. An automatic check cannot grant an exception.
