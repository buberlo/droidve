# Home server acceptance record

[Current results by application](catalogue.md) · [Latest rehearsal checkpoint](#359360--release-preview-checkpoint) · [Release checklist](operations.md#release-checklist)

Read this as a dated log. The main installation, isolated development controllers and disposable rehearsal packages have different hashes. The latest same-build results are in entries 356–360. The earlier catalogue table preserves the original references used by the evidence inventory.

**Decision on 2027-01-01 — hold release.** This is a development series on one REDMAGIC Astra NP05J running Android 16, REDMAGICOS11.0.8_NP05J_EU. The tablet is both controller and worker. The Mac runs clients and records tests. Native services share the Android app identity and must be trusted. Hardware VM isolation remains unavailable on this device. Both existing iOS environments, Debian and Gitea are outside the disposable test set.

The log names below are relative to the private test directory `.droidve-work/v1/`. The logs span development builds. A result proves only the operation listed. Run the entire matrix again on a frozen candidate before calling a service verified. The fresh-install pass on four services used the installed 0.9.7-dev APK with SHA-256 `a00a6902c717c70ef88004c6cbb8f066875af229a348c42e751ceed423326bae`. The workspace test on this build retained an unsent Gitea search field across Manage and a switch to Debian. A later development check covered an unsent issue draft. Simulated memory trimming does not establish behavior during physical memory exhaustion.

## Catalogue

| App | Observed on Astra | Evidence and limitations |
| --- | --- | --- |
| Debian | New shell, file written and read after restart, encrypted copy started | linux107.log. The original guest also passes the HTTPS shell challenge |
| Alpine | Same file and recovery checks, autostart and three incremental points | linux107.log, points100.log |
| Ubuntu | Shell and file retained across restart, encrypted copy started | linux107.log |
| Gitea | New user and repo, push, restart, login and Git HEAD matched on a different port after recovery. SQLite integrity passed on both copies | git107.log, restore107.log |
| code-server | Edited and reopened a file. Original password and file contents verified in the restored editor | code99b.log, rec106.log, code111.log |
| PostgreSQL | SCRAM connection, SQL insert and commit, value read after restart. New SCRAM session read the committed token from the restored database | filmdb98.log, db107.log, recovery105.log, db111.log |
| Redis | Authenticated SET and GET, readback after restart and identical token on the restored port | db107.log, recover99.log, db111.log |
| Mosquitto | Authenticated QoS 1 publish and subscription, retained message after restart and on a fresh subscription to the restored broker | filmdb98.log, db107.log, recover99.log, db111.log |
| Node-RED | HTTP flow before and after restart. Encrypted copy on another port returned the same flow and response. External function modules disabled and exec absent in both editors | flow99.log, recover127.log, editor143b.log. Local editor access remains trusted |
| Home Assistant | Limited. The virtual test light changed state in Chrome before and after encrypted recovery. Android restricted adapter discovery | fresh179.log, recover180.log. No physical device pairing tested |
| AdGuard Home | Allowed and blocked DNS answers over UDP and TCP on opt-in LAN port 15354, remapped recovery, HTTP 200 | dns.log, recoverB.log. Port 53 denied |
| Pi-hole | Partial. Custom loopback build passed DNS allow and deny over TCP and UDP. Admin login passed | pi191.log and pirecover191.log. Local DNS and admin login passed after encrypted restore. LAN forwarding passed separately on port 15359 (dns200.log) |
| WireGuard | TLS dashboard plus TCP and UDP to another LAN address. Revocation and automatic client failover after direct UDP interruption, then relay restart | wire99.log, relay102.log, route107.log, access233.log, access236.log, rehearse239.log. Self-hosted WSS relay and client shared one Mac. External roaming remains open |
| Nextcloud | Clean SQLite setup and exact 65,536-byte WebDAV readback before and after restart. Earlier restored file matched and HTTP redirected | fresh108.log, recovery105.log |
| Syncthing | Encrypted restore, pairing with a fresh Mac peer and three verified file transfers in alternating directions | synctest99.log, recoverB.log, sync112.log. Original test guest remained stopped during pairing |
| File Browser | 100 MiB both ways. Aborted after 2 MiB, partial file unavailable. Retry and separate password and kit recovery passed SHA-256 | interrupted100.log, secure2.log. External targets simulated separately |
| Immich | Imported two JPEGs, searched camera metadata and recovered both originals after an independent three-service restore and restart. Separate isolated ARM64 CLI quick setup verified both database connections and the API from Android and Mac | install159b.log, recover159.log, repeat162.log, photos321.log, live323.log, db326.log, photos330.log, Mac/20270101-122840-Astra Immich quick setup.webm, Mac/20270101-124131-Astra Immich quick setup.webm |
| PhotoPrism | Same two JPEGs found by camera model, restored file matched and authenticated camera search returned both photos again | filmphoto98.log, recovery105.log, photo111.log |
| Jellyfin | Passed. Direct H.264 playback and seeking after install and two encrypted restores | play193.log, recovery195.log, recovery196.log. No transcoding test |
| Navidrome | Streamed 36,023 test bytes before and after restart. Restored search and authenticated raw stream returned all 36,023 original bytes | navTest.log, recover99.log, app112.log |
| Audiobookshelf | Automatic install, MP3 byte check and position 32 after restart and encrypted restore | abs167.log, play167.log, recover167.log |
| llama.cpp | Local GGUF model generated 14 tokens and served Open WebUI. Restored model answered on a new port | llamatest99.log, fresh108.log, llamarestore109b.log |
| Open WebUI | Clean setup and two replies from the local model. Original login worked after restore | fresh108.log, restore109.log |
| Vaultwarden | Web vault saved a synthetic secure note, locked, unlocked and read it again after encrypted recovery | launch172.log, full172.log. Mac loopback TLS proxy |
| Uptime Kuma | Fresh and restored monitors reported UP, DOWN and UP for HTTP 200, 503 and 200. Encrypted restore preserved the database digest and login. The restored monitor ran on the Astra in an isolated app profile against a controlled LAN endpoint | fresh108.log, recovery105.log, isolated119.log |
| Grafana | Exact series 12, 19, 15, 24, 18 before and after restart, recovery matched, HTTP 302 | grafanaTest.log, rec106.log |

## Additional guest

[DroidX · Arch Linux ARM](droidx.md) is the 27th store entry. Its independent kernel, interactive console, disk persistence, orderly shutdown, Aurora desktop and optional Wine ARM64 editor passed in isolated Android test profiles. The original 26 app requirements remain unchanged.

## Recovery and update evidence

* The Mac used temporary USB forwarding for authenticated database and MQTT clients. Browser and DNS tests used Wi-Fi. ADB also placed fixtures and read diagnostics. The device was not rooted.
* Three encrypted Alpine points added 4,676,280, 1,260,068 and 1,260,070 bytes. A wrong credential failed. The kit restored revisions 2 and 0, and a password restored revision 1. Each copy booted and returned its expected marker. Corruption and missing blocks were tested separately using synthetic inputs.
* Nextcloud paused when no backup was available. A one-time launcher exception allowed installation. Rollback cleared automatic updates and the next attempt paused again. Gitea stayed manual. See policy103.log. Updating full application images with database migrations requires additional recipes.
* The isolated Android lab imported a synthetic host through the system picker, preserved its test grant and exported an encrypted archive. Kit recovery on the Mac discarded controller access and retained the sample. Development-signed installs 8 → 9 → 8 retained settings, test data and access. See lab105.log and cycle.log. This used Android's development downgrade facility. It does not qualify a production downgrade.
* The separate offline exercise used a scoped copy of the original Debian and Gitea host. Handover checked 9,170 guest files. Loss recovery checked 9,168 unchanged guest files and reset two configurations. See cold104.log. This excludes Apple and Windows runtime data and does not demonstrate a whole-device handover.

## Device follow-up

* The Android lab worker named Astra Lab reported its model NP05J. The App Store disabled all five known unavailable services, allowed Node-RED and selected the expected worker (store135.log and store135.png). Mixed-worker selection and the live inventory refresh used browser fixtures. The model check is a UI compatibility hint. Older workers without model telemetry can only be recognized by their original Android name.

* ARM64 runtime tests on the Astra used a loopback registry fixture under the Android shell. An interrupted package layer resumed at the next byte. An ignored Range request restarted the transfer. Invalid ranges, wrong content and repeated short responses were rejected. Token renewal and transient server errors passed separately. See runtime131.log and sim-LayerResume.log. The live Node-RED and Grafana installations started on an earlier build.

* Scheduled backup, trial restore with a recovery kit and point expiration passed in trial109.log. Six Android runtime fixture tests passed in runtime109-device.log.
* The dashboard order persisted after browser reload. The same layout showed the full web address on the tablet in both orientations. See widgets110.log and layout110-{0,1}.log. Simulated critical memory pressure left all three service checks healthy in memory110.log.
* An actual Wi-Fi interruption recovered on the same address. All three checks passed again within 0.68 s of the reconnect probe in wifi110.log. A changed address was simulated in Chrome.
* Unauthorized Apple and Windows console requests were refused in denied109.log. These checks cover rejection only.
* The diagnostic series starting 2027-01-01 01:32 UTC (soak110.jsonl) includes unlocked time and an upgrade. It began with APK SHA-256 e55715afd60959612b419fc75b2360c569c0874f59361145849417ace5774a69. Only 11 consecutive samples were locked. The separate 72-hour locked candidate run was deferred at the owner's request.

## Simulation and remaining gates

* On-device directory fixtures for USB, SMB and NFS plus a simulated iSCSI LUN returned matching 100 MiB checksums. Missing and replaced storage, late replies and disconnects were exercised separately. See sim100.log and sim-SimulatedStorageTransfer.log. Folder selection and refusal of missing or linked sources passed in folder108.log. No dedicated SSD, NAS or second tablet was available.
* A sparse file exercised the 8 GiB limit and synthetic tar headers exercised the 16 GiB check. This did not fill the tablet. The Android shell could not create the Unix socket fixture. Actual Grafana and code-server backups with stale sockets succeeded in the app after the fix. See bounds107.log and rec106.log.
* Review release signing, package origins, distribution rights, known limitations, remote console grants and lock timing, changed IP recovery, complete service restore workflows and the uninterrupted 72-hour candidate report before shipping. Keep the hardware acceleration investigation separate.
* Raw recordings live in the sibling DroidVE-Trailer directory. Reports/v1-media.md indexes the dated takes. Inspect footage for sensitive content before editing or sharing. Never publish test directories, credentials, private keys or unsanitized archives.

## APK update and rollback

On 1 January 2027 the Astra ran an in-place Android package sequence with version codes 1 → 2 → 1 → 2 under the isolated de.droidve.guilab identity. Each step verified the installed APK digest and an authenticated connection to the same approved worker. The CA and full stopped Arch guest disk retained their original SHA-256 values. The last package was stopped. See upgrade132.log and the 61.2-second Debug APK upgrade and rollback clip. The debug downgrade used adb install -r -d. This tests real Android package replacement on the existing Astra. It simulates a spare device and does not establish a production downgrade path.

Run the following on the build host with ANDROID_HOME set. Use a previously trusted APK from the same distribution channel. For an initial release, replace --previous with --signer and the independently recorded signing certificate SHA-256 fingerprint.

```sh
bash scripts/test_release.sh
python3 scripts/check_release.py candidate.apk --previous previous.apk
```

The fixture test verified a signed upgrade and rejected changed keys, a decreasing version code and an incorrect fingerprint (release133.log). The actual development artifacts were rejected (audit132.log). Both have version code 9 and a debug identity. Do not distribute either build. A production certificate change requires separate signing lineage review. A passing APK check alone says nothing about service recovery, licenses or guest isolation.

## Installation progress

The App Store and creation form display compressed layer bytes during a registry installation. The worker reports the current layer and switches to an indeterminate bar when unpacking. The numbers cover that layer alone. They reset when the registry ignores a resume request and sends the full layer again. No download URL or temporary path is included in the progress message.

On 1 January the Astra ran ARM64 fixture tests for heartbeat snapshots, transfer recovery, token renewal, transient errors and layer extraction (runtime137.log). Chrome fixtures checked the progress indicators, unpacking and clearing after completion (ui137.log). The two ongoing network installs began on an older worker. These results do not demonstrate a complete live transfer through the new UI.

### Retrying an interrupted registry install

The worker can retain compressed package layers under its private cache/layers directory. Each retry starts with a fresh guest directory. Cached data is keyed by the layer digest in the verified manifest, rehashed locally and checked against the expected size and SHA-256 before extraction. A server ignoring Range causes a restart of that layer. A corrupt partial prefix can cause the retry to fail verification. A subsequent install fetches it again. The cache accepts at most 512 MiB of retained blobs and skips entries older than 24 hours. Old entries are pruned on writes. A sudden process kill can lose the current transfer.

The Astra ran eight ARM64 test groups (runtime139.log). A synthetic compressed archive was interrupted after 17 bytes. After the failed guest directory was removed the next install resumed at byte 17. A third install used the verified full blob without another layer request. The test used a controlled source. The host backup test excluded the partial layer for both migration and device loss. Neither test establishes live upstream resume. The earlier running lab received temporary copies of the in-progress Node-RED and Grafana layers for a possible retry. Those copies are unverified until the installer has checked the complete layers.

## Console sign-out and expiry

The controller rechecks the original identity every 500 ms for browser terminal, native guest, NT scratch, VM display, serial and VM audio WebSockets. Closing the browser socket also releases the associated console lease. The disk bridge uses its own lifecycle.

* On the Astra, the isolated Android controller served a real NT scratch session to Mac Chrome. After HTTP sign-out the browser observed disconnection in 339 ms and the temporary worker exited (logout140.log, NT-Logout clip).
* In ARM64 test fixtures the actual controller used TLS and same-UID Unix sockets to exchange grants with simulated iOS, iPadOS, macOS, tvOS, watchOS and Windows panels. Every second browser received 409. Closing the simulated panel or deleting the session removed the console and file grants. Session deletion disconnected the client in 488–496 ms. Separate one-second session expiry and independent-browser checks passed (controller140.log, sim-PanelLease.log, sim-ConsoleSession.log).
* These fixtures do not exercise Android keyguard, actual Windows or Apple screen capture, or a full guest lifecycle. The physical iOS test is documented separately.

### Node-RED service drill

The isolated Astra worker installed Node-RED and served the four-node test flow. After encrypted export and recovery to a second instance on port 14423, the flow definition and GET /droidve-demo returned the expected values. The restored UI returned HTTP 200. The editor settings reported functionExternalModules false and the registered node list did not contain exec. These checks cover two editor restrictions, not a sandbox boundary. The original lab guest and the recovered copy were removed after verification.

The initial installation clip covers only the first 291 seconds. The recording browser closed while installation continued. Use 20270101-044844-Node-RED recovery.webm and 20270101-045105-Node-RED response.webm for the successful recovery and English editor takes. The visual node positions and labels were adjusted in the original lab flow after the recovery drill.

## Main Astra update on 1 January 2027

Astra NP05J retained Android and the existing development signing identity. The installed combined APK is 0.9.11-dev, version code 9, SHA-256 `5b9bc1e9e954ccfc2b6bab672353bf8b3cf9932376286c342f7cdf1c0b13e8ef`. Its controller, Linux runtime and NT worker matched the isolated Store test binaries byte for byte. This was an in-place debug update, not production release qualification.

* The scoped encrypted pre-update backup covered the two original service directories, agent identity, controller state, dashboard layout, certificates and preferences. Its trial restore matched all 9,170 regular guest files. Other runtime images were outside this backup. The update preserved the original guest IDs and screen timeout (upgrade145.log).
* The scheduled 03:57:43 UTC probe failed during maintenance. The explicit Mac check (post145.jsonl) and the next scheduled 03:58:43 UTC probe reached the controller, Debian shell and Gitea. No precise outage duration is inferred from minute sampling.
* The main dashboard reported 17 passed tests, five limited results and five failures across the 26 requested entries plus DroidX. These badges summarize development evidence, not tests of every app on the new binary. Chrome verified the filters and Node-RED details at desktop, tablet and phone widths (store146.log). The isolated browser sign-out closed the real scratch desktop in 333 ms and the temporary process ended (logout146.log).

## Setup and certificate checks after the main update

The separate setup test APK used the Android UI without the native services. The Astra displayed the setup form in both orientations and retained the start-at-boot choice across rotation (rotate147.log, Setup-lab.mp4). The test package was removed. Starting a second production controller was outside this check.

The newer combined APK built and passed signature verification (setup148apk.log). An Android shell harness ran its certificate helper against a copy of the public certificate. The SHA-256 fingerprint matched the live CA-verified dashboard certificate over Wi-Fi. Missing and malformed files produced no fingerprint (fp148.log). The new UI has not been installed over the main server or verified end to end there. The locked endurance run remains deferred.

## Tunnel certificate and endurance reporting

The updated issuer includes the WireGuard dashboard IP in new server certificates. On the Astra, a standalone Android ARM64 test generated a disposable cluster, verified its CA chain and names for 10.210.77.1 and loopback, rejected an unrelated name and confirmed the leaf survived reload (device149.log). The Mac crypto, gateway, agent and controller packages passed (tls149.log). No existing server certificate was replaced. This test did not traverse a WAN.

The locked report now requires a monotonic interval on each subsequent sample, counts power sources and identifies when a changed process, boot or installation was first observed. Four synthetic test groups include a missing interval between sampler runs and a process change across a missing observation. In the actual diagnostic log the first observation of both the changed installation and process was 03:58:43 UTC after the update. The missing observation still fails the locked run.

## Grafana service recovery on 1 January 2027

A fresh Grafana install ran on the REDMAGIC Astra under de.droidve.umllab version code 1, APK SHA-256 `9356dae95b88ea046978d5ea27c03d1fa2ac8f496d7b60f1b2e605d9c341353d`. The app ran on the tablet. Mac Chrome reached its HTTP interface through USB forwarding. The five TestData values were synthetic.

The test saved a dashboard, queried the series, stopped the source and exported a 487,753,794-byte encrypted backup. Recovery with the recovery kit created a separate guest on port 14424. The stopped database digest matched. After startup, HTTP 302 led to the login flow. Authenticated dashboard reads and queries succeeded before and after the restore. Both returned 12, 19, 15, 24 and 18. The two 1600 × 900 dashboard screenshots were byte-identical. Both disposable guests, the temporary export and the three test port forwards were removed.

Evidence: isolated129.log, recover129.log, grafana144-Create.png, grafana144-Restored.png. Mac recordings: 20270101-051115-Grafana recovery.webm, 20270101-051127-Grafana Create.webm and 20270101-051247-Grafana Restored.webm.

## LAN address refresh

The development controller checks local interface addresses every five seconds and updates the dashboard and guest TLS listeners together. Discovery checks the advertised URL on demand with a one-second cache. Explicit public URL settings take precedence. If the certificate needs a new address, the issuer keeps the CA and server key, replaces the leaf atomically and preserves the original expiry. Pairing uses the stable CA fingerprint. Compare the updated leaf fingerprint when verifying a browser manually. An incomplete CA now stops startup to avoid replacing the cluster identity.

The Astra ran two standalone ARM64 tests on loopback with **simulated** addresses. A live TLS listener accepted 192.0.2.61 after refresh. A temporary loss of addresses and reconnection preserved the new certificate. Reload retained the same identity. A missing CA key prevented further replacements. The UDP responder advertised the new URL and retained the CA fingerprint. The Mac Go suite passed across 13 packages with tests. See crypto-150.log, discovery-150.log, all150.log and Mac/20270101-051519-Address change simulation.webm. The main APK was unchanged. Real DHCP reassignment and end-to-end reconnection timing are still open.

## Launcher policies and backup pause

The Astra ran isolated ARM64 worker tests with fixture files and real recovery repositories (updates151.log). With automatic updates enabled, the Gitea launcher stayed unchanged without a repository. Once configured, it updated with one audited recovery point. Rollback restored the prior launcher and disabled automatic updates. Nextcloud retained its manual policy, previous file and zero recovery points. A separate test rejected superseded, expired and replayed one-time approvals. These fixtures did not upgrade application binaries, migrate databases or change the main Gitea server.

Chrome exercised the production maintenance dialog with a simulated unavailable repository at 360 and 1280 pixels. Retry requested a backup. Cancelling the exception made no request. Confirming it sent the latest approval and revision (ui151b.log). The corrected dialog has a theme-aware background and wrapping buttons. The Mac Go suite passed (all151.log). The Update policies and Backup pause UI simulation clips are marked as fixtures.

## Failed launcher recovery

Run `bash scripts/test_update_recovery.sh` or add `--android SERIAL` for the connected device. The script builds a temporary copy of the worker with a deliberately broken Gitea launcher. On the Astra this fixture updated a synthetic data file and exited with status 42. A subsequent capture contained the damaged data. The worker retained the earlier update point, verified it with a Recovery Kit and restored the previous script and original data to a stopped copy on port 13002. The restored script read the expected data. The source retained the failed migration. The exact point remained selectable after launcher rollback and disappeared after retention removed it.

These were isolated worker tests with synthetic service data, not a Gitea binary upgrade or Android system rollback. Chrome tested the dialog at 360 and 1280 pixels with simulated API responses. An expired point produced a warning without a fallback selection. Evidence includes host152.log, device152b.log, ui152.log and the Failed update recovery clips. No main service was replaced.

## Restored access and Apple guest files

On the Mac and Astra, TestRestoredControllerAccess created credentials in an isolated source controller, exported its encrypted archive and started HTTPS listeners for two independent restored directories. For a confirmed handover the original browser session, API token and administrator login returned HTTP 200. Loss recovery with the kit rejected all three with HTTP 401. The new administrator and new browser session received HTTP 200. Worker authentication and CA continuity held only for handover. Both modes invalidated unconsumed pairing tickets. An export without source approval refused a handover and left no published destination. See access153.log and device153.log. These are real loopback TLS requests with simulated replacement devices, not a physical two-tablet transfer.

A read-only check on the primary Astra found six Apple runtime FIFOs. A separate temporary debug APK created the same classes of pipe inside its app sandbox. TestApplePipeRecovery exported and restored the fixture, preserving a regular file with the same name and symbolic links in all five Apple guest roots. An unknown FIFO blocked export and left no partial archive. See host154.log and device154b.log. The temporary package was removed. The installed primary server and existing iOS files were left untouched. A complete offline export of the approximately 37 GiB live app directory and a boot of its restored Apple guests remain unverified.

## Streaming server archives

The Android backup dialog now transfers encrypted bytes directly between the selected document stream and the worker. It no longer stages a second encrypted archive in the app cache. Restore still stages extracted files and checks the space budget and archive integrity before activation. Providers may cache data independently. A failed export can leave a partial destination document. Discard it.

With ANDROID_HOME and ANDROID_SERIAL set, run `bash scripts/archive-check/run.sh`. On the Astra the production Java stream helper and Android ARM64 worker round-tripped 32 MiB of synthetic data using local streams in an isolated shell directory. Both transfer counters matched the archive size, the restored SHA-256 matched the source, truncated input published no destination and a simulated failing output stream left the original and restored files unchanged. See device155b.log, repeat155.log, all155.log and the Streaming server archive clips. The test did not use an external document provider, a physical SSD, a NAS or a full main installation.

## Sparse disk recovery

A read-only check on the Astra found three internal disk.raw images with 12 GiB total logical capacity and about 1.3 GiB allocated. The isolated archive-check harness exported a synthetic 1 GiB disk with writes at the beginning and across a 512 MiB boundary. With a 4 MiB restore budget the ordinary import failed without publishing a destination. The sparse import succeeded, retained the full length and matched the full SHA-256 digest. Android reported 136 KiB allocated. The live disks were not exported or modified.

The Mac tests covered incomplete input, non-aligned tails, disk size and storage limits, and unrelated paths. See sparse156.log, all156.log, device156.log and the Sparse disk recovery clip. The Android test ran the streaming helper with the new worker in a shell sandbox. The existing main APK remains unchanged.

## Disk status and reconnection

In the ISO VM manager, **Disk status** shows free and total filesystem capacity for internal storage and mounted local drives. SMB, NFS and iSCSI exports show the assigned disk size. Offline exports retain their configured size. **Reconnect** selects the protocol and original image name and clears previous credentials. Enter the endpoint and credentials again. A connected drive can still be the wrong volume for one VM. Check the VM's own status before resuming. Missing, resized or linked internal disk files now block the drive request as well as the UI action.

Astra ARM64 tests used real temporary files and filesystem capacity readings, simulated USB mount inventories and simulated SMB, NFS and iSCSI peer state. They checked mount replacement, disconnection, resizing and reconnection. Missing, truncated and symlinked internal disks were refused. Isolated Chrome tests at 360 and 1280 pixels exercised the reconnect controls with mock responses. This does not establish physical NAS, USB or accelerated boot compatibility. See device157b.log, controller157.log, ui157.log and the Disk checks and Storage reconnect simulation clips.

## Immich database selection

The standalone ARM64 worker test on the Astra restored a synthetic Immich file to a stopped copy with separate HTTP, PostgreSQL and Redis ports. Missing, swapped and unknown dependency IDs failed without publishing a copy. Source settings were unchanged (device158.log). Chrome tested the incremental and import selectors using simulated responses at 360 and 1280 pixels (ui159.log). The Mac Go suite passed after adding separate RPC methods for explicitly mapped requests so old workers reject them (all159.log).

A separate Astra lab APK, version code 3, SHA-256 `f8c73af31b126efb5f176509b1685a00a00e42d23dc1a29d4284323b994d506e`, was built before the RPC naming change. It includes the mapping logic on both sides. The isolated test of the actual three services is tracked separately from fixture results.

## Restored service startup

The standalone Astra worker fixture verified missing and stopped dependencies, blocked deletion while a simulated Immich client was active and rejected a new database instance that reused the removed instance's port. The startup-order test used two real loopback TCP listeners, simulated guest inventory and an unavailable Redis endpoint. Enabled PostgreSQL, Redis and llama.cpp entries preceded Immich and Open WebUI. Disabled services stayed excluded. See device160.log, agent160.log and all160.log. These checks cover the new worker logic in isolated binaries. The running lab APK was built before these guards and the main installation was left unchanged.

## Local model selection

The standalone Android ARM64 worker test restored an older bundled Open WebUI launcher to a separate copy configured for llama.cpp port 18123 and WebUI port 14227. The original script was unchanged. Wrong service type, a stopped model and replacement of a custom launcher were rejected. These are isolated fixtures, not a new inference run. Chrome tested the local model selector with simulated inventory at widths 360 and 1280. Mac Go tests passed. See device161.log, ui161.log and all161.log. A live inference request with the remapped application and model together remains unverified.

## Independent photo recovery on the Astra

The isolated Android lab build described above installed PostgreSQL with pgvector, Redis and Immich. After two synthetic uploads and a camera search, the test stopped all three services, exported separate encrypted snapshots and imported them with recovery keys. The new Immich instance referenced the restored dependencies on ports 14441 and 14442. With the sources stopped, login on port 14443, the AstraTestCamera query and both original JPEG byte comparisons passed twice, including after stopping and restarting the recovered services. This exercised manual group recovery within one worker. Cross-device migration and automatic group orchestration remain separate checks.

## Failed launcher replacement

The Astra ARM64 worker test forced a missing destination directory at the final rename. The old rollback launcher and recovery point marker survived the error. The initial hard-link implementation failed normal updates under Android shell permissions. The revised implementation copies the small script before replacement. The device rerun passed the forced failure, expiry and replay protection, and distinct Gitea and Nextcloud policies (device163b.log). The host Go suite passed (all163b.log). These tests use isolated service fixtures and exercise returned filesystem errors. They do not establish crash consistency after power loss.

## Audiobookshelf on the Astra

The upstream Node executable exited with status 159 even on --version. Alpine Node 26 ran but failed loading an application dependency. Node 24.24.0, ICU data, explicit local FFmpeg and FFprobe paths, the React client path and the SQLite extension restored service. Eleven packages were staged from the Mac, verified using the guest Alpine keyring and extracted with the new installer shell code. The amended launcher served HTTP 200 on /, /ping and /status in the isolated lab. A test account indexed a silent 90-second MP3, streamed identical bytes and saved position 32 using the playback session API. A new session after restart returned 32. This verifies server-side resume, not audible client playback. The worker now pins downloaded archives by SHA-256. The initial manual test was followed by the automatic install below.

The first automated test rejected four incorrectly sourced package pins at the first mismatch. After rechecking Alpine 3.24 package signatures, lab APK code 5 (SHA-256 `3df03f367a21cc614708f8a8d1d1b7c84fda6fbca36ae53dcece16f5a4ca8817`) installed a new service on port 13446 with cached OCI layers and eleven automatic package downloads. The new service passed the same stream and restart checks. An encrypted export restored with a recovery key on port 14446 accepted the test login while the source was stopped. Its audio bytes and resume position matched. These are isolated device results, not tests of the main installed APK.

Later progress reporting for packages was tested separately in Chrome at 360 and 1280 pixels with simulated worker events (ui168.log). Host tests cover corrupted downloads, cleanup and progress transitions.

## Vaultwarden on the Astra

Both the catalog and Alpine images initially crashed after the startup banner. The Alpine comparison ran with the runtime handler using the current thread stack. Its secure note survived a lock, unlock and encrypted recovery (lock171.log, recover171.log). The catalog image stayed pinned. The worker now requests the thread stack only for the managed Vaultwarden launcher. Other guests retain the existing alternate stack policy. The tests isolate the stack choice, not the precise cause of the crash.

Lab APK code 7, SHA-256 `752192ee1549600085f07852922d80c4611ea9b7aa33983c500c4a0ed2c20cab`, started the previously failing catalog guest on port 13449. Chrome used a temporary loopback HTTPS reverse proxy with its test certificate pinned. The synthetic account saved a secure note. Locking hid it and unlocking returned the expected text. The encrypted backup was imported with its recovery key on port 14449. With the source stopped, another login, lock, unlock and text comparison passed. This checks the actual web vault, not the embedded Android browser or production LAN proxy. Footage contains only status results. The main installation was unchanged.

The controller also returned HTTP 400 for an unknown catalog ID with no guest created in the isolated lab. The controller integration test checks the rejection alongside creation of an explicit custom shell.

## Home Assistant and Pi-hole recovery ports

Isolated worker tests on the Astra used fixture data (device174.log). A restored Home Assistant configuration moved from HTTP 13453 to 14453 while preserving the original and the device label. A custom HTTP block was refused. Pi-hole restored both UDP and TCP on 16604 without inheriting the optional LAN binding. Conflicts with guest ports, reserved LAN ports and out-of-range DNS ports were rejected. These checks cover snapshot recovery, not live service availability. The Mac Go suite passed (all174.log).

## Interrupted registry transfers

A per-request idle timer cancels a registry request after 90 seconds without progress. The existing bounded retry path checks the returned byte range and the full layer digest. The Astra ARM64 worker test used a loopback test registry and a 350 ms limit, deliberately stalled after three bytes, then served the remaining three bytes via HTTP 206. The client verified SHA-256 after exactly two requests (device175.log). This is a simulated transfer stall. The live Home Assistant download was already underway in the preceding lab build. Host Go tests passed (all175.log).

## Home Assistant diagnosis and ARM64 build

Python 3.14.10, SQLite and SSL started. Importing the standard PyCA 50.0.2 native binding terminated with status 159, including with the alternate ABI3 wheel. An isolated diagnostic used Alpine's 50.0.0 package to identify a second failure in adapter enumeration. On PermissionError the Home Assistant launcher now reports no discoverable interfaces. Discovery and automatic LAN device setup are not certified. A local virtual test light is still usable.

The builder verified 22 Alpine build packages with apk and 32 Rust crates against Cargo.lock. It compiled the unmodified upstream 50.0.2 source offline on the Astra using the thread-stack test runtime. The resulting wheel loaded with OpenSSL 3.5.9 and Home Assistant 2026.12.4. Chrome displayed the virtual light changing off, on, off, on (verify178.log and live179.log). The diagnostic 50.0.0 package is not bundled. See the [wheel record](../core/internal/runtime/homeassistant/README.md).

The Android worker tests installed the embedded wheel and checked the ELF type, shared libcrypto dependency and notices. Additional fixtures covered migrated HTTP storage and selection of cache entries within 512 MiB (device180.log). The previous YAML-only recovery test does not cover the current Home Assistant HTTP storage migration.

Lab APK code 9 installed Home Assistant using the stock runtime and the embedded 50.0.2 wheel in a fresh guest. One verified OCI layer was manually retained across cache eviction. Chrome on the Mac displayed all four virtual light transitions on the Astra (fresh179.log). After stopping the source, lab APK code 10 streamed 824,210,369 encrypted bytes through the Mac and imported the backup with the recovery kit. HTTP 14459 responded on loopback. Home Assistant's stable HTTP settings showed the new port with no pending trial. The restored login and four further light transitions passed with the source stopped (recover180.log).

A separate first-run test staged the worker-generated HTTP settings and the three upstream blueprint examples in a new config directory in the same disposable guest. The current launcher reached onboarding on loopback port 13459 with no pending configuration (seed181.log). This validates the generated settings separately from the fresh code 9 installation, which still used manual confirmation. The Mac Go suite passed (all181.log). Main Android installation unchanged.

## Jellyfin restore fixtures

The isolated ARM64 test on the Astra restored a simulated Jellyfin network.xml from a snapshot with HTTP port 14453. The original retained port 13453. An unrelated XML value and a comment survived unchanged. The worker refused a wildcard bind address (ports182.log). The trailer clip 20270101-070620-Jellyfin service port recovery.webm labels the test data as simulated. These checks do not establish playback, seeking or recovery of an actual media library.

On 1 January 2027 the REDMAGIC Astra ran the standalone Android ARM64 worker test binary with SHA-256 31bbbfbd9bda1c78e01057c96f173db6418c00dc544f3e427ad3457a9749c804. An absent configuration was accepted for first launch. Duplicate ports, duplicate address lists, multiple addresses, unrestricted binding, a stale port, malformed XML and oversized data were rejected without edits, as expected. The symlink check also returned an error. See ports184.log and 20270101-071009-Jellyfin configuration validation.webm. This used synthetic configurations.

The first link target also contained invalid XML, so rejection alone was inconclusive. The follow-up ARM64 test c20c399ea21ebd6d584851d385c1e59cd3b6dd3e8062b9117e22faa8168dec3f used a valid remappable target. The worker rejected the link and preserved the target byte for byte on the Astra (ports185.log, 20270101-071046-Jellyfin link target validation.webm).

## DNS test controls

The Mac simulation on 1 January 2027 intentionally returned 192.0.2.42 for both names. TestLocalDNSService rejected the two blocked-name responses over UDP and TCP. A second run accepted 192.0.2.42 for allowed.droidve.test and 0.0.0.0 for blocked.droidve.test on both transports. See sim187.log and 20270101-071659-DNS simulated control.webm. This validates the client only. No Pi-hole result is inferred.

For a real guest configure the same records and deny rule, set DVE_TEST_DNS_PORT to its loopback DNS port on the worker, and run the Android ARM64 runtime test with `-test.v -test.run '^TestLocalDNSService$'`. Require four passing subtests. A missing port skips the drill.

## Pi-hole ARM64 lab on 1 January 2027

On the REDMAGIC Astra, isolated lab APK code 10 reported the original Pi-hole guest running, but all four DNS requests were refused. FTL v6.9.1 could not create the netlink socket (base188.log and base188dns.log). The device verified 45 Alpine packages and built a modified FTL with a fixed IPv4 loopback listener. Two verified compiler packages required hard links to be materialized as regular files. FTL's integrity check passed (fullbuild188.log). Executable SHA-256 df15773334a4d913cbbc4431f175c920b88465b8248ce3565bead15c88b16eaa.

A test launcher added a local allowed record and an exact deny entry. A real Android ARM64 test client received 192.0.2.42 and 0.0.0.0 respectively over both UDP and TCP on port 15638 (trial189.log). With the packaged launcher staged manually and a private test password, the web interface returned HTTP 200 on port 13487 and the API granted a valid administrator session (live190.log). No raw LAN port was enabled. These are isolated guest tests. The subsequent packaged installation and encrypted restore are documented below. Remote gateway access still requires a check. The upstream TLS server was disabled for this build.

Trailer takes include 20270101-072300-Pi-hole ARM64 build.webm, 20270101-072526-Pi-hole DNS service.webm and 20270101-072649-Pi-hole admin login.webm. They show diagnostic output only.

## Media and DNS installation and recovery on the REDMAGIC Astra

Lab code 11 (SHA-256 4d0539aa05037cc996eaa2d8998b617f449331e6b29c3ca665aad47528bc1725) installed Pi-hole and Jellyfin into new guests through the worker. Some registry layers came from the private cache after staging on the Mac and digest verification. The guests ran locally on the tablet. Browser playback and service logins used forwarded loopback ports.

* Pi-hole logged in on HTTP 13491, accepted a deny rule and a local record via the API, and answered all four UDP/TCP queries. A 51,513,402-byte encrypted transfer to an independent guest retained the login, both settings and all four answers on DNS 16642, HTTP 14491. The source remained stopped (pi191.log, pirecover191.log). The preceding guest also passed after a restart with API-persisted configuration (restart191.log).
* Jellyfin 12.4.0 served a 45-second 1280 × 720 H.264 test pattern. The browser decoded frames at 3 and 34 seconds after seeking to 31 seconds. The client checked a byte range and the complete MP4 against SHA-256 99c9b6093aff00704b1e0c52d196a296d105511a49eb278443eef2f1dd3df6d7. The test used a Chrome video element with a Jellyfin direct stream (play193.log). The original image's network event subscription was disabled.
* A previous snapshot contained two .NET diagnostic FIFOs and failed import (recovery194.log). Lab code 12 (SHA-256 205c5b5665161bf74142f2c3c36765133d217eafc9350168234bf8e004d85a44) restored it on 14482 and a separate fresh guest on 14493. Both passed authenticated byte comparison, playback and seeking while the source guests remained stopped (recovery195.log and recovery196.log). The standalone Android shell fixture could not create a FIFO. Its legacy import and Pi-hole installer checks passed (worker195.log).
* Trailer clips include 20270101-073156-Pi-hole encrypted restore.webm, 20270101-073256-Jellyfin Astra fresh install playback.webm, 20270101-073524-Jellyfin Astra restored playback.webm and 20270101-073543-Jellyfin Astra restored playback.webm.

The same stopped Jellyfin source contained two CLR FIFOs during both snapshot checks. The old archive contained both, while the new code 12 snapshot omitted them and preserved the video (archive197.log, 20270101-073545-Jellyfin archive comparison.webm). The controller's authenticated loopback proxy returned the Pi-hole login page after a redirect and the Jellyfin public system information endpoint. Both anonymous controller requests returned HTTP 401 (proxy197c.log, 20270101-073711-Controller proxy checks.webm). This does not establish access over Wi-Fi.

The combined development APK in stack197-out has SHA-256 d93fd653b445cf383696f55826f186ab6d73947d03e9819f6e2188399db55814. APK Signature Scheme v2 and v3 verification passed. It has not been installed over the primary app. The standalone worker tests and lab builds above do not qualify this APK for release.

## Restored services over Wi-Fi on 1 January 2027

The isolated controller on the REDMAGIC Astra used its WLAN address, a separate HTTPS dashboard and two dedicated guest HTTPS ports. ADB forwarding for the test controller was removed before starting. The Mac used the lab CA for API tests and pinned the lab server public key in a disposable Chrome process. No system trust settings changed.

Lab code 13 (SHA-256 f4bdeb450e49f6ce5743a6dc98a0084a1950688dc0dd562665553735df87073f) rejected anonymous requests to both guest ports. The authenticated Pi-hole API returned the restored deny rule. Jellyfin served the exact video and requested byte range, followed by playback and seeking in Chrome (wifi198.log). The Pi-hole root returned 404 and the embedded page was blocked.

Lab code 14 (SHA-256 a617fa35f1eb9a333cd9d837a048c66965cbd947d316b47cdf16d632a727eb94) redirected authenticated Pi-hole root requests to /admin/. The dedicated HTTPS handler allowed the actual dashboard address as frame parent on that path only. Chrome opened both applications through the resource tree. After signing in separately, the test switched from the active Pi-hole dashboard to the restored Jellyfin library and back without another sign-in. Both guest frames remained mounted (record199.log, 20270101-074245-Astra WiFi workspace switching.webm). This covers HTTPS administration, not raw LAN DNS forwarding.

Code 14 repeated both anonymous 401 checks, verified authenticated Pi-hole access and repeated the video byte comparison, playback and seek over WLAN (wifi199.log, 20270101-074305-Jellyfin Astra WiFi playback.webm). The two restored guests were stopped and the Mac confirmed connection refusal on all three temporary ports. The Go suite passed (all199.log). The signed combined development APK in stack199-out has SHA-256 3a53cbdeca00569ed908bde9f9659601969663dd275b8ee7e6d352596936222d. This build was verified locally and was not installed over the primary app.

## Pi-hole LAN DNS on the REDMAGIC Astra

Lab code 15 (SHA-256 b908063f0e0815cac8ef3b116066b92eee9841c4420e3a7b6649bd4800a45928) ran Pi-hole on loopback DNS 15650 and forwarded IPv4 UDP and TCP on optional port 15359. The Mac explicitly queried that port over the home network. Before and after restart, both protocols returned 192.0.2.42 for the allowed name and 0.0.0.0 for the blocked name. After shutdown the four queries failed as expected (dns200.log, 20270101-074527-Pi-hole LAN DNS.webm). The test changed no router or system DNS settings. Standard port 53 remains unavailable. LAN exposure is opt-in. The private/loopback address check is not an authentication mechanism.

Lab code 16 (SHA-256 a7352ab91165134535eb2a972f6fcd33717fae0a034b7e799e0c1303641b3c09) refused a port already occupied by the lab controller before installation. On port 15359 the worker reported both listeners and the Mac browser verified both rows in Manage (view201c.log, 20270101-074849-Astra dns-ready.webm). Separate ARM64 fixtures confirmed that a TCP conflict releases the UDP listener and checked disabled, incomplete, active and stopped listener reports (worker201.log). The lab guests and listeners were removed. The local Go suite and agent DNS race checks passed (all201.log, race201.log).

Combined development build stack201-out SHA-256 0632f323bbb449a5455343eceb277fa10fc14d72f9bf97d04cbc45716e9bf8ad passed APK v2 and v3 signature verification. Primary installation unchanged.

### Astra recovery checks 202 and 203

Full server archives now skip transient .NET diagnostic FIFOs only under the guest rootfs/tmp path. Regular files with matching names survive. On the Astra, the isolated backup lab passed Apple and Linux server recovery and current and legacy guest backup tests with real Android FIFOs and synthetic guest data. Unrelated FIFOs still abort the archive without leaving partial output. The temporary backup lab was removed.

TestMigrationServicePolicy passed on Astra ARM64 for both password and recovery kit, each with planned handover and device loss. Simulated source, destination and USB storage verified that handover retained DNS sharing, automatic start, updates and volume grants while loss cleared them. Internal ports and folder rules survived. Only selected data was recovered and newer source bytes were untouched. This checks stored policy, not physical migration or service restart.

Evidence in v1/device202.log and v1/device203.log. The Go suite passed. Verified development APK stack203-out SHA-256 a93173e2ffd71ff3788ff4d920027a06916d76282437fd71a8d68c7f5fd61f8f. Primary installation unchanged.

### Restore budget 204

A 128 KiB budget previously accepted 64 one-byte files plus controller state. The streaming host restore now rounds regular data and populated sparse disk tails up to 4096 bytes, matching the Astra data filesystem block size. The existing per-entry allowance is separate. This estimate does not reserve free space or account for all filesystem metadata.

The Go suite passed. On the Astra, standalone ARM64 tests passed host recovery, rejection at 128 KiB with no staged or published leftovers, retry at 1 MiB with all 64 source and restored files intact, and a one-byte disk tail at 4095 and 4096 byte limits. The limit was simulated with synthetic files. Physical storage was not filled. Evidence in v1/device204.log and Mac/20270101-075508-Restore storage limits.webm (test output). No primary APK change.

### Android recovery errors 205

The Android restore worker reports exit 73 for the restore budget, ENOSPC or quota exhaustion. The app maps this status to an internal storage message explaining the 512 MiB allowance, including when the worker closes its input early. Export no longer requires a positive restore budget. Diagnostics stay outside the UI.

scripts/archive-check/run.sh passed on the Astra using isolated Android Java and Go processes. Simulated zero and 1 MiB budgets correctly classified a 32 MiB backup. Truncation did not trigger a space error. Transfer counters, interrupted output and a sparse 1 GiB disk round trip passed (136 KiB allocated). No physical storage exhaustion or visual dialog test. Evidence in v1/device205.log and Mac/20270101-075639-Android restore errors.webm (test output). Go suite passed. Verified development APK stack205-out SHA-256 3b521d29259528a65e908eff23c5abef11ab33b4e9c38c84ce3d7a5a1799e5e7. Main installation unchanged.

### Interrupted activation 206

A validated server import moves to app-private no-backup storage before the first live directory move. The pending directory preserves the handover choice and remaining entries until preferences commit. MainActivity retries on creation. DroidVeService refuses startup while activation is pending. A conflict leaves the pending stage in place for retry.

scripts/archive-check/run.sh passed on the Astra. One Android shell process halted after moving the agent directory. A second process read the handover mode, rejected an occupied module directory without changing its test bytes, resumed after fixture removal and repeated publication with all three payloads intact. This is a process interruption test with synthetic files, not a power loss or a full installed Activity and SharedPreferences lifecycle test. Evidence in v1/device206.log and Mac/20270101-075841-Interrupted server restore.webm. Verified development APK stack206-out SHA-256 062698d2b986f0a5307fe24a336df82be88fff1a6991a49f71280c16747ad69d. Primary installation unchanged.

### Installed recovery checks 207

Run bash scripts/archive-check/installed/run.sh with ANDROID_HOME and ANDROID_SERIAL set. The test builds the Android Java shell and resources under a separate ID with a temporary signature and no native modules. It refuses to replace an existing lab and checks the installed APK digest before uninstall.

The Astra passed both planned handover and loss twice with synthetic data. Three instrumentation processes staged the interruption after moving agent data, resumed through ServerRecovery on a headless MainActivity and verified persistent Android preferences and file presence in a fresh process. Only handover retained the node name, joined flag and boot setting. Both removed an obsolete preference. The OS denied virtual display launch. This test invokes resumePending directly, without verifying onCreate, visible dialogs, real credentials or boot. Evidence in v1/device207.log and v1/repeat207.log and the Android recovery across processes recording. Both temporary installations removed. Primary untouched.

## Catalogue evidence and package audit 208

[Development evidence inventory](v1-evidence.md) lists 50 private logs and 22 distinct Mac takes across the 26 applications. All selected videos decoded end to end using ffmpeg with error termination. The inventory identifies files and does not establish editorial suitability or a common build. Run `python3 scripts/catalogue_evidence.py --check` with the original private directories available. Review changes manually before updating the inventory.

The local release audit compared stack206-out against store145-out. Both are development builds. The proposed upgrade is debuggable, debug signed, named 0.9.11-dev and still uses version code 9. The baseline also fails production checks. See audit208.log. No release or installation took place.

## Non-debuggable packaging rehearsal 209

Set DROIDVE_RELEASE=1, DROIDVE_VERSION (x.y.z or x.y.z-rc.n) and DROIDVE_VERSION_CODE for signed builds. The APK builder now recompiles the core with the Android version string. Use separate output directories and provide signing credentials through the existing keystore environment. For disposable tests only, DROIDVE_REHEARSAL=1 selects de.droidve.rehearsal with separate provider authorities, task affinity and join scheme. The resulting DroidVE-rehearsal.apk cannot upgrade the main app. Never publish this fixture.

Astra installed the integrated non-debuggable rehearsal APK with a disposable signing identity. SHA-256 604135527db726344204561f5973062955e23bfbd3d7abeae3318757e89e8850 matched the installed base. PackageManager reported 1.0.0-rc.1 (10) and the installed ARM64 core reported 1.0.0-rc.1 via its version command. The package was removed and the main server PID remained unchanged. The separate signing fixture suite passed. See build209.log, sign209.log, device209.log and the Release packaging rehearsal recording. Output names were separated after the test. This is a package installation check only. No production key, in-app runtime validation or frozen candidate acceptance is implied.

## Signed upgrade and clean rollback rehearsal 210

Two full, non-debuggable rehearsal APKs used one temporary certificate on the Astra. Both passes verified the installed file hashes, the core version and PackageManager version. The first APK seeded 1 MiB of synthetic guest bytes, a controller access record and Android preferences. An in-place signed upgrade retained these. The new core exported an encrypted host archive. After removing the isolated target and installing the older APK fresh, the older core restored the archive. A new process verified all bytes, the named access record, node name, joined and boot flags and removal of the obsolete pairing ticket. The main PID stayed unchanged. Test and instrumentation packages were removed.

| Rehearsal | Code | SHA-256 |
| --- | --- | --- |
| 1.0.0-rc.1 | 10 | 8d0f6431f859ce0715ad3588bdf991587632c9de4b14b67912ec9d43f5cd382c |
| 1.0.0-rc.2 | 11 | 1984c5d1c949671b9a9db4033299249ee41d90937009341d6236feec8646ddc5 |

Evidence in build210.log, device210.log, repeat210.log and Mac/20270101-080721-Signed upgrade and recovery.webm. The two versions use the same source revision. This proves package replacement and encrypted round trip under a disposable signature, not cross-schema compatibility, real client authentication, production signing or physical device transfer. The instrumented check ran twice. The consolidated rebuild wrapper in scripts/archive-check/upgrade/run.sh requires the integrated build environment and an absolute DROIDVE_RUNTIME_DIR and has only been syntax checked.

## Restore compatibility checks 211

A regression fixture reproduced silent loss of an unknown nested API token scope on planned transfer. Full host import now validates controller state and guest configuration before publication for both transfer and loss. Unknown JSON fields, null settings and trailing values stop the import. The worker reports status 74 and the Android stream maps this to a dedicated settings error. This guard covers the two JSON structures, not arbitrary future file formats or normal server startup.

The Go suite passed. The Astra rejected ten synthetic incompatible imports with no published destination or leftover stage. The valid migration matrix passed. Android stream checks identified an unsupported token scope separately from space and truncation errors. The isolated installed Java shell passed both valid activation paths in fresh processes. No visual error dialog check or primary package change. Evidence in all211.log, device211.log, stream211.log, installed211.log and Mac/20270101-080943-Restore compatibility.webm.

## Startup compatibility 212

Startup previously accepted unknown token, worker and guest settings and null controller state. Controller startup and host restore now share state validation, including rejecting null node records. Worker startup rejects unreadable or unsupported identity and guest configurations before starting guests. An incompatible guest prevents worker startup until the matching software or compatible data is restored. The same object decoder checks guest backups, recovery points and snapshots. Planned host transfer rejects unknown worker settings. Loss recovery removes the worker identity entirely.

The local suite and Astra ARM64 startup fixtures passed, including legacy guest and empty worker objects. Planned transfer rejection and loss recovery passed on both platforms. A separate on-device read-only check accepted the running controller, worker and both original guest configurations. Only compatibility labels were logged. No in-place startup, upgrade or downtime. Evidence in all212.log, device212b.log, live212.log and Mac/20270101-081226-Worker identity and startup.webm.

## Per-guest startup isolation 213

Supersedes the worker-wide guest configuration failure in 212. An unreadable, unsupported or mismatched guest config now yields a failed inventory record without an active runtime object. The guest detail view explains the problem and omits controls. Creation and cloning require a fresh directory. Controller and worker identity errors still prevent startup.

Astra ARM64 tests with synthetic settings showed an independent host-exec shell running while the incompatible guest stayed listed without autostart. Start, delete and replacement attempts failed and the config bytes matched. This was an isolated shell test, not a restart of Debian or Gitea. A local JS fixture checked escaped error text and absence of action buttons in the detail view. Full Go suite and targeted isolation test passed. See all213.log, device213.log and the Guest startup isolation recording. The main APK was not changed.

## Gitea issue drafts and CPU sampling 214

On the installed development server, Mac Chrome opened a real Gitea new issue form in the existing test repository. Synthetic text, selection and scroll offsets matched after opening and closing Manage and switching to Debian and back. No issue was submitted. A second run loaded the new script and header locally into the existing Astra dashboard. Keep open preserved one selected view through an explicit memory trim call. After unpinning, the same call released it. Pinning does not protect against browser termination, reload, service loss or sign-out. No physical memory exhaustion or Android WebView draft test. See draft214.log, pinned214.log and the Gitea issue draft and Gitea protected draft clips.

Manage now shows guest CPU usage relative to one core, summing visible processes present in both samples. PID reuse, missing samples and process ancestry have separate checks. An isolated Astra ARM64 process measured 99.3 percent under load. This is separate from the Mac view test. Live Gitea CPU telemetry in an updated APK remains to be verified. See device214.log. The first suite run missed output from the fakeroot mock. Two targeted runs and the full repeat passed (repeat214.log). Primary APK unchanged.

## Gitea worker tunnel and live CPU 216

Astra lab APK code 18 SHA-256 f675932cf87f1ee083a44d3d6c05fddc36331f4a2cc928a45943aa7730fea353. The previous RPC proxy returned Gitea SAMEORIGIN alone and Chrome rejected the embedded page. Local and RPC paths now append the same narrowly scoped frame policy for Gitea using the listening address and configured HTTPS dashboard port. Existing CSP and X-Frame-Options remain in place. The Go suite passed including IPv4, IPv6, DENY and missing port coverage.

An isolated Astra worker and controller communicated over the tablet WLAN address. Chrome on the Mac reached the dashboard through a local CONNECT tunnel and Gitea through an ADB-forwarded loopback TLS proxy. The page rendered and Manage displayed 1.0, 16.6, 18.5 and 0.0 percent as test requests started and ended. This verifies live worker measurements and the RPC browser path, not separate physical hosts or an Android WebView. The temporary guest was removed, lab stopped and ADB forward released. Evidence in git215.log, view216.log, manage215.png, all216.log and Mac/20270101-082419-Astra Gitea CPU.webm (decoded successfully).

## Gitea first administrator 217

Astra lab APK code 19 SHA-256 2c3aefbf3441e6b83eaf4ef210015661184ae04c54285aad75026e586e7e4e1d. New Gitea installations require an owner password and use the bundled launcher even with an older appliance image. Before the web process starts, the launcher migrates the database, creates server-admin and removes the mode 0600 bootstrap file. Gitea CLI receives the password as a transient argument within the trusted runtime. Existing app.ini files and accounts are not migrated automatically.

The isolated Astra API rejected missing credentials and raw LAN forwarding. A new Gitea server authenticated its administrator over the ADB-forwarded TLS proxy before and after restart. Public sign-up was disabled. The bootstrap file was absent and the test password was absent from serialized guest config and inventory. Test guest removed, forward released and lab stopped. Go suite and separate TestGiteaBootstrap passed. Evidence in device217.log, all217.log and Mac/20270101-082633-Gitea administrator setup.webm. This was an API installation, not an interactive form test.

## Gitea interactive installation 218

The Gitea-specific port assignment previously replaced the complete environment after the user entered a password. The API correctly refused the incomplete request. The form now submits the owner password and Gitea port together. Chrome regression scripts/check_gitea_form.py exercises the actual form. scripts/check_service_ui.py now tests the current limited Pi-hole result and uses a synthetic incompatible app for host filtering.

Astra isolated lab code 20 SHA-256 cdde95459a542334724f1fc4586d9f6e96e5727b1db86fd5b2e3c1b9617dd429. Mac Chrome installed two new servers from App Store via the dashboard on the Astra. Both accepted interactive owner sign-in and displayed Manage. The first run resumed after a test selector waited for a hidden dialog to become visible. The second run completed uninterrupted and verified the password field cleared. HTTPS used a local CONNECT tunnel and ADB forwarding for the guest ports. No main APK or original guest changes. Test guests, temporary password and forwards removed. Go and Chrome suites passed. Evidence in store218d.log, store218e.log, all218.log and ui218.log. The Gitea store setup clip shows the empty form on build 19. Owner dashboard and repeat dashboard clips show build 20. Credential entry and authentication excluded.

## Interrupted Gitea owner setup 219

On the isolated Astra lab (code 20), a test launcher deliberately exited after creating the administrator and before removing .initial. The previous launcher then failed with a duplicate user error. The revised launcher queries the administrator list before account creation. It resumes for the expected single active server-admin record, without resetting its password. This relies on the bundled Gitea CLI table format. Existing installations without the bootstrap file skip this step.

The updated launcher was copied directly into two disposable lab guests before testing. Both interrupted and clean installation accepted the original credentials before and after restart, had no public sign-up form and removed the bootstrap file. The primary server was unchanged. The local shell fixtures covered inactive, mismatched and multiple administrators plus an unknown table format. Go suite passed. See interrupt219.log, device219.log, fresh219.log, all219.log and the Gitea interrupted setup recording. This simulates an interruption at a fixed point, not power loss.

## Mixed-version Gitea deployment 220

Astra isolated lab code 21 SHA-256 33061e205c8e8eb827b328cfb31b782d75b0d392f9fab3636324793fbceedef6. The new controller requires GITEA_OWNER_SETUP on the current WebSocket before dispatching a Gitea creation request. This prevents a pre-bootstrap worker from persisting the initial password as an ordinary guest environment variable. The store explains why installation is unavailable and selects a compatible online worker when possible. Existing guests remain manageable. Upgrade both components before provisioning.

With the earlier 216 ARM64 worker, the API rejected creation without adding an instance and the browser disabled Gitea while keeping Debian available. With the current worker, Mac Chrome completed installation, owner login and Manage through the forwarded HTTPS lab proxy. Both runs used one Astra. A local connection-replacement test checked late and withdrawn capabilities. Temporary guest removed and lab stopped. See legacy220b.log, current220.log, store220.log, ui220.log, all220.log and Gitea old worker, current worker and current owner clips.

## Rebuilt upgrade rehearsal 221

The consolidated scripts/archive-check/upgrade/run.sh completed end to end on the Astra with the current source, including mixed-version capability checks in the compiled controller. This supersedes the earlier syntax-only wrapper result. Android installed temporary non-debuggable fixtures in the isolated rehearsal package, upgraded, exported an encrypted archive, then restored it on a clean installation of the previous fixture. Data, named access record and preferences matched in a fresh process. Both fixtures share the same source schema and temporary certificate. This does not establish production signer continuity or authentication with a real client.

- Code 10 SHA-256 f08e495fa366e1633702fda844f0403f50c43e614b28c65b0a0cc4eaf825f7ed
- Code 11 SHA-256 da10689cecc69f795b5fd3fe43b19b6931e06ab7803b3b4fa039641ef6adb44a

Evidence in rehearse221.log, record221.log and the Upgrade and restore checks recording. Test installs and temporary outputs were removed. The main PID stayed unchanged.

Historical staging files were discarded only after comparing their contents with retained signed APK entries (clean221.log). The builder now drops staging libraries and unsigned packages after verification and retains the compiled classes for instrumentation. Set DROIDVE_KEEP_STAGING=1 to retain those staging outputs. The resulting build/apk working directory measured 66 MiB compared with 787 MiB previously.

### 222 — Live access after migration on Astra

The disposable signed upgrade test now starts the packaged controller on loopback with HTTPS. It trusts the lab CA and checks its fingerprint. A real login issues a Secure, HttpOnly cookie and a separate API token. Both original credentials accessed cluster resources after the in-place update, export, planned restore into a fresh older package and another cold start. Invalid bearer tokens returned 401 throughout.

In a simulated device loss on the same Astra, the restored state had no prior admin password hash or API grants. The CA changed. The previous password, cookie and API token each returned 401. A replacement administrator logged in successfully. Both rehearsal packages were removed and the main server PID stayed unchanged.

The two APKs share source and use disposable signing keys. These are synthetic data and version transitions on one physical device. Cross-device migration, actual historical-release compatibility and locked endurance remain separate acceptance checks.

* rc.1 SHA-256 ed94b79ea70ac72ab43765c1f79e62b9f1a368c3cd14e50146909182a9357f0a
* rc.2 SHA-256 deadc60bb77d83d6e96c11626995bd80b175666e088e15749acac3d669423a84
* Evidence in rehearse222.log and record222.log. The Mac recording 20270101-084440-Live access after migration.webm shows the filtered live test events for 26 seconds.

### 223 — Release payload audit

Run `python3 scripts/test_payload.py integrated.apk` on the build host, then use `scripts/check_release.py` with a trusted signing fingerprint or prior APK. The check regenerates Go notices and component metadata from the packaged core, so it requires the matching toolchain and cached dependencies for each inspected package. If a prior build used a different toolchain, verify it in its own build environment. Missing evidence leaves the release on hold.

The rc.2 rehearsal payload passed. Seven simulated changes were detected on the Mac, covering the Go manifest and notices, UML source metadata, kernel and stub, and missing Apple and Windows terms. Empty signed packages are now refused. Matching embedded hashes demonstrate consistency only. The audit cannot establish source authenticity, complete native dependency coverage or redistribution rights.

ADB returned SHA-256 5b9bc1e9e954ccfc2b6bab672353bf8b3cf9932376286c342f7cdf1c0b13e8ef for the installed Astra package. Its matching local APK passed the payload checks but remains debuggable, debug signed, versioned 0.9.11-dev and without a confirmed production signer. No installation changed.

Evidence in release223.log and record223.log. Mac/20270101-084646-Release payload audit.webm records the simulated changes only.

### 224–225 — Individual API token revocation

The controller lists only IDs, names and creation times at GET /api/v1/auth/tokens. DELETE /api/v1/auth/tokens/{id} persists revocation before acknowledging it. WebSockets retain their original credential identity even when a secondary credential resolves to the same user. The Host menu now offers API tokens with ID-specific confirmation.

On the Astra an isolated ARM64 test controller used TLS echo consoles. Revocation disconnected the selected socket in 494 ms and a second same-name token stayed connected. Revocation survived reopening the store. Logout closed in 496 ms and a one-second expiry closed in 996 ms. These are simulated console endpoints, not keyguard measurements. Local controller and store tests passed (local224.log, record224.log).

Mac Chrome used USB forwarding to a separate ARM64 controller on the Astra. Cancelling preserved both records. Confirming removed only the selected ID. Reopening showed the other record. Independent requests returned HTTP 401 and 200 respectively (ui225.log). The temporary controller, directory and forwarding were removed. The main APK remains unchanged. Recordings are indexed under Console access revocation and API token controls.

### 226 — Access changes after offline export

A planned transfer preserves the snapshot of access at export. An old archive restored without reset accepted both a session and an API token revoked after export. A fresh export after revocation rejected both. Android now warns about stale grants and offers a migration-only reset of all sessions and API tokens. Use loss mode if the old password or device grants are no longer trusted.

On the Astra, the isolated ARM64 backup test restored the old archive using the password and separately the Recovery Kit. Both selective resets rejected the two credentials, preserved the certificate fixture and verified the archived administrator password. Loss recovery rejected both credentials, dropped the certificate fixture and rejected the password. These are encrypted synthetic archives tested on one device. The Java dialog compiled but was not exercised in the main installation. The local serverbackup suite passed.

Evidence in local226.log and record226.log. Mac/20270101-085219-Offline migration and access.webm shows the filtered run.

### 227 — Selective reset in signed Android packages

On the Astra, the isolated instrumentation toggled the actual Android recovery checkboxes on the UI thread in an unattached form. It checked the default, warning visibility, clearing the selection when transfer was disabled, and sent the resulting settings through the packaged restore process. After transaction recovery and again in a separate process, the original session cookie and API token returned HTTP 401. The original password still worked. The CA digest, joined preference, node name and synthetic guest bytes matched. Full loss recovery and ordinary transfer also passed. The main PID was unchanged. Test packages and disposable signing keys were removed.

This checks the Android controls and controller together. It does not exercise the visible file picker, physical device replacement or live worker reconnection. These are development rehearsals. The second build includes the extracted AccessOptions control group.

* rc.1 fixture 8ea978964c1a225f6cb25243690fab5828902e729b0f352a68c58190cd7642fb
* rc.2 fixture e9706022dcb1a2ec4716a93e9a9406d02cdccb2086a2c7109cea20310868c707
* rehearse227.log, record227.log and Mac/20270101-085435-Selective migration reset.webm (filtered test events).

### 228 — Candidate identity and build storage

The locked report requires an independent APK SHA-256. Sampling checks base APK metadata every interval and hashes the installed file at both ends and every 60 intervals. Three diagnostic observations on the Astra matched the installed 5b9bc1e9 development build at both checkpoints. Five synthetic report tests passed, including missing and mismatched digest evidence. This does not qualify the existing unlocked diagnostic series. See record228.log and Mac/20270101-085810-Candidate identity checks.webm.

The integrated builder now validates the unsigned ZIP before dropping packaged staging files, then checks alignment before dropping the unsigned APK. The new development APK 11b936447c5f2e2df0957c66a2d181a078f5d8547a4b1acbbc91536ab61bdeed passed signature, module and payload checks on the Mac (build228.log and payload228.log). It was not installed. The UML lab builder now also removes unsigned copies after signature and package verification unless DROIDVE_KEEP_STAGING=1. That last script change was syntax checked only.

35 matching output pairs retained independent paths with APFS clones. No material free space gain was observed from cloning. Fourteen unsigned lab intermediates totalling 416.5 MiB were removed after matching their entries to retained signature-verified APKs (clone228.log and labcopies228.log).

### 229 — WireGuard TCP half-close

A service that responds only after request EOF returned an empty reply through the old gateway (before229.log). Both the gateway and optional CONNECT client now forward a clean TCP half-close while keeping the response direction open. A half-open flow without progress is closed after one to two one-minute ticks. Gateway cancellation still closes both connections immediately.

On the Astra, two isolated ARM64 test binaries passed a real local WireGuard peer and revocation test, the response-after-EOF test, and buffered request tests with active or abandoned response streams. The buffered tests used 250 ms ticks. Local race checks passed for the gateway, stream bridge and client. These loopback tests do not establish off-site roaming or external relay performance. No network settings or installed APK changed.

Evidence in race229.log, record229.log and Mac/20270101-090036-WireGuard response delivery.webm.

### 230–231 — WireGuard UDP subscriptions

A single subscription followed by one event every five seconds lost event 12 on the previous gateway in a Mac loopback test. Separate per-direction read timeouts expired the quiet side despite incoming traffic. The gateway now refreshes both deadlines on each packet. Empty UDP datagrams are forwarded.

The isolated Astra ARM64 WireGuard test received all 14 events over 65 seconds with the production one-minute timeout. A further datagram was not delivered during the 500 ms observation after revocation. A second Astra test using UDP sockets in both directions passed empty and nonempty packets and released the mapping after inactivity with a shortened 350 ms limit. The TCP peer and half-close tests passed again. The local gateway race suite passed twice.

Reproduce the slow case from core with `DVE_LONG_UDP=1 go test -count=1 -v ./internal/gateway -run '^TestOneWayUDP$'`. These local tunnel and socket checks do not cover roaming over an external network. The main APK was not changed. Evidence in before230.log, race230.log, record230.log and record231.log. The Mac clips are WireGuard UDP subscription and WireGuard transport checks.

### 232–233 — Dual-path access and revocation

The optional client accepts -dashboard-port for HTTPS probing and CONNECT routing, defaulting to 8443. The Mac used 38232 with an isolated ARM64 controller on the Astra. Management used USB forwarding and the lab CA. WireGuard used Wi-Fi. A TCP test service on the Mac answered a random challenge only after request EOF.

Dashboard TLS and the LAN challenge passed directly, after interrupting the direct UDP path and switching to the self-hosted relay, and again after restarting that relay. The proxy denied an unrelated destination. After revocation both tunnel destinations were unavailable. Independent HTTPS and TCP checks still succeeded. The first run logged an accept error at listener shutdown. The repeat joined the listener cleanly. The lab controller, forwarding and temporary directory were removed.

The relay, client and challenge service shared a Mac. This proves local path switching and LAN forwarding with a controlled interruption. External roaming and an independently hosted relay remain open. No primary installation or Android Wi-Fi settings changed. Evidence in test232.log, access232.log and access233.log. See Mac/20270101-090539-WireGuard failover and revocation.webm.

* ARM64 controller 23c2ef8092a858707711c6826e2b9da2de03adfeb7e1ea52c69b0a63378e59c4
* Mac client 25b7e5ba6f12648e4bd90403c8cc98eeed6ab5f34d6d595ce6373b5b7fec4c46
* Mac relay c1d54e17548f3144bf317df2e26a838827b96f588f3b1b50af2cc5d6cd0f46ba

### 234–235 — WireGuard dashboard controls

An isolated ARM64 controller on the Astra served the web UI to Mac Chrome over USB forwarding. The initial attempt exposed missing Store navigation without a worker. The resource tree now includes the Store in this mode, and Host → Remote access opens the same controls directly.

The Store test checked the countdown, actual dashboard port 38234, collapsed client configuration, disconnection of the real Mac relay and automatic status recovery after restart. A second session replaced the grant before the old panel refreshed. The conditional DELETE received HTTP 412 and the new peer remained authorized until revoked from the refreshed panel. The Host menu test confirmed that an independent revocation returns the open panel to setup. The legacy API still supports unconditional DELETE. This test did not wait for natural expiry or use an external network.

Evidence in ui234b.log, ui235.log and test234.log. Mac clips Live WireGuard status and Host remote access. No key entry was recorded.

### 236 — Temporary remote access expiry

Host → Remote access offers 1, 5, 15, 30 and 60 minutes. The controller accepts whole minutes from 1 to 60 and defaults to an hour for existing clients. It reports remaining seconds for the browser countdown and revokes peer access before waiting for relay shutdown.

Mac Chrome selected one minute on an isolated Astra ARM64 controller (SHA-256 cd0e5a50902fc944f73b028f0f099af9eb5b6598e2e9133c6bf5993f995903d3). Both dashboard HTTPS and a TCP challenge on the Mac worked directly and over the relay after controlled direct path interruption. With no manual revocation, polling observed inactive access and disconnected relay 61.3 seconds after clicking Enable. This includes request and polling delays. The browser returned to setup. Both targets were unreachable through the tunnel and still answered independent control requests. The lab was removed. Local controller, gateway, relay and client suites passed.

Evidence in test236.log, access236.log and Mac/20270101-091041-WireGuard automatic expiry.webm (filtered events only). Same WLAN, Mac-hosted relay. This does not cover external roaming, Android deep sleep or the full one-hour duration.

### 237–238 — Suspend-aware WireGuard expiry

Android and Linux measure the grant against CLOCK_BOOTTIME in addition to the Go timer. The gateway checks both directions before forwarding packets and checks new bridges. The controller checks again during status requests and at least once per scheduled second while running. The access lifetime starts before peer activation so that relay setup consumes part of the grant. An unreadable elapsed clock, a reading before the initial timestamp or an expired deadline invalidates the grant. Local UML networking does not use this grant.

Two isolated ARM64 test binaries (Linux and Android) ran on the Astra. Each passed real local WireGuard UDP traffic before an injected one-hour-plus-one-second offset. The first subsequent inbound and outbound datagrams in independent tests were denied and the gateway context was cancelled. Clock error, rollback before start, deadline equality and non-reactivation checks passed. The Android binary SHA-256 was 543206b6658e55f9573c7f1ea1367dc001c8ae8842a1726714bd45763d69e60f. Sleep was simulated. No actual suspend, lock or wall-clock adjustment was performed. These tests run under the shell UID and do not qualify the installed APK.

Evidence in record237.log, record238.log, race237.log and check238.log. Mac recordings WireGuard suspend simulation and Android tunnel expiry.

### 239 — WireGuard in the signed Android application sandbox

A regular non-debuggable rehearsal APK launched its bundled Android controller from instrumentation on the Astra. The Mac used a disposable client peer, verified the HTTPS certificate at the tunnel dashboard address and received matching TCP and UDP challenges over Wi-Fi. Only the Mac /32 was routed in addition to the dashboard. After the one-minute grant expired all three tunnel probes failed while the APK still served authenticated local requests. ADB was used for installation and orchestration. The test did not require a separate shell controller.

The same run passed upgrade, approved transfer to a fresh older package, selective reset, reopening and loss recovery. Both disposable packages and signing material were removed. The main PID stayed unchanged. The two test versions use development source and a disposable signer. This run does not cover an external network, relay, physical suspend or production signing.

* rc.1 b17434ddf3249449fc24a1f5f47424f481f95067a9c086a78329c4a92b2002d1
* rc.2 f7d7a9c1a48cf2400084ec494800fe798aeb2495e53e7c6d26b93a89f33932f7
* build239.log, payload239.log, local239.log, rehearse239.log and record239.log. Mac/20270101-091649-Signed APK tunnel expiry.webm shows filtered test events.

### 240 — Mount-only folder rules

The Android backup form accepts per-drive path-only rules alongside folder inclusions. The archive stores volume IDs and relative paths in its encrypted inventory and a timestamped recovery list. The Android review button shows the latest list without automatically reattaching a drive. The form and review code compiled against Android 35. Visible interaction remains untested.

The Astra ran the Android ARM64 backup test binary using two simulated removable directories. A whole-drive rule included Photos and Movies2 but omitted Movies. The other volume's Movies folder was retained. Recovery Kit restore succeeded after moving the source offline and preserved the excluded folder reference. Missing, wrongly capitalized, linked, unsafe and conflicting paths were rejected. Existing folder and migration policy tests passed on device, and the full local serverbackup suite passed. No physical removable media or network storage was exercised. The UI currently enumerates removable DroidVE disk folders only.

Evidence in local240.log and record240.log. Mac/20270101-092134-Selective drive recovery.webm records the simulated storage checks.

### 241–242 — Signed SMB protocol and server restart

The Astra ran the isolated ARM64 controller test binary 442ba9a348d6f9a0ef0ea91c5b6e4b57689fe1f1f754dbabede0c1d680ee244d as the shell user. The Mac hosted a temporary loopback go-smb2 server with advertising and guest access disabled. ADB reverse carried real SMB requests with message signing required. The fixture used a fresh sparse 1 GiB disk and synthetic media bytes. No existing share or user data was used.

The client checked the disk header and capacity, wrote and flushed 100 distinct 1 MiB blocks, then the harness restarted the server. Reads and writes through the old handle failed. A new connection verified every block and read the separate media sample read-only. The Mac independently compared every block before removing the fixture. The test did not mount a physical NAS, boot an ISO, test Android app permissions or exercise network folder backup.

Reproduce with ANDROID_SERIAL set, a trusted local macos-fuse-t/go-smb2 server binary (tested revision 277a93004112) and a controller test binary built from core with `GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go test -c -o /tmp/controller.test ./internal/controller`. From the project root run `python3 scripts/check_smb_disk.py /path/to/go-smb2 /tmp/controller.test`.

Evidence in smb241.log, record242.log, local242.log and the Mac clip SMB reconnect and recovery.

### 243–244 — SMB folder export and offline recovery

Both the Linux ARM64 and Android ARM64 test binaries ran on the Astra using the shell UID. The signed SMB test now includes an encrypted server export with Photos selected and Movies stored by reference. After the Mac stopped the loopback SMB server, the Recovery Kit restored all 512 KiB at Photos/Trip/sample.bin. The file count and inventory matched. The 100 MiB disk disconnect drill also passed. Android binary SHA-256 54f558f1e2dbbc9c5a97fd2674bf10c62db5ec8526664122c4c1135abca80371.

The disposable Android instrumentation package exercised the actual form controls off-screen, including credential removal and rejection of empty login fields. Both restore interruption sequences passed. Local controller and serverbackup suites passed including overlap rejection before dialing and credential-free references. This is separate evidence for the UI and transport. A visible full APK export to a document provider and a physical NAS remain unverified.

Evidence in record243.log, record244.log, ui244.log and local244.log. Mac clips SMB offline folder restore and Android SMB backup and restore.

## 245–246 · NFS backup and offline restore

Astra Android ARM64 test binary over ADB reverse to a disposable Mac loopback NFSv3 fixture. Take 245 failed on nested paths with a relative fixture root. Using an absolute fixture root fixed the local reproducer. Take 246 passed 100 MiB writes, stale handle rejection after restart, full readback, host comparison and read-only media. With the server stopped, Recovery Kit restore matched the nested 512 KiB photo byte for byte and retained only the Movies reference. Separate Android instrumentation checked numeric IDs, automatic port selection and mount-only omission in the form. Both recovery interruption sequences passed. Evidence in record245.log, record246.log and ui245.log. Mac recording 20270101-093447-Android NFS backup and restore.webm shows test output. Physical NAS, RPC discovery and end-to-end file picker export remain unverified.

Build the loopback helper inside scripts/nfs-fixture with go build. Pass its path and the Android controller test binary to scripts/check_smb_disk.py with --protocol NFS and ANDROID_SERIAL set to the intended test device.

## 247 · iSCSI full disk recovery

The Android ARM64 test on Astra used a disposable Mac loopback gotgt target over ADB reverse. A wrong disk ID failed before copying. The correct export read the entire 1 GiB image and its 4096-byte header. The harness terminated the target before Recovery Kit restore and compared SHA-256 across the full restored file against the original. The host independently verified the source was unchanged. Test duration 74.41 s. The synthetic source contained mostly zeros with random data in each MiB and the last sector. This is not a throughput benchmark.

Separate off-screen Android instrumentation tested shutdown confirmation, default LUN and port, partial CHAP rejection and removal of credentials for reference-only rules. Both recovery interruption sequences passed. Local controller and serverbackup suites passed. No primary APK upgrade, physical NAS, live CHAP negotiation, concurrent writer test or visible document picker flow. The confirmation relies on the operator to stop writers.

Evidence in record247.log, ui247.log and local247.log. Mac test-output recording 20270101-093823-Android iSCSI backup and restore.webm. Use scripts/check_iscsi_backup.py with the local loopback-only gotgt testtarget2 fixture and an Android controller test binary.

## 248–250 · Android Downloads provider and interrupted restore

Astra, isolated signed instrumentation APK SHA-256 c1d62497f7408b2450a57d7f3ded667b94879c33d8a2d2317f189fbf356bc40d. Run scripts/archive-check/installed/provider.py with the project JDK, SDK and ANDROID_SERIAL. Take 248 failed before installation because the JDK path was wrong. Take 249 tested transfer. Take 250 added collision protection and recovery across instrumentation processes.

The installed ARM64 core encrypted synthetic controller state and a 2 MiB selection from a loopback NFS fixture over ADB reverse. The Android form supplied Photos and a reference-only Movies rule. The same ContentResolver transfer method as the app wrote and read an app-owned pending Android Downloads URI. Both byte counters matched. A wrong password failed. The existing controller prevented activation. After moving the disposable source controller aside, the test prepared the transaction and deleted the pending Downloads item. A fresh process resumed recovery without the archive. A third process verified every payload byte, the Movies reference, controller state presence, disabled autostart and unjoined state.

This tests a real Android provider, an isolated APK and a simulated NAS. It does not cover the visible DocumentsUI chooser, a third-party provider, service startup or a production upgrade. The main installation was untouched. See record249.log, record250.log and Mac test-output recording 20270101-094309-Android Downloads recovery.webm.

## 251 · Encrypted guest inventory

Isolated Astra APK SHA-256 5855f4ab176df5e8927553379d8bb6b1befa517d7dc204ff00c5362c39daf924 repeated the Downloads and NFS provider recovery with synthetic Immich, PostgreSQL and Redis settings. All three survived interrupted recovery with autostart off and the original database and cache bindings. No application processes were launched in this test. The local serverbackup suite passed including catalogue digest matching, omission of command, URL and environment values from the index, changed configuration rejection and legacy index handling. See record251.log, local251.log, and Mac test-output recording 20270101-094548-Guest inventory recovery.webm. Both handover and loss interruption checks without a provider also passed in ui250.log.

## 252–253 · Restore review and abandoned staging

Astra isolated APK SHA-256 e6172469e2be5cabc79cb4b93f01e7bddb6c170214f944ce20bb1046c6b22234. Streaming restore optionally returns inventory after authenticated extraction. Android builds a confirmation dialog before activation. The provider test checked the summary against actual restored metadata and simulated a missing database binding and a legacy inventory. It verified that the password and kit recipient did not appear. This was an off-screen text check. The visible dialog, cancel interaction and DocumentsUI selection remain unverified.

A synthetic abandoned cache directory containing a symlink to the pending transaction was removed. Active work, an unrelated directory and the durable staged recovery survived. Two further instrumentation processes resumed and verified the guest settings and 2 MiB selection. This exercises the cleanup function directly, without forcing a device reboot or killing the main installation. See local252.log, record252.log, record253.log and Mac test-output clips 20270101-094806-Restore preview.webm and 20270101-094908-Recovery cleanup.webm.

## 254–256 · Visible restore dialog on private Android displays

On Astra the isolated instrumentation APK rendered the production review dialog on private, own-content-only Android displays. Take 254 established the button callbacks. Take 255 moved access policy above the guest list and improved dates, sizes and headings. Take 256 (APK SHA-256 2f536491e3184b545f3ad0a58a14348bbb061251349a45eedc18e3b54eb4f2de) repeated the 1280 × 960 and 720 × 1280 checks with three synthetic guest configurations from the Downloads provider round trip. A separate generated 26-row inventory reached the final Grafana row while both actions remained accessible. This tests scrolling only, not installation of those 26 guests.

Cancel and dismissal returned false. Only Restore server ran the confirmation callback. The harness independently exercised staging and interrupted recovery. Button presses were programmatic. The system DocumentsUI chooser, physical touch input and end-to-end activation from the visible activity remain unverified. No main APK changes. See record254.log, record255.log and record256.log. Set DVE_REVIEW_CLIP to a new absolute .mp4 path when running scripts/archive-check/installed/provider.py to retain all three recordings.

Original Astra clips and 30 fps Edit copies use stems 20270101-095230-Private display Recovery Portrait, 20270101-095231-Private display Recovery Landscape and 20270101-095400-Private display Recovery Scroll. Frame review confirmed grouped sections and both actions. These recordings exclude the system display.

## 257 · Rollback policy persistence

A Mac regression test reproduced the launcher changing even though the settings rename failed. The worker now saves manual update policy before switching scripts. The isolated Astra ARM64 worker test forced a settings rename failure, then a script staging failure. The first preserved both launchers and the original policy. The second left both scripts intact and automatic updates disabled after reloading the worker. A retry restored the previous script, which remained in place through a second reload and automatic check.

The disposable update fixture now provisions the Gitea directories and initial password required by the current installer. The deliberately broken launcher exited with status 42. A verified pre-update copy ran the old script against the original synthetic data. Approval expiry and replay, Gitea and Nextcloud policy separation and rollback file preservation passed on Mac and Astra. These are isolated launcher tests with a simulated data migration, not an upgrade of a running Gitea binary. The local runtime suite with the normal launcher also passed. Logs before257.log, local257.log, runtime257.log and record257.log. Mac test-output clip 20270101-095647-Launcher rollback safety.webm.

## 258–260 · Gitea binary upgrade and independent rollback

Real ARM64 Gitea on the Astra, isolated worker test binary SHA-256 65bbdcc31a2d71a64bee33fa77c53b2324d9e99f44d086a5d1b5a530ccadbc55. Runtime e6b6875c152bb80cc4a35d459c92c20055fee904e67b6cb207a43fe9c2d66d42. The Debian appliance digest and Gitea 1.23.8 candidate digest are pinned in scripts/check_gitea_upgrade.py. The candidate matched the [published ARM64 checksum](https://dl.gitea.com/gitea/1.23.8/gitea-1.23.8-linux-arm64.sha256). These historical versions are test fixtures only.

Take 258 rejected an incomplete candidate before swapping. Take 259 read the branch immediately after push and received HTTP 404. Take 260 observed the same initial 404 followed by 200. The driver now checks the candidate before provisioning and polls for the expected branch commit for at most 15 attempts.

The Mac pushed b34b51ad41f1 into a fresh private repository through a temporary USB loopback forward. The stopped worker created and audited an encrypted recovery point. The harness replaced the executable on the stopped guest. Gitea 1.23.8 retained the original HEAD, accepted 204ba1b0b4e3 and retained it after restart. Recovery Kit restore to an independent guest and port returned 1.23.6 with b34b51ad41f1. Starting the upgraded source again returned 1.23.8 with 204ba1b0b4e3. All five starts passed authenticated API, Git commit and fresh clone checks including git fsck. Five stopped SQLite copies passed integrity_check and repository row checks on the Mac. The main installation was untouched. This verifies recovery across an actual version change. It does not expose a binary updater in the dashboard or prove major-version schema migration.

Reproduce with GOOS=android GOARCH=arm64 CGO_ENABLED=0 go test -c -trimpath -o /tmp/dve-gitea.test ./internal/runtime from core. Set ANDROID_SERIAL and run scripts/check_gitea_upgrade.py with the ARM64 runtime directory, test binary, pinned Debian Gitea archive and the verified 1.23.8 binary. Requires Python requests and Git. Logs record258.log through record260.log. Successful Mac test-output clip 20270101-100347-Gitea binary upgrade.webm.

### Takes 261–265 — Gitea manual patch and recovery

Isolated Astra worker, disposable private repository. Chrome exercised the dashboard controls through a test bridge, outside the installed controller. Staged runs 261 and 264 passed. The static build in 262 lacked working Android DNS. Use the Android NDK compiler with CGO_ENABLED=1 for network runs. Take 263 is a separate full transfer attempt and is excluded from the resume result.

Take 265 seeded 107750400 bytes locally. The Astra fetched the final 2 MiB over HTTPS, verified the whole file and audited the encrypted pre-update point. The original commit a54fa82f3bfd survived the change. Commit 6e52cade8b25 survived restart and separate restoration of the earlier repository at 1.23.6. Login, Git and SQLite checks passed across five starts. The dashboard selected the matching recovery point. See record265.log and Mac clips 20270101-101339-Gitea HTTPS resume.webm and 20270101-101423-Gitea patch dialog.webm. Production data unchanged.

### Takes 266–267 — backup availability during Gitea transfer

REDMAGIC Astra, disposable Android ARM64 worker, test bridge as above. Worker SHA-256 66d891c76eb9f7df86444f83ab6b6cc8df2f9008ea33b5b46cddf7f754f77865 (266) and b045fd3f02962c12a3389bc8466e400a9a1676a491dffc3e8502d58fa466c17b (267). Expected the target and shared cache to stay reserved while other guests could use recovery. Both passed. 266 queried independent status. 267 captured and trial-restored a second minimal guest inside the fetch callback before opening the HTTPS range request. This verifies lock availability, not simultaneous network and backup throughput. The worker rejected target startup, settings, snapshot restore and a competing patch. After restart and separate restore, 1.23.6 retained 5789f9143564 and 1.23.8 retained cd0f6de39ee2. Local runtime race suite passed. Logs record266.log, record267.log and race267.log. Mac recordings 20270101-101739-Gitea concurrent recovery.webm, 20270101-101821-Gitea patch dialog.webm, 20270101-101817-Gitea parallel backup.webm and 20270101-101857-Gitea patch dialog.webm.

### Takes 268–269 — interrupted vs fresh patch

REDMAGIC Astra, isolated ARM64 test worker SHA-256 0808ebb17b69845d7bbadedf1693189ba76a21f15d5a3aad4a3b47b82703dbad, Chrome test bridge. Both passed. In 268 a simulated disconnect after 107750400 locally supplied bytes interrupted the real patch path before backup. No recovery point was created. A fresh query correctly offered Resume and reported 102.8 of 104.8 MiB cached. The Astra fetched the remaining 2 MiB via HTTPS and completed verification, installation and trial recovery (21574006db4a restored, 0a7c321428d0 retained). In 269 the empty cache showed only the normal install action. Its payload was staged locally (858e2e2d77a8 restored, 345febbc914a retained). Neither establishes a complete network download. Logs record268.log, record269.log and all268.log. Mac clips 20270101-102036-Gitea interrupted transfer.webm and 20270101-102125-Gitea patch dialog.webm for resume, 20270101-102057-Gitea fresh patch.webm and 20270101-102123-Gitea patch dialog.webm for fresh install.

### Takes 270–273 — passive update discovery and file checks

REDMAGIC Astra, isolated ARM64 test worker 3df985e282d533ba380720c5e17556e49fdca3e21585a24505a3eb5b1ab5c544. Take 270 invoked the scheduler's scan routine directly and observed Optional Gitea patch in the guest listing. The staged update and restore passed (cece03680e73 restored, be1e71a235b2 retained). Take 271 used launcher fixtures for Gitea and Nextcloud. Manual discovery, backup pause, policy separation and preservation of one-time approval passed. No six-hour elapsed run or live dashboard heartbeat verification is claimed.

Take 272 could not create a named pipe as Android shell. The local test also caught a followed symlink. The worker now compares the opened file to the original regular file and limits launcher reads to 1 MiB. Take 273 worker 68c5721da2bb51f5bbffedd888053a21235f3d743efea11efb601c9d7d0d4a3b passed the policy and file checks for directories, oversized files, symlinks and ordinary scripts. Named pipe skipped on Astra, passed locally. Logs record270.log through record273.log and files273.log. Mac takes 20270101-102340-Gitea automatic checks.webm, 20270101-102413-Gitea patch dialog.webm, 20270101-102348-Gitea and Nextcloud policy.webm and 20270101-102542-Update file checks.webm. Exclude 102439 from success footage.

Earlier full transfer 263 failed after 913.48 seconds before installation. The older worker reported only a verification failure. No successful full transfer can be inferred from the range tests.

### Takes 275–279 — scheduled notice through controller and worker

REDMAGIC Astra, Android ARM64 CLI processes in isolated shell storage, loopback HTTPS over ADB forwarding to Mac Chrome. Real scheduler, TLS controller, paired worker, heartbeat and dashboard with a synthetic stopped Gitea launcher. No production service or installed APK changed. The worker first tick is exercised, not six elapsed hours. Initial CLI deb8f3a44f92859df3469d05d52aa844a2b3efbcbc37f0212f1defe91d299948. Takes 275 and 276 observed the pause but the browser harness tried a hidden Close button, so neither counts as complete.

Updated CLI 44f24defe1c054ed551f9742671564aef0acb921e570a2b775fbe1d9c14cfecf. Take 277 confirmed the explicit one-time exception in the guest panel. Take 278 opened the update directly from the home application list. Retry remained paused until the test configured encrypted backup through the API. The next dashboard retry applied the launcher and the Recovery Kit successfully trial-restored the exact pre-update point. Both notices cleared without a page reload. Take 279 repeated the protected path with the reusable harness. Logs live275.log through live279.log. Mac clips 20270101-103100-Astra guest update approval.webm, 20270101-103100-Astra dashboard backup retry.webm and 20270101-103144-Astra update recovery.webm. Credentials and Recovery Kit material stayed outside the captured page.

### Take 280 — Attention widget and backup retry

Same isolated Astra topology as 278. ARM64 CLI SHA-256 8a5138d91c760c94b1c874efde02a6a68f86a255e6b4db64134ef10955bcc3c7. The first scheduled check produced matching notices in Attention and the application list. Opening the notice from Attention and retrying with backups enabled led to a successful trial restore. Both notices cleared automatically. Passed. See live280.log, all280.log and Mac/20270101-103250-Astra attention and recovery.webm (notices near 61 seconds). To repeat, set ANDROID_SERIAL and run scripts/check_scheduled_update.py with the Android ARM64 cmd/droidve binary and an existing private recording directory. The harness uses a temporary loopback controller on port 38480 and synthetic launcher files.

### Takes 281–282 — Gitea automatic, Nextcloud manual

One REDMAGIC Astra worker and controller per rehearsal, paired over loopback HTTPS. Mac Chrome enabled only Gitea automation in the dashboard. Each stopped synthetic guest had its own encrypted repository and an outdated launcher. Take 281 used the CLI from 280. On the first scheduler tick only the Gitea launcher changed. Its SHA-256 matched the bundled script. Exactly one Gitea recovery point passed a trial restore. The Nextcloud launcher stayed unchanged with no automatic point and an available manual update. Take 282 repeated this on CLI c475930a6f98e7e974deb082f0baa8ab43f877f2eb17a4f9fa22e2906926cfc3 with the Gitea repository set read-only. No point or script change occurred during the failed attempt. Reopening the dialog showed the write failure. Restoring write access and clicking Retry passed the same checks. This models unavailable storage and tests launcher policy, not physical SSD removal or application binary migrations.

Run scripts/check_scheduled_update.py with the CLI and private recording directory, adding --policy or --read-only. Logs live281.log and live282.log. Local test pause282.log removed a disposable encrypted block and confirmed that the remembered failure stays bound to its launcher revision. See all282.log and race282.log. Mac clips 20270101-103515-Astra per-app updates.webm and 20270101-103634-Astra backup write failure.webm.

### Takes 283–285 — real Gitea with a deliberately broken launcher

An isolated copy of the ARM64 CLI embedded a test launcher which writes a migration marker and exits 42. The normal launcher stayed in the project. Real Gitea 1.23.6 in Debian on the Astra, synthetic private repository, HTTPS controller and worker on the tablet with loopback forwarding to Mac Chrome. The marker simulates an incompatible data change. No database migration or production guest was involved.

283 failed at baseline because the runtime resolved the relative root path after changing directories. The adapter now resolves worker paths before launching children. Rollback accepts an exited failed guest and rejects a live process or reserved guest. In 284 (CLI 79156e09691f8633712aee6f9558639930f4297196da7d393cde33c70bc4593a) the dashboard applied the bad launcher. The worker restored the exact encrypted point via the controller API on another port. Login, authenticated Git access, clone and fsck confirmed bf5c028a45b9. The original retained the later marker after dashboard rollback. The restored copy did not. Mac clip 20270101-104056-Astra Gitea failed launcher.webm. In 285 the recovery passed but the restart assertion failed. Review of 20270101-104356-Astra Gitea failed launcher.webm showed the original offering a manual update and the copy correctly paused without its own backup repository. The test originally expected both to offer the same action. Logs live283.log through live285.log, all284.log and race284.log.

### Take 286 — post-failure recovery and worker restart

Passed with isolated ARM64 CLI b40410b8e99f6540d1ac3f1b5936eb637be85858f59e14e92b50d1cde4a29206 on the same Astra setup. The failed guest displayed Review recovery ahead of the optional compatibility patch. The restored private repository retained 4279b8c38000. After rolling back the original launcher through the dashboard, the test restarted only the isolated worker. The next scheduled check showed a manual update on the original and a pause on the recovered copy. The test confirmed the respective repository configuration through the API and checked both on-disk script hashes, stopped state and disabled automatic updates. Logs live286.log, all286.log and race286.log. Mac recording 20270101-104437-Astra Gitea failed launcher.webm.

To reproduce, set ANDROID_SERIAL and CC to the selected device and NDK ARM64 compiler. Run scripts/check_failed_gitea_update.py with the ARM64 runtime directory, Gitea appliance archive and private clip directory. This uses port 38481 on device loopback and Gitea ports 32943 and 32944. It creates the injected build only in a temporary directory.

### Take 287 — rollback replay after worker restart

Local regression before287.log reproduced both a stale rollback button and a duplicate request reinstalling the failed launcher. A rollback now leaves the recovered script in both slots. When an older worker exchanged the slots, the reversed hashes in its retained pre-update point also suppress the second rollback. The shortcut remains tied to the recorded timestamp and original script hash. Local checks cover an unrelated replacement and a repeated request with no recovery repository. See after287.log, all287.log and race287.log.

Astra CLI 988bf3becb8e2d2c00c717b579e4d66c77ccf1c782d82cb58571c19a71e75145, same temporary broken-launcher rehearsal as 286. The real private Gitea commit 8f54758d1e72 survived recovery. The dashboard removed Roll back launcher and kept Restore pre-update copy. After worker restart and scheduled checks, the original point still matched. A duplicate request through the controller returned no previous launcher, and both script hashes remained correct. Passed. Log live287.log and Mac clip 20270101-104759-Astra Gitea failed launcher.webm.

### Takes 288 and 290 — bounded HTTPS transfers

The long sequential download in 274 supplied the first 37,748,736 bytes for a separate resumed test. This prefix stayed on the Astra and matched the reference prefix SHA-256 6a644e4cb2f914c0b15f5625db269957533c185483b1907bdbdcd42666ba8f45. It is not a verified complete executable.

The updated worker probes one bounded range and then requests up to four 1 MiB ranges together. The cache accepts contiguous complete pieces in order. A server ignoring the probe triggers the sequential reader. The entire result must match both size and SHA-256 before backup or installation.

Local race checks in ranges288.log and ARM64 tests on the Astra in record290.log passed with simulated HTTP replies. Cases covered an empty or partial cache, a corrupt prefix, wrong offsets, short and oversized responses, redirects, ignored ranges and cancellation. The tests used local servers and do not establish upstream availability. Worker test SHA-256 4724767833bd58e45ea98408d4675fa9d82aec9e9574b4b37c8ec529eeccf6d1. See all289.log, race289.log and Mac/20270101-105021-Gitea transfer checks.webm.

### Take 291 — signed integrated APK and per-guest policy

REDMAGIC Astra NP05J, Android 16, ARM64. Disposable de.droidve.rehearsal package, non-debuggable, both versions built from the same development sources. Installed APK SHA-256 matched the local files, rc.1 code 10 df1bb9129512fe451d167158e168a181944ec5b2bcf6adf7d35f443d3db5cf13 and rc.2 code 11 8a1213db6fb4e5471e4faa3935c1916931a6b3f9268036580a081447e87d0150. The instrumentation APK matched 2ec5a480dd334698ee98ada60a8b6d63a1b796cf94e595374cb8be747b2c9c06.

Under the upgraded APK's Android UID the real controller paired the packaged worker over pinned loopback HTTPS. Two synthetic stopped guests received separate encrypted repositories. Only Gitea automation was enabled. The production scheduler installed the exact bundled Gitea launcher and exposed a manual Nextcloud offer. Nextcloud's original script remained untouched with zero points. The sole Gitea point passed trial recovery using its Recovery Kit. Rollback restored the old launcher and disabled automation. No external service or complete Nextcloud binary was installed by this phase.

The same APK pair passed the synthetic server export, clean restore to rc.1, reset, reopen and device-loss access checks. The main process ID did not change. Both test packages and the temporary signing key were removed. The local payload audit rejected seven mutations. The new rehearsal preflight checked both payloads and the shared disposable signer including instrumentation on these artifacts after installation. Future runs of scripts/archive-check/upgrade/run.sh perform it before installation. The production release checker still requires de.droidve.app. This is not a production signer, historical compatibility, separate-device or endurance result.

Evidence in build291.log, preflight291.log, payload291.log, release291.log, rehearse291.log and record291.log. The Mac recording 20270101-105409-Signed APK update policies.webm shows sanitized test results.

### Take 292 — slow responses and partial progress

The batch downloader stalled behind a delayed range in before292.log. A new ordered queue accepts the first contiguous completed part and immediately fills the free slot, retaining the four-request limit and joining outstanding requests before returning. TestGiteaRangeWindow withholds bytes 6–8 until the server sees the request starting at byte 15 and checks that bytes 0–5 are already on disk. Five local race-enabled runs passed (window292.log), followed by the full Go suite (all292.log). The Astra ARM64 worker test a1efdc0bd14d44eace47557033dd87f909ef2c9e17de8748812142a1b3e88dec passed all three transfer groups on a simulated server (record292.log). Mac clip 20270101-105800-Gitea slow range recovery.webm. This change is newer than the running upstream transfer in take 289.

### Take 274 — incomplete sequential download

The isolated Astra test reached its 35-minute process timeout during the sequential HTTPS transfer (record274.log). Dashboard cancellation, confirmation and the second guest's backup and trial restore passed before the timeout. No successful network patch installation is claimed for this take.

### Takes 294–295 — live Store inventory and filters

Run scripts/check_scheduled_update.py with an Android ARM64 CLI, an existing recording directory and --catalogue or --store-tour. The disposable loopback controller and worker ran on the NP05J. Chrome on the Mac used an adb forward. The stopped Gitea Lab inventory entry was synthetic. CLI SHA-256 was 96f5a7e04304c273a56fc0901b684ac88716d19e3da1b7dcdf02ed558ffe4d99.

Store search now matches identifiers, display names, categories and descriptions without matching hidden report text. A live result count explains empty combinations. All 26 roadmap items plus DroidX opened their development reports. Six showed Limited (AdGuard Home, Pi-hole, WireGuard, File Browser, Home Assistant and DroidX), 21 Passed. All filter counts, mixed-case Pi-hole lookup and horizontal bounds passed at 1420, 960 and 390 CSS pixels (store294.log). These are UI checks against historical development evidence, not 27 new installation tests or release certification. Mac/20270101-110315-Astra Store tour.webm shows the Pi-hole restriction and Gitea development result at fixed width (11.16 seconds).

### Take 296 — one-time launcher approval

The maintenance dialog now reports when an approved launcher update has no verified recovery point. The warning survives worker restart using the existing empty launcher-recovery marker while a previous script is available. The runtime race tests for updates and launchers passed (unit296.log).

With scripts/check_scheduled_update.py --once and CLI e63b7cfc7062b311937c0cf2ebdfda8e8e6fd1b4bff090f1a6e4ff8054c08961, the isolated Astra worker retained the original synthetic script after cancellation, installed the exact bundled Gitea launcher on approval and reported no data recovery action after restart. Rollback restored the original bytes. Replaying the same request failed and the UI requested a new approval (once296.log). This covers launcher policy only. The optional Gitea executable patch still requires a verified backup. Mac/20270101-110524-Astra one-time approval.webm shows the disposable guest and warning.

### Take 297 — worker identity and live reconnection after Android restore

scripts/archive-check/upgrade/run.sh built two disposable signed APKs on the same source revision (rc.1 71f865a3483c92f5c8a5934ca539972ca5b84da26dba7cfc255262cd9b5f89fc and rc.2 b564af5d35fa3bc9d96e47b95a829019cd2f32675d82e7f7b66dbb8de6a0d783). The NP05J paired a real packaged worker and controller over loopback. A guest-specific recovery check traversed the controller to the worker in every access phase. The guest was a stopped synthetic fixture.

After upgrade, password-based planned restoration into an empty installation and process restart, the worker registered under the same ID without a new pairing code. Selective reset preserved this worker but rejected the old API token and session both before and after restart. Simulated loss removed worker identity and prior membership, rejected the old credentials and required a new pairing with a different node ID. Both test packages were removed and the main server PID stayed unchanged. This tests single-device replacement simulation and disposable signing only. It does not prove a physical move, a production signing upgrade or restoration of a running workload.

Evidence in rehearse297.log, record297.log and Mac/20270101-110647-Signed APK worker migration.webm (filtered test events).

### Takes 289, 293 and 299 — resumed Gitea upgrade and idle handling

The first bounded network attempt ended with context canceled after 1217.84 seconds (record289.log). Take 293 reused 80,740,352 verified bytes downloaded on the Astra. The ordered downloader from take 292 fetched the remainder directly over HTTPS. The reference file on the Mac was used for comparison only. The worker checked the whole download, audited the encrypted pre-update point and installed the pinned historical 1.23.8 executable on the isolated 1.23.6 guest. The initial Git commit d97a22011aad survived installation. A later commit 541d9737f6b6 survived restart and remained on the upgraded guest after restoring a separate 1.23.6 copy at d97a22011aad. Login and SQLite checks passed on both. The 152.96 seconds in record293.log cover the resumed rehearsal only. The extra on-device prefix was removed. See Mac/20270101-111256-Gitea patch dialog.webm and Mac/20270101-111047-Gitea resumed network transfer.webm.

Take 299 adds a single retry for a bounded range canceled by its own idle timer. Parent cancellation still stops the transfer. Three local runs with the race detector and the isolated Astra HTTP fault tests passed, including repeated stalls and parent cancellation (unit299.log, record299.log, Mac/20270101-111219-Gitea bounded idle retry.webm). The real network run above predates this retry change.

### Take 298 — six fresh Android restores

The disposable signed rehearsal now restores the same encrypted archive into an empty installation for each combination of two decryption methods (password or Recovery Kit alone) and three access policies (transfer, selective reset or loss). Only the separate test runner contains a generated disposable kit fixture. Each test checks the synthetic 1 MiB guest data and a live worker RPC. Both methods retained the worker on planned handover, rejected previous sessions and API tokens after selective reset, and required a new worker identity after loss. Reopening transfer and selective reset in a separate process also passed. Test packages were removed and the production process PID stayed unchanged.

Both builds used a disposable key. rc.1 b376db1998f327be1421026ce9142d5e8e26cdf59efd0449acb49e3a18a51ff3, rc.2 6c2abe1e7ae660b592c70a293186c597c5158d5af395e5ee910ba22d5e2a53f5. See rehearse298.log, record298.log and Mac/20270101-111041-Password and Recovery Kit restores.webm. This is a one-device simulation with instrumentation passing the archive to the restore stream. It does not cover physical replacement or manual entry through the file picker.

### Take 301 — provider disconnect after extraction began

TestInterruptedProviderRetry interrupts an encrypted stream three quarters of the way through a synthetic 512 KiB guest. The provider explicitly checks for nonempty staged guest data before returning an I/O failure. Neither the destination nor a staging directory remained afterwards. A retry into the same destination using the Recovery Kit reproduced the bytes and the original source still matched. The entire local serverbackup suite passed. The isolated Astra ARM64 test binary passed TestHostRecovery, TestSmallFileBudget and TestInterruptedProviderRetry. This simulates a provider disconnect, not physical USB removal. See unit301.log, record301.log and Mac/20270101-111652-Interrupted archive recovery.webm.

### Take 300 — refusal and retry through the packaged Android stream

Both password and Recovery Kit paths rejected a wrong credential, one-byte truncation, changed final byte and a simulated 1 KiB restore budget. The wrong kit was independently generated. Each refusal left no pending activation, staged host, partial extraction directory, joined flag, controller state or guest sample. The next valid attempt reused the destination. All six successful fresh restores checked the inventory summary for the guest and access policy before activation. Worker requests, reopening, selective reset and simulated loss passed. The main PID was unchanged. Android now provides separate failure guidance for import and export. The dialog itself and physical low-storage conditions were not exercised.

Disposable release-mode fixtures on one NP05J. rc.1 9479ec3be3bcaacf1d79131841c6c7e5cc49599d3eae7cb9e0690b8906d81e86 and rc.2 734d0d46193b236fa21e17f882e4bef98f4f0a08146099787b9125a260e53d39. See rehearse300.log, record300.log and Mac/20270101-111606-Restore refusal and retry.webm.

### Take 302 — Android console lifetime

The isolated signed APK exercised the packaged GuestScreen server with unattached synthetic panels named iOS, iPadOS, macOS, tvOS, watchOS and Windows 11. The instrumentation initialized synthetic grants and used same-UID local sockets. Revoking while waiting for a peer, revoking a connected peer and advancing the expiry to the past each ended in under two seconds. Each panel accepted a subsequent grant. Clipboard data was inaccessible after expiry and cleared on teardown. The panel now unregisters its lifecycle callback on detach, wakes pending accepts and rechecks the grant before returning clipboard text.

The Android upgrade, launcher policy and six restore variants also passed. Test packages removed, main process unchanged. Test APK SHA-256 582bd466bb05095e0c8f72c8e88e4ff0d90d9f6e4dbb25a27afe3c930cc4c875. See rehearse302.log and Mac/20270101-112152-Console revocation and expiry.webm. This does not cover physical lock, the consent dialog, a real guest or second-browser arbitration. The test requires an awake, unlocked test device. DROIDVE_CONSOLE_CHECK=0 skips that portion and does not qualify as a console pass.

### Take 303 — Windows audio receiver shutdown

The old receiver failed twice when revoked while waiting for the mixer (error303.log). Closing the listening socket alone left accept blocked. WindowsPlayback now explicitly shuts down the listening descriptor and the connected stream before the receiver releases them. The updated Android receiver passed scripts/windows-check/audio/test.sh twice on the Astra, both before connection and while reading a partial block. Both runs also checked two connections with 9,600 stereo frames each from the packaged mixer in store145-out/DroidVE.apk. This uses synthetic audio and app_process, not a live Windows guest. This change postdates the APK in take 302. See record303.log, repeat303.log and Mac/20270101-112427-Windows audio disconnect.webm. The earlier 112343 clip shows the failure.

### Take 305 — two authenticated Chrome profiles against packaged consoles

Set DROIDVE_BROWSER_CHECK to a Python executable with Playwright, Chrome and websocket-client available when running scripts/archive-check/upgrade/run.sh. This optional phase requires an awake, unlocked test device. Two independent Chrome contexts on the Mac log in to the disposable signed Android controller via an adb loopback forward. Both load the actual HTTPS resources endpoint. The earlier synthetic page in take 304 did not establish the first connection and has no passing result.

The Astra ran the APK controller and GuestScreen listeners under the same UID (rc.2 SHA-256 51fdc0bece353c909eb44ea256061088049adb39a17ee8751d7fff8147d9b9a2). Unattached views and instrumentation-generated grants stand in for the actual guest panels and consent dialog. Each profile took ownership once per panel. Chrome reported HTTP 409 for all twelve competing connections, independently checked with the contender's credentials. The owner remained connected until the test triggered the Share button or advanced the guest grant expiry. The table gives conservative intervals from an earlier open-socket sample to the browser close event, including part of the intentional hold. No physical lock, actual guest video, full-duration countdown or WAN path was exercised.

| Panel | Revoke bound (ms) | Expiry bound (ms) |
| --- | ---: | ---: |
| iOS | 760 | 838 |
| iPadOS | 776 | 832 |
| macOS | 787 | 838 |
| tvOS | 779 | 825 |
| watchOS | 774 | 842 |
| Windows | 793 | 850 |

The subsequent launcher policy, refusal and restore checks passed. Both test packages were removed and the main server PID stayed unchanged. Evidence in rehearse305.log, record305.log and Mac/20270101-112845-Two Chrome profiles and Android consoles.webm (filtered test events).

### Takes 306–309 — console transfer boundaries

Take 306 added isolated Android guest folders for iOS, iPadOS, macOS and Windows. Each of the two Mac Chrome contexts uploaded a different test file during its own session. The tests compared the returned digest and downloaded bytes, checked listing and no-store behavior, refused replacement, denied access to another panel and rejected all three operations for the other login and after disconnect. tvOS and watchOS refused all transfers. Twelve competing console requests were refused. These are synthetic folders and attached local sockets, not files from a live guest. See rehearse306.log and Mac/20270101-113337-Console file access and revocation.webm.

Take 307's hard-link publication passed locally but failed under the Android shell UID. Take 308 uses exclusive rename on Linux/Android and macOS. A staged upload is hidden from the exchange API, flushed, closed and checked for grant cancellation before publishing. The synthetic interrupted reader, grant revocation, conflict and success cases passed in the Android ARM64 test binary. The local guestfiles and controller race checks passed. This covers handled failures, not abrupt process death. See record307.log, record308.log, unit308.log and Mac/20270101-113512-Console file transfer.webm. Take 309 was refused by the package occupancy check before installation while the previous fixture was finishing. It is not a pass.

### Take 310 — exclusive upload publication in the APK

The signed rehearsal APK e4a7a2c7dd1c8a87c86948e8d1ffb28b47b8325c82a0184aa969b7ed8f832669 exercised the exclusive rename implementation on the NP05J. The same two-browser suite as take 306 passed all eight file round trips with synthetic Windows and Apple folders and four sessions without file grants. All twelve competing attempts returned 409. File operations after revocation and expiry returned 403. The largest interval between the last open sample and observed browser disconnect was 1,251 ms. This includes part of the intentional wait before revocation. No actual keyguard event occurred. The launcher policy and six restore variants passed afterwards. The main PID stayed unchanged. Full local controller and guestfiles suites passed. See controller310.log, rehearse310.log, record310.log and Mac/20270101-113739-Atomic guest uploads and revocation.webm.

### Takes 311–312 — concurrent dashboard edits

Pinning an application previously cleared the local widget draft. Favorites now save independently. The server preserves favorites omitted by partial clients and serializes empty favorites as an array. A stale revision triggers a refresh and one retry. If the stored widgets differ from the original draft, the editor asks before replacing them. Declining keeps the draft open.

Two signed-in Chrome contexts at 1420×900 and 850×1050 used the isolated controller and worker on NP05J (ARM64 CLI SHA-256 3d93f4c990435133cf9c7a310dff7708a34d575f847d468e273cd6b098a93b0a). The first test stopped on the intermediate stale PUT. The revised test waits for the final PUT, checks the controller state directly and verifies both browser layouts. Saving a favorite during a draft, rejecting a conflict, confirming replacement, automatic sync, order, width, favorite and reload passed. The second viewport simulates a tablet, not the Android WebView. See scripts/check_scheduled_update.py --dashboard, layout312.log, ui312.log and Mac/20270101-114354-Astra dashboard sync.webm.

### Take 313 — shared dashboard in Android WebView and Mac Chrome

The isolated NP05J APK (SHA-256 8b49223cf5a9b6b458ae57703cc372804a03eeaebf22088cf858ef4bbd170db9) hosted both controller and worker. A real WebView on a private 1600×1000 Android display used DashboardActivity.configureWebView and the packaged dashboard. Instrumentation pinned the disposable controller certificate and set its session cookie. Chrome used a separate login via USB forwarding and a 1420×900 viewport. The WebView added Recent tasks at half width. Chrome received this layout and pinned Gitea, then added Backup activity. The WebView saw the favorite and new widget without reloading. Its horizontal bounds passed. An explicit reload created a new JS context with the saved widgets and width. Both guests were stopped synthetic fixtures. This isolates WebView synchronization from the production Activity's login, address bar, insets and physical orientation.

Set DROIDVE_DASHBOARD_PYTHON to a Playwright-enabled Python executable and DROIDVE_DASHBOARD_RECORDINGS to a private directory with Astra and Mac subfolders before running scripts/archive-check/upgrade/run.sh. The recording starts after authentication. See rehearse313.log and the two 20270101-114737-Shared dashboard recordings in Astra (MP4) and Mac (WebM).

The subsequent policy and recovery rehearsals passed. Test packages were removed and the main server PID stayed unchanged.

### Take 314 — Store installation preview

The managed-package manifest and worker now use one free-space estimate. TestCataloguePreflightEstimates checked all 20 service packages at their preview threshold and one MiB below it. The service editor displays known image download bytes, space estimate, current free space, guest port and derived DNS endpoint before creation. The value is an installation estimate, not a guarantee or a budget for future user data. The worker still checks actual listeners at install time.

With the isolated Astra CLI (949f445657985a1c407ae482320f1c9f1324641ed079a50745fda670b57cfc60), Mac Chrome showed the Immich estimate and detected a duplicate Pi-hole DNS port. A browser fixture then simulated 1,600 MiB free and an occupied port 15380. The editor reported a 448 MiB deficit for code-server and a DNS collision for Pi-hole. Changing the port cleared the warning. No create request was sent. See scripts/check_scheduled_update.py --preview, preflight314.log, preview314.log, ui314.log and Mac/20270101-115220-Astra installation preview.webm. Immich still requires separate database provisioning in this build.

### Take 315 — Immich quick setup

The worker now advertises PHOTO_STACK. The editor offers dedicated PostgreSQL with pgvector and Redis by default on capable workers and retains manual configuration. The worker generates independent credentials and binds Immich to the new instance IDs. Setup requires immediate start and attempts reverse cleanup of new dependencies on provisioning errors.

The isolated Astra controller/worker preview checked the combined estimate and manual fallback. The ARM64 TestPhotoStack fixture covered a real loopback listener, simulated reserved ports, insufficient disk, credential wiring and image validation. The first run rejected the OCI digest against the Debian base. The rerun passed with the catalog image digest. Recordings include the failed run. No full automatic download, startup or rollback was exercised in this take. Main installation unchanged.

### Take 316 — Immich provisioning and rollback identity

The new --photos rehearsal in scripts/check_scheduled_update.py runs the dashboard through the disposable Astra CLI worker with the real Debian base, runtime, extractor and upstream packages. Its success criterion is an Immich API pong. The first live run started before the rollback identity guard was added.

A separate Android ARM64 test used synthetic database guests. Rollback now checks the created instance timestamp and appliance under the recovery lock before stopping or deleting a dependency. TestPhotoStackRollback preserved a replacement with the same ID and removed only the matching guest. Both it and TestPhotoStack passed on Astra. Recording 20270101-120014-Photo database rollback.webm.

### Take 317 — PostgreSQL bootstrap on Android

The recorded first quick setup (20270101-120243-Astra Immich quick setup.webm) failed before the Immich image download. The Android shell worker successfully initialized PostgreSQL 17.12 but Android denied the filesystem socket under /var/lib/postgresql. The new launcher uses loopback TCP with SCRAM and disables filesystem sockets. Failed bootstrap attempts now request a fast shutdown. The service editor follows both dependency names and shows Debian preparation and installation without a fabricated percentage. Local protocol, agent, runtime and browser fixture tests passed. A new isolated Android run uses the updated launcher and rollback guard. Evidence pending in photos317.log.

### Take 318 — Dependency startup sequencing

New photo installations now check the identity and running state of each new dependency before installing the next one. PostgreSQL must have completed pgvector initialization and reopened the final TCP listener. A failed service returns a named error. The Android ARM64 test used a real loopback socket with a synthetic bootstrap marker, failed state and replacement identity. TestStartupDependencies and TestNewPhotoDatabase passed on the Astra and locally. Recording 20270101-120421-Photo database readiness.webm. This change is separate from the live take 317 binary.

Take 317 live checkpoint. The isolated worker's PostgreSQL 17.12 completed the pgvector script (.photo-db present) and reported ready at 11:05:44 UTC on loopback. Redis reported ready at 11:06:30 UTC. The verified registry manifest resolved and the Immich layer transfer began. These observations establish dependency startup only.

### Take 319 — Protect active dependencies

The worker checks explicit dependency IDs before user stop, restart and delete actions and before proxy teardown. Creating clients count as active, and partially installed guests cannot start. StopAll now orders Immich and Open WebUI before their backing services. The Android ARM64 recovery test exercised synthetic service states, a restored test file, remapped ports, replacement protection and shutdown ordering. It did not interrupt the live installation. Recording 20270101-120829-Photo dependency shutdown.webm. Local runtime, agent and controller suites passed. This change is newer than the running take 317 worker.

### Take 320 — Related service inventory

The guest summary exposes explicit local links to PostgreSQL, Redis and model servers and a reverse Used by link. A manual port alone does not identify a guest. Missing or changed services have no forward link. The local browser fixture checked name escaping, offline state, replacement IDs, reverse usage and manual ports. A separate ARM64 Astra restore fixture checked that database IDs reach the instance inventory. Recording 20270101-121052-Photo inventory links.webm covers the fixture, not a deployed UI walkthrough. The take 317 download remains independent.

### Take 321 — Registry throttling

Take 317 ended with an HTTP 429 on layer 12 of 25 (photos317.log, 20270101-121157-Astra Immich quick setup.webm). The disposable rehearsal removed its temporary cache and instances. The new reader respects Retry-After seconds or HTTP dates, rejects excessive delays, backs off when the header is absent, preserves byte ranges and cancels promptly. The Android ARM64 test used a loopback HTTP fixture with simulated throttling. Range, authorization, pause duration, cancellation and token refresh passed (record321.log, 20270101-121311-Registry rate limit recovery.webm). Full local Go suite passed (all321.log). A new real installation started with this build. A subsequent progress notification change exposes the registry wait to the editor and restores the layer stage on resume. Local registry and layer tests passed after this addition.

### Take 322 — Service health reports

The worker now requires the expected JSON response from Immich /api/server/ping and Gitea /api/healthz. Process state remains separate. Local agent tests passed. Seven simulated HTTP cases passed on the ARM64 Astra including redirects, login HTML, oversized bodies and denied access. Recording 20270101-121610-Immich and Gitea health.webm and record322.log cover simulated endpoints only.

Live take 321 checkpoint: the new sequencing guard allowed PostgreSQL startup at 11:15:59 UTC and Redis readiness at 11:16:34 UTC. The Immich OCI transfer followed both. The health report changes above postdate that worker binary.

### Take 323 — Health check freshness

Single-host and cluster inventories now show the check time below the process state. A result more than 45 seconds from the browser clock, including future clock skew, loses the green indicator and carries a stale label. Offline and stopped guests suppress the previous health summary. Local browser fixtures covered positive, negative, stale, future and offline readings. Agent and controller tests passed (tests323.log). The opt-in TestLiveImmichHealth uses the disposable guest configuration to verify the two dependency IDs and loopback endpoint before invoking the worker probe. A separate ARM64 process is waiting on the take 321 installation (live323.log). No live API pass claimed yet.

### Take 324 — Rehearsal cache reuse

The optional --photo-cache argument imports only content-addressed blobs from a separate disposable Astra layer directory. It verifies copied bytes against each filename and limits imports to 512 MiB. The production worker independently validates the pinned manifest and compressed layers before extraction. On Astra an isolated import of eight layers (90,289,479 bytes) passed. An invalid directory was rejected. See cachecheck324.log. No guest config, database, or credentials were copied. The live take 321 recording continues separately. Remove the disposable layer directory after the final rehearsal.

### Take 325 — Background installation and footage review

Reviewed frames from 20270101-115707-Astra installation preview.webm and 20270101-121157-Astra Immich quick setup.webm. The latter shows PostgreSQL at 5s, Redis at 200s, OCI progress at 300s and 465s and a rate limit error at 535s. This is failure documentation, not a successful deployment. The trailer media index was refreshed through take 322.

The web form now locks installation fields while submitted, preserves disabled controls and labels dismissal Run in background. Returning to the editor shows the ongoing operation. A background completion reports the result without switching away from the active view. Offline Chrome fixture tests passed (ui325.log). The change postdates the live take 321 build.

### Take 326 — Live quick setup passed

Take 321 completed on REDMAGIC Astra with the isolated Android ARM64 CLI (SHA-256 a081dbc6ebe3cb5b9820a52bd65d4fd1e59c9fa0fbe34905932cb5bcbeaa6f09). Mac Chrome submitted the quick setup to the Astra worker. All 25 registry layers downloaded. Mac API ping returned pong, the independent ARM64 probe confirmed the API at 11:28:33 UTC, and the worker reported three running guests with matching IDs. Bootstrap credentials were absent from their saved configuration. Independent SQL and Redis checks went from zero application tables and zero other clients to two public tables during migration, five PostgreSQL clients and 44 Redis clients. See photos321.log, live323.log, db326.log and cache324.log. The isolated guests were stopped and removed. This is not a release APK run.

The final frame of 20270101-122840-Astra Immich quick setup.webm (935.48 seconds) showed all three running and an update warning. The scheduler could inspect a missing launcher during download. The subsequent fix skips scans while creating and refuses premature settings writes. Local and Android synthetic tests verified that a genuinely missing launcher still generates a warning after creation (record326.log). Full setup with that fix remains to be repeated.

### Takes 327–328 — Repeat installation and network interruption

Rehearsal 327 verified all 25 cached Immich layers (412,686,727 bytes) and started a clean installation via Run in background. Debian package retrieval failed with a temporary DNS error for PostgreSQL and pgvector (photos327.log, 20270101-123339-Astra Immich quick setup.webm). This attempt did not reach the service checks. The installer now retries selected transient network errors twice with 15 s and 30 s delays while preserving APT downloads. Five local simulated cases passed in scripts/check_debian_retry.py (retry328.log), including immediate failures on signature, hash and syntax errors. Take 328 is a separate real installation. The evidence inventory now includes the independently verified earlier quick setup and its recording alongside the recovery test.

### Takes 328–330 — Database capacity and model selection

The cached repeat reached Immich API pong but a separate SQL query was denied because all twelve connections were in use (photos328.log, 20270101-123802-Astra Immich quick setup.webm). The new PostgreSQL launcher allows 32 connections for databases configured with DVE_PHOTO_DB=yes and keeps the ordinary limit of 12. The rehearsal now measures capacity alongside client counts. Local agent, runtime and protocol tests passed (tests330.log).

The Open WebUI installation screen preselects a single running local llama.cpp server by instance ID. With zero or multiple running servers a choice is required, including an explicit manual loopback option. Restores keep their existing selection flow. Local Chrome fixtures covered these choices (ui329.log). No new model inference result is claimed here.

Take 330 passed on the isolated Astra ARM64 CLI (SHA-256 eca7ec04e4c10841a04b4c57b691e51bcb00ee645ed4c1ce5fa5b063e63f2220). PostgreSQL and Redis were installed fresh. All 25 verified Immich layers came from the rehearsal cache. The API returned pong. The SQL probe counted 16 of 32 clients, 88 public tables and pgvector. Redis reported 84 other clients. The browser stayed on the dashboard with a fresh API check, followed both database links and both reverse links, and showed no update failure. The frame three seconds before the end shows 860 MiB memory usage against a 512 MiB advisory target. The test stopped and removed the guests and the separately verified cache was cleared. See photos330.log and 20270101-124131-Astra Immich quick setup.webm. This isolated repeat does not establish APK release readiness.

### Takes 331–332 — Immich RAM planning

The Immich catalog target is now 1024 MiB after the 860 MiB observation in take 330. The editor adds 512 MiB per dedicated database and excludes them when the operator supplies existing services. These are planning targets, not enforced limits. The worker rechecks combined targets against host RAM before creating a stack. On Astra, the isolated preview showed 2048 MiB total and 5938 MiB available. The ARM64 boundary fixture accepted 2048 MiB and rejected 2047 MiB. A separate oversized request was rejected using live Astra telemetry without creating guests or exhausting memory. Local runtime, agent, protocol and Chrome checks passed. See preview331.log, record331.log, record332.log, check332.log and ui331.log. Recordings 20270101-124321-Astra installation preview.webm, 20270101-124317-Photo memory planning.webm and 20270101-124344-Host capacity check.webm. This preview did not reinstall the stack.

### Take 333 — Packaged dashboard and migration rehearsal

The signed isolated Android upgrade ran on the REDMAGIC Astra with disposable keys and synthetic test records. Both test versions were built from this working tree, so this is not a historical binary compatibility test. SHA-256 for the rc.1 fixture was 021d08b2c656b673a078f3d0959abfad0d1cd84da99ff8dc3d49b79a3cbe12fd and for rc.2 f88487dbdff51d52acccc8e1ab0cac3c18cc0403414cb56ccaedd9fdd6fa33e0. See rehearse333.log, record333.log and audit333.log.

Mac Chrome and the packaged Android WebView on a private display verified both Immich previews and synchronized dashboard edits across reload. At 15 seconds the Astra capture shows the 2048 MiB total, including the two dependencies. This was an editor test, not a second APK-based Immich deployment. Gitea automatic and Nextcloud manual policy, trial restore, rollback and six synthetic console panels passed. Both password and recovery kit paths restored into an empty previous-version fixture, reset access and simulated loss. Old grants were denied after loss. Test packages were removed and the main server PID did not change. Production signing, physical migration and locked operation remain outside this run.

Recordings: Astra/20270101-124624-Shared dashboard.mp4, Mac/20270101-124624-Shared dashboard.webm and Mac/20270101-124500-Signed update and photo setup.webm.

### Take 334 — VM package evidence and signed rehearsal

The signed Android rehearsal pair included the VM package inventory and 46 distinct notice texts, including notices resolved through the pinned Termux license archive. Of 117 tracked files, 116 have byte matches in 67 binary archives. The remaining links table is generated. The local payload audit rejected changed inventory, altered links, missing QEMU and removed or modified notice bytes. See scripts/vm-components.json and the review instructions in vm-testing.md. Separate source and rights review remains open, especially for libdw and QEMU ARM64 split packages with no independent notice.

The Astra installed and verified disposable test APKs 83f6a892fb19d70b6f21ceee4c31448d2ccde6d1539429bebfb0d27a4cecf28a and 3162cbc2ffa96081edae20273399cdbd4a3c5b93de5449039859e2c363dcba43, reran the shared dashboard and upgrade tests, and completed both recovery paths with synthetic records. Main process unchanged, temporary packages removed. See rehearse334.log, record334.log and 20270101-125344-Shared dashboard on Mac and Astra private display. These are development fixtures with disposable signatures.

### 335 · VM sources and signed Astra rehearsal

Expected both signed fixtures to contain the upstream notices missing from the two binary archives. Verified four elfutils and three QEMU files byte for byte against the upstream archives in each APK. All 67 matched packages now reference notices (52 distinct texts). The offline test rejected both truncated archives. See source335.log and apk335.log. Recipe matches do not establish binary reproducibility or redistribution rights.

REDMAGIC Astra verified fixture SHA-256 values 4fb1313e96ca49b49b646065365d170400fa654af3f3399d80ca116668c4f126 and 89a98b2950447c3b240d96090aa1def5c74b94d062d813e8639af58ba7f24a67. Upgrade preserved test access. Password and recovery kit restores, access reset and simulated device loss passed. Six synthetic panels passed revocation checks. The main process stayed up and the harness removed the isolated packages. See rehearse335.log, record335.log, VM sources and upgrade and 20270101-130608-Shared dashboard (private Astra display and Mac Chrome). No production key, physical device migration or locked endurance run was exercised.

### 336 · iSCSI interruption and recovery

Astra Android ARM64 controller test binary SHA-256 85908c49bbcceb79401fc36b48a51acd2b699a7725d163a37ca9f832233eab12. The Mac supplied a loopback-only disposable gotgt LUN via ADB reverse. After 50 MiB the target stopped. Both offline operations failed as expected, and the host verified all written and untouched bytes. The harness explicitly reopened the same disk after restarting the target. Android read back the completed 100 MiB with SHA-256 cbb04866048594aa1f18523ed350ad191e2d626ada5b12f9156f7c75dd17503d. The host independently checked the entire image including the original header (record336.log, 12.19 s).

An immediate backup rehearsal failed to bind the fixture port (record336b.log). The revised port probe allows TIME_WAIT reuse and rejected a second listener against a running target. A fresh backup run rejected an incorrect identity and restored 1073745920 bytes offline using the Recovery Kit in a 68.51 s test. The original LUN digest was unchanged (record336c.log). Mac test output recordings 20270101-131020 and 20270101-131106. No physical iSCSI target, File Browser operation or automatic retry is claimed.

The interrupted transfer passed again with the revised port probe in 13.65 s and the same payload digest (record336d.log).

### 337 · SMB and NFS interrupted transfers

Astra Android ARM64 test binary fd6963405823d95a9038da6cb2998008ca6ed8f2103470a91ec8c62c745a228b exercised the storage adapters against disposable Mac loopback shares via ADB reverse. For each protocol the server stopped after 50 acknowledged MiB. Offline reads and writes failed. The Mac verified the partial payload and the untouched regions. After explicit reopen, Android finished writing and the server restarted again. Old handles failed both operations. New handles read back 100 MiB, SHA-256 cbb04866048594aa1f18523ed350ad191e2d626ada5b12f9156f7c75dd17503d on both Android and Mac. The host verified the remaining image regions and header again. Read-only media matched, then Recovery Kit restore offline recovered 512 KiB under Photos with Movies retained only as a reference.

SMB took 18.01 s (record337s.log, Mac 20270101-131402). NFS took 21.73 s (record337n.log, Mac 20270101-131430). These captures show test output. The targets were simulated, the Android shell ran the real controller adapter. Physical NAS, in-flight request interruption and File Browser are outside these tests.

### 338–340 · External source replacement during encrypted backup

The original exporter accepted replacement of the selected folder or a same-sized file during a streamed copy. It checked the open file descriptor but the path could point elsewhere. It now compares the opened file and current path with the original identity, checks final size and modification time and rechecks selected directory identities before reporting success. This is change detection, not a filesystem snapshot.

TestUSBInterruptedExport changes a simulated removable source after at least 128 KiB of encrypted output while copying a random 2 MiB file. Removal, directory replacement retaining the same file, and same-sized file replacement each returned the expected error. The partial output failed restore. Missing storage produced neither a substitute directory nor a committed backup. Reconnecting and retrying restored matching bytes offline using the Recovery Kit. The Astra denied creation of a hard link in take 339. Take 340 moved the original file into the replacement directory to isolate directory identity without requiring hard links.

Evidence from Android ARM64 test binary c07df5c1ea381619b312df12b62025c22d3b116d9271b7c0b9f8f0495ef7ee09 on the Astra, record340.log (2.72 s for three interruption cases), record338.log, raw339.log and local340.log. Mac output clips USB interruption and recovery and USB folder identity and recovery. No physical USB SSD or installed APK update.

### 341 · Android Downloads and removable source changes

The Android backup worker now reports recognized removable source changes separately (exit 75). The app advises discarding the partial output and checking the original drive and selected folders. No filenames or process diagnostics enter the alert. Other write failures retain the destination error.

Astra installed disposable test APK 304b032e98c05158f115992bfd21168944a3fb2ab86ad8fb7a037cf877c94e8f with the ARM64 core. Instrumentation injected a synthetic mount into the child settings, replaced a 4 MiB file after at least 128 KiB of encrypted output, required the specific Java exception and confirmed that restore rejected the partial MediaStore download. The subsequent NFS export and restore reused that pending URI, verified 2 MiB of data, retained Movies as a reference and deleted the test document. Recovery resumed after restart and the test package was removed. The production process stayed running. Physical USB discovery and the rendered error alert were not exercised.

See local341.log, record341.log, Android private display review captures 20270101-131937 and Mac test output 20270101-131938. All four clips decoded and Android presentation timestamps increased throughout.

### 342 · Backup stopped dialog

Astra isolated Android test APK 2a41d74bfe6abd78ee07ec9822d115611c5a4c938e6c622b46e6b619ea365f1f verified the source-change exception during synthetic file replacement and rejection of the partial Downloads archive. Instrumentation separately opened the production Backup stopped dialog on private 1280 × 960 and 720 × 1280 displays. Both showed the full recovery instructions and OK button without clipping or ellipses and dismissed on click. Frames from both recordings were visually reviewed. The physical display and USB detection were outside this test.

See record342.log and 20270101-132133-Private display backup warning-changed clips. Review, scroll, encrypted Downloads restore, offline settings and restart checks also passed. The test package was removed and the main server process remained unchanged.

### 343 · Service dependency review before restore

The Android inventory now counts missing or mismatched service links and places the warning before the server access policy. It checks PostgreSQL, Redis and llama.cpp types and flags a missing partner when Immich has only one instance ID. Legacy port-only guests do not trigger this warning. The preview does not validate live ports or reconnect services. The runtime still checks those bindings at startup.

Astra disposable signed APK 9bd402247d0f243674870bafbc43ac9391656433be69dee6c66ed1c0e48172bd. From a real Downloads round trip with synthetic guest settings the test copied the inventory, pointed Immich at Redis instead of PostgreSQL, removed its Redis link and selected PostgreSQL as the Open WebUI model. The private display showed all three warnings. A valid model binding, valid database pair and older unbound guest produced no false warning. Missing guest detection, cancel, dismissal and confirmation passed. Only fixture data was used. The edited inventory exercised the preview only. The temporary package was removed and the main server remained running.

Evidence in record343.log and Astra 20270101-132353-Private display service links-dependencies.mp4. The local TestImmichRecoveryDependencies and TestGuestInventory checks also passed.

### 344 · Saved port checks during server recovery

The restore worker now compares saved service links with the guest ports in staged configurations. It recomputes findings during restore and returns only affected dependency names. Missing or incorrect service types retain their own warnings. This checks stored configuration, not network reachability. Existing archives without guest inventories retain the older preview.

On the Astra, isolated test APK 1e365c8cd67fc3843922b2b516e7575bf5418ca76646534a279cee0c309ffad3 wrote and read an encrypted Android Downloads archive containing synthetic Immich settings pointing at PostgreSQL port 5433 while the saved database used 5432. The private display showed exactly one warning on PostgreSQL. Repeating the export and restore after correcting the fixture removed the warning. No changes were made to production guest settings. The test package was removed. Local tests also covered multiple Redis mappings and an invalid model port.

See local344.log, record344.log and Astra 20270101-132623-Private display restore ports-ports.mp4. The preview frame was visually checked.

### 345 · Cold start dependency errors

Previously an Immich port timeout only reached the agent log. The worker now delegates automatic starts to the runtime, which checks saved bindings before and after the readiness wait and reports failures through the stopped guest's LastError. The existing dashboard renders this field in guest details. Automatic starts wait up to 20 seconds per dependent app for Immich database sockets or an explicitly linked Open WebUI model socket. Disabled guests remain disabled. A TCP listener alone does not establish application readiness.

Astra Android ARM64 test binary f8f13654b4526e568d780ac46eb4942e99047a9210d3fd34cdcd76dcf4897cfe tested simulated service states, an actual loopback listener, shortened timeouts, disabled starts, invalid port redaction, cancellation, stored status and Immich recovery mappings. Local agent and runtime suites passed. No primary restart, real model inference or UI assertion in this run. See record345.log, local345.log and Mac test-output recording 20270101-132933-Service startup and dependencies.webm.

### 346–347 · Reviewing startup failures on the shared dashboard

The dashboard fixture starts a real isolated worker on the Astra with a synthetic Open WebUI configuration, an explicitly linked stopped llama.cpp guest and no model process. Only the client has autostart enabled. Take 346 verified the resulting error, navigation to the stopped model, the return link in Chrome and the shared dashboard checks. Both recovery methods completed and the test packages were removed. The surrounding shell reported a parsing error after cleanup because its file changed while running. This run is excluded from clean upgrade evidence.

The initial recording showed a green Attention widget despite a stopped guest with an error. The revised widget and guest list both link to the affected guest summary. Raw diagnostic text stays out of the overview. Offline hosts and healthy running guests do not surface stale error links. See ui347.log for the Chrome fixture assertions.

The dashboard-only rehearsal installed isolated APK 89a3b7b4e84d3bcf8b0b06a952978a8af5cb45cecaa1d66bd732e783a8441b32. The private WebView opened the error from Attention. Mac Chrome used the applications list, visited the model and followed the return link. Both clients verified shared widgets and Immich setup previews. The packages were removed and the production process stayed running. See rehearse347.log and 20270101-133557-Shared dashboard on Mac and Astra. The --dashboard-only option to scripts/archive-check/upgrade/run.sh requires the dashboard recording directory and Playwright Python settings. This option skips upgrade and recovery tests.

### 348 · Full rehearsal with the Attention widget

The clean default run exited successfully. Signed isolated APKs a412957de7404d966a2e9fad28c5afc3c84daf13e88b56986bf4eca131c74911 and 9ca32ba544c792f62fff883f8f0fd61a2ba9f1951105ddb6e62834a5603bcf73 used a disposable key. On the Astra, the dashboard error links, shared preferences, Immich previews, synthetic console checks, automatic Gitea and manual Nextcloud policy, rollback, password and Recovery Kit restoration and access reset after simulated loss passed. Temporary packages were removed and the production process remained unchanged. No production signature, physical migration or locked run was tested. Evidence in rehearse348.log, record348.log and the Mac and private Astra 20270101-133744-Shared dashboard recordings.

### 349 · Browser split routing over direct and relay paths

The optional Mac client now provides a loopback PAC URL when launched with -pac. Chrome reached the Astra login page and health endpoint through direct WireGuard and again via the self-hosted relay after deliberate direct UDP interruption. A separate outside.test hostname mapped only to a disposable local HTTP fixture and remained reachable on both paths. The CONNECT proxy denied an unrelated destination. An independent HTTPS probe validated the controller CA on each path. The temporary Chrome context ignored certificate warnings and did not submit credentials. The LAN echo fixture returned the challenge on both paths and following relay restart. Revocation denied both dashboard and LAN access while each fixture remained live outside the tunnel.

The initial Chrome test used a wildcard resolver override that also broke proxy routing. The successful run mapped only outside.test. See access349b.log and Mac 20270101-134210-WireGuard Chrome routing.webm. Android shell controller SHA-256 3ee110ddfca6fea751ebc5aa8d0c4a815cf988d048083e97192811aaefd720e3, Mac client a2fcb46456eb8234e0d7144973d02af7efa4165b90d99df21bcb58752607c5d3, Mac relay c1d54e17548f3144bf317df2e26a838827b96f588f3b1b50af2cc5d6cd0f46ba. Mac hosted the client, relay and LAN target on the same WLAN as the Astra. External network roaming and independent relay hosting remain open.

### 350 · Authenticated browser access with certificate validation

The Mac client now compares the configured dashboard authority case-insensitively while retaining the configured port check. Tested client SHA-256 4d56fa7ac741fdecba2571f9299351b0c9875ec896d9859e71c3eb2deeba4505 with the Android shell controller and Mac relay binaries from 349. Local client, gateway and stream bridge tests passed.

On the first attempt Firefox could not initialize its profile directory. The working run used a separate Firefox home and disposable profiles. A fresh profile rejected the isolated Astra server with SEC_ERROR_UNKNOWN_ISSUER. Only the test profiles for positive cases received the CA retrieved from the temporary controller directory over USB. No TLS bypass, global trust changes or existing browser profiles were used. With automatic proxy configuration, Firefox signed in to the dashboard, read the authenticated inventory, signed out and received HTTP 401 on the next identity request. The browser test repeated through the WSS relay after direct UDP interruption. A separate probe verified relay restart, revocation of dashboard and LAN access, and continued availability outside the tunnel.

See scripts/check_browser_tunnel.py, local350.log, access350b.log and 20270101-135059-WireGuard Firefox trusted login.webm. The recording contains only selected status lines. The Mac hosted both relay and LAN target on the same WLAN. Browser access from a separate network remains unverified.

### 351 · Authenticated handover and live stream revocation

Using the same controller, client and relay binaries as 350, a trusted Firefox profile signed in once through the direct path. The harness removed the test UDP forwarder, waited for relay selection, then fetched uncached inventory and identity data from the original page. A document marker survived and no further login request occurred. The LAN echo fixture confirmed an existing TCP stream from the Astra. After revocation it observed closure 0.008 seconds after the start of the revoke request in this run. The signed-in page could no longer fetch resources, and new tunnel probes to both destinations failed. Both services continued to work locally. This is path switching on one WLAN. It does not show uninterrupted delivery of every packet, removal of an application login cookie, or external network roaming.

The gateway regression test now requires the backend to observe stream closure as well as a failed peer read. Local gateway tests and Android loopback TCP tests passed. Android ARM64 test binary f701642ac72a747cd726ad8da8b60c392a78c1ca6c493e9fa0a52fd244d652a5. See access351.log, local351.log, record351g.log and Mac test output 20270101-135243 and 20270101-135359. The short run skipped the optional long UDP test.

The separate DVE_LONG_UDP=1 run (record351u.log) passed both TCP tests and the production idle interval check. All 14 events arrived over 65 seconds after a single subscription. No datagram arrived in the 500 ms check after revocation. This was an isolated on-device loopback test.

### 352 — WireGuard connection guide

Chrome connected to an isolated ARM64 controller on the Astra. Direct and relay grants, refresh, client arguments and revocation passed. Simulated Android address changes and loss updated the guide at phone, tablet and desktop widths. No external roaming or main APK upgrade was tested. The offline service UI suite checks LAN selection and rejects loopback, tunnel, missing and malformed addresses. See ui352.log, ui352local.log and the 18.8 s Mac capture 20270101-135741.

### 353 — Standard WireGuard endpoint selection

The peer snippet now offers direct UDP or the self-hosted relay when both are configured. A connected relay is initially preferred. The choice and expanded instructions survive refreshes for the same grant. Changing this selection edits the displayed snippet only. Update the external peer to apply it.

Chrome and the isolated Astra controller passed direct and relay selection, simulated LAN replacement and loss, narrow layout and revocation. The offline Chrome suite also checked that replacing the grant resets the selection and closes the configuration. This checks configuration generation, not external network failover. See ui353.log, ui353local.log and Mac capture 20270101-140123 (24.6 s).

### 354 — Cross-device revocation in the packaged dashboard

On the NP05J the disposable signed 1.0.0-rc.2 APK (SHA-256 69a1aed7690c0ef455e836f019d03ab0b96b8d48005cbe29103fc77d6a4566d2) created a one-minute dashboard grant using an ephemeral UDP port. The WebView on a private display followed simulated LAN loss and replacement, kept the browser instructions expanded and replaced the missing endpoint with HOST. Chrome on the Mac revoked the grant via ADB forwarding. The open WebView returned to the grant form and removed the peer configuration without a reload. Both clients confirmed inactive server state. No peer connected and no physical network changed.

The dashboard-only rehearsal also passed widget sync, reload, error navigation and Immich previews. Test packages were removed and the main server PID stayed 26046. See lab354.log and 20270101-140342-Shared dashboard (Astra MP4 30.2 s, Mac WebM 14.8 s). This was a disposable signer, not a production release.

### 355 — Packaged catalogue consistency

The NP05J dashboard rehearsal compared every store ID, development result and full report in the packaged WebView with Chrome over ADB forwarding. Expected and observed sets matched exactly. The 26 roadmap entries displayed 21 Passed and five Limited (AdGuard Home, File Browser, Home Assistant, Pi-hole and WireGuard). DroidX was the sixth Limited entry. Both views filtered to six and returned to the full catalogue. These are historical development labels. The test did not install the 26 workloads.

Each Store UI row in lab355.log records the installed APK SHA-256 (9db8e25dabadf3061ce28b7f1c33b17b4bd73e39b41399a42a46be5e81825437), ID, result and digest of the displayed UTF-8 note. Disposable 1.0.0-rc.2 signer. Clips 20270101-140632-Shared dashboard (private Astra display 34.1 s, Mac 16.7 s). Both rehearsal packages were removed and the main server process stayed up.

### 356 — Three Linux shells on one signed rehearsal APK

REDMAGIC NP05J, isolated Android controller and worker with the packaged PocketLinux runtime and extractor. Disposable 1.0.0-rc.2 APK SHA-256 533f1ddb4e9efa670492995a98cd137e3540b3187e282448ad884b875ecb5b33. Mac requests used the fixture CA over ADB forwarding. Each guest was created from its catalogue ID in an empty inventory. The Mac wrote a random value through the interactive shell, confirmed the distribution ID, stopped and started the guest, and checked a fresh challenge plus the stored value. It exported an encrypted snapshot and started an independent restored guest using the Recovery Kit. The same read challenge passed in the restored shell. Original and copy were then removed and the inventory checked empty.

| Guest | Install and shell | Restart | Encrypted recovery | Removal |
| --- | --- | --- | --- | --- |
| Debian | Pass, bundled base | Pass | Pass | Pass |
| Ubuntu | Pass | Pass | Pass | Pass |
| Alpine | Pass | Pass | Pass | Pass |

lab356d.log and Mac status capture 20270101-141444-Linux recovery rehearsal.webm. Earlier attempts include a compile error, HTTP 400 on Debian creation without a supplied base, and an instrumentation failure before readiness. Only the final run passed. These userspace guests share the Android kernel. Main server PID 26046 unchanged. Distribution review and production signing remain open.

To reproduce, configure the integrated Android build and dashboard recording environment, set DROIDVE_SERVICE_BASE to the absolute path of the pinned Debian ARM64 tarball and DROIDVE_LINUX_CHECK=1, then run bash scripts/archive-check/upgrade/run.sh --dashboard-only. This selects the single-build rehearsal and runs the Linux suite in place of the dashboard suite. The Playwright Python environment needs requests and websocket-client.

### 357 — PostgreSQL, Redis and Mosquitto on the same APK

The NP05J used the exact signed rehearsal and instrumentation packages from 356. Installed APK SHA-256 533f1ddb4e9efa670492995a98cd137e3540b3187e282448ad884b875ecb5b33. Each installation started with an empty inventory. Mac clients authenticated over temporary ADB forwards. Each test required the same random value on initial read, after restart and in an independent Recovery Kit restore on port 16437. No external LAN reachability claim.

| Guest | Native client operation | Restart | Encrypted recovery | Removal |
| --- | --- | --- | --- | --- |
| PostgreSQL | Insert, commit and select exactly one matching row | Pass | Pass | Pass |
| Redis | SET and GET matching bytes | Pass | Pass | Pass |
| Mosquitto | QoS 1 publish, disconnect and receive retained message from a fresh subscription | Pass | Pass | Pass |

See data357.log and Mac status capture 20270101-142054-Data services recovery rehearsal.webm. Both rehearsal packages were removed and the main server PID remained 26046. Six of 26 functional checks on this disposable build, separate from production qualification. To repeat the data suite, use the 356 environment with DROIDVE_DATA_CHECK=1 and install pg8000, redis and paho-mqtt 2 in the Playwright Python environment.

### 358 — File Browser on the same APK

On NP05J the installed APK digest matched 356 and 357. Mac HTTP through an ADB forward to the isolated guest interrupted a 100 MiB request after 2 MiB. File Browser returned 404 for the partial object. A fresh upload to the same path succeeded. The original, restarted and independently restored service each returned 104857600 bytes with SHA-256 6fba706e0280162ad4bdbca6c219fb222bfed583186018bea7805d39d4d0a3f2. Both guests were removed. This tested internal storage only.

The following Node-RED installation hit the Mac client's 600 second timeout. The combined run therefore failed after the File Browser assertions. See web358.log and Mac 20270101-143437-Web services recovery rehearsal.webm (File Browser results visible at 82 seconds). The runner now polls installation progress and allows 1500 seconds for an install. Select DROIDVE_WEB_CHECK=1 with DROIDVE_LINUX_CHECK=1 and optionally DROIDVE_CHECK_APP=filebrowser or node-red.

### 359–360 — Release preview checkpoint

The Node-RED retry reached flow deployment but the HTTP request timed out. The revised readiness check still needs a device run (web359.log). On the same disposable APK as 356, code-server passed a Chrome file edit, save, reopen, restart and independent encrypted recovery with a fresh authenticated session. Both guests were removed (web360.log, Mac Editor save, restart and recovery clips). Eight of the 26 entries have passed the functional rehearsal on this APK. The production signer, redistribution review, complete matrix and locked 72-hour run remain open. No production release is approved.

### 359 — Node-RED follow-up

The longer installation attempt reported progress through the registry layers. The flow deployment request succeeded, then a GET of the test endpoint exceeded the five-second read timeout. The updated readiness loop has not been verified on the device. See web359.log. This is separate from the earlier successful flow tests.

### 360 — Editor evidence

The Mac used temporary ADB forwarding to the isolated code-server guest. Chrome created proof.txt, edited it and reopened it after saving. New authenticated browser contexts read the expected text after restart and from the separately restored guest. See web360.log. This brings same-build coverage to eight applications. No result here qualifies unrestricted network access or the production signer.

### 361 — Published rc.1 fresh installation and catalogue run, 2 January 2027

The published v0.9.11-rc.1 APK SHA-256 matched SHA256SUMS.txt and [the release record](release.md): fa3c0837c8f49daf124b2a69b4b1832f98e538b75559d7a99e37fcc868756039.

| APK | Signer | Certificate SHA-256 |
| --- | --- | --- |
| Earlier 0.9.11-dev (code 9) | CN=DroidVE Debug, OU=DroidVE, O=DroidVE, C=DE (RSA 2048) | de778ad0d16582536a44615463cb2adeb1663e2a3d290a97521475004531c8a9 |
| Published v0.9.11-rc.1 (code 10) | CN=DroidVE Android Release, O=DroidVE (RSA 4096) | eb4d761fc41197865265d2fe2fec0e21366a737fc8c9ae8fdfa0c1796b2bd2fc |

The different certificates prevent an in-place update from the debug-signed development build. The owner chose to install rc.1 fresh, without a backup, and removed the previous development installation and its data. This run therefore provides no evidence for an upgrade, migration or rollback. The installed package on the REDMAGIC Astra NP05J (Android 16, REDMAGICOS11.0.8_NP05J_EU) reports version code 10, is not marked debuggable, and its APK SHA-256 matched the published file.

First-run setup started a local controller and worker through **Start server**, with notifications and background activity allowed. The Mac reached the HTTPS dashboard through ADB forwarding and over the LAN. The TLS certificate SHA-256 fingerprint matched the one shown in **Host → Node settings**, and signing in with the generated administrator password succeeded.

Each installed test guest was removed after its test. Alpine was restored with the Recovery Kit; the other service restores used a separate backup password. Mac clients used ADB forwarding. A **Limited** result includes services whose lifecycle and encrypted restore worked but whose application-specific data check was not performed, as well as the known Android limitations.

**Summary:** 9 Passed, 15 Limited, 2 Failed and 0 Untested among the 26 catalogue entries; DroidX: Limited.

| Entry | rc.1 result | Evidence and limitations |
| --- | --- | --- |
| Debian | Passed | Fresh install, console os-release & proof file, restart readback, encrypted backup & restore (password), cleanup (30s) |
| Ubuntu | Passed | Fresh install, console os-release & proof file, restart readback, encrypted backup & restore (password), cleanup (27s) |
| Alpine | Passed | Fresh install, console os-release & proof file, restart readback, encrypted backup & restore (kit), cleanup (16s) |
| PostgreSQL | Passed | Fresh install, Mac SCRAM-SHA-256 (postgres/postgres) SQL commit & readback over ADB forward, restart, encrypted backup & restore on port 14212, cleanup (47s) |
| Redis | Passed | Fresh install, authenticated SET/SAVE/GET over ADB forward, restart readback, encrypted backup & restore on port 14210, cleanup (18s) |
| Gitea | Failed | Fresh installation failed with HTTP 400: gitea-debian13-arm64.tar.gz was not found on the controller (HTTP 404). The error asks the user to build the image with scripts/build_appliances.sh. |
| code-server | Limited | Fresh install, authenticated HTTP /login via controller proxy, restart & encrypted backup/restore on port 14203, cleanup (44s). Authenticated login was checked, but saving and reading editor data was not. |
| Mosquitto | Passed | Fresh install, authenticated (admin) QoS 1 retained publish/subscribe over ADB forward, restart readback, encrypted backup & restore on port 14211, cleanup (15s) |
| Node-RED | Passed | Fresh install, / HTTP 200; HTTP flow /rc1test returned RC1-NODERED-OK, restart (HTTP 200), encrypted backup & restore on port 14221 (HTTP 200), cleanup (60s) |
| Home Assistant | Limited | Fresh install, / HTTP 200, restart (HTTP 200), encrypted backup & restore on port 14226 (HTTP 200), cleanup (251s); Android restricts adapter discovery; no physical radio pairing |
| AdGuard Home | Limited | Fresh install, Web UI via proxy (HTTP 200), restart, encrypted backup & restore on port 14202 (HTTP 200), cleanup (21s); Android denies port 53 (custom DNS port required) |
| Pi-hole | Limited | Fresh install, /admin/ HTTP 200, restart (HTTP 200), encrypted backup & restore on port 14229 (HTTP 200), cleanup (28s); custom non-53 DNS port on Android |
| WireGuard | Limited | Controller API created a temporary WireGuard grant and revoked it. Revocation was verified. No tunnel traffic was tested. |
| Nextcloud | Limited | Fresh install, /status.php HTTP 200, restart (HTTP 200), encrypted backup & restore on port 14228 (HTTP 200), cleanup (129s). Only /status.php was checked; WebDAV upload was not tested. |
| Syncthing | Limited | Fresh install, Web UI reachable via proxy (HTTP 200), restart, encrypted backup & restore on port 14200 (HTTP 200), cleanup (22s). Only the web UI was checked; pairing and file synchronization were not tested. |
| File Browser | Passed | Fresh install, authenticated 64 KiB upload/download SHA-256 verified, restart readback, encrypted backup & restore on port 14002, cleanup (23s) |
| Immich | Limited | Fresh photo stack (Immich, PostgreSQL=True, Redis=True), /api/server/ping HTTP 200; admin login and server config HTTP 200; restart and encrypted restore into a separate Immich guest on port 14230 using the original database services; photo upload and a full three-service restore were not tested (104s); all test guests removed |
| PhotoPrism | Limited | Fresh install, /api/v1/status HTTP 200 & session auth (HTTP 200->200), restart, encrypted backup & restore on port 14204, cleanup (118s). API status and authenticated session were checked; photo import was not tested. |
| Jellyfin | Limited | Fresh install, /health HTTP 200, restart (HTTP 200), encrypted backup & restore on port 14224 (HTTP 200), cleanup (102s). Only /health was checked; media playback was not tested. |
| Navidrome | Passed | Fresh install, /ping HTTP 200 + admin account created (HTTP 200) & authenticated login persisted across restart and encrypted restore on port 14201, cleanup (22s) |
| Audiobookshelf | Limited | Fresh install, /healthcheck HTTP 200, restart (HTTP 200), encrypted backup & restore on port 14223 (HTTP 200), cleanup (63s). Only /healthcheck was checked; audio playback was not tested. |
| llama.cpp | Failed | Fresh installation failed with HTTP 400: llama-cpp-debian13-arm64.tar.gz was not found on the controller (HTTP 404). The error asks the user to build the image with scripts/build_appliances.sh. |
| Open WebUI | Limited | Fresh install, /health HTTP 200, restart (HTTP 200), encrypted backup & restore on port 14227 (HTTP 200), cleanup (386s); standalone (llama.cpp unbundled). Only /health was checked in standalone mode; model replies were not tested because llama.cpp could not be installed. |
| Vaultwarden | Limited | Fresh install, / HTTP 200; /alive HTTP 200, restart (HTTP 200), encrypted backup & restore on port 14220 (HTTP 200), cleanup (35s). Only the web UI and /alive endpoint were checked; vault data was not tested. |
| Uptime Kuma | Limited | Fresh install, / HTTP 200, restart (HTTP 200), encrypted backup & restore on port 14225 (HTTP 200), cleanup (190s). Only the web UI was checked; no monitor was created. |
| Grafana | Limited | Fresh install, /api/health HTTP 200; /api/health database=ok, restart (HTTP 200), encrypted backup & restore on port 14222 (HTTP 200), cleanup (107s). Only /api/health was checked; dashboard or database data was not written. |
| DroidX (additional desktop) | Limited | Fresh install and User-Mode Linux boot of Arch Linux ARM; console proof file persisted across stop/start; desktop API returned a frame; encrypted restore into a separate guest read back the file; all test guests removed. Wine and interactive graphics were not tested. |

The fresh controller offered only debian13-minimal-arm64.tar.gz in /api/v1/images. Gitea and llama.cpp refer to local controller images and could not be installed. Bundle these two images or provide a verified download path before 1.0.

The locked 72-hour run was skipped for now by owner decision. Production signing and distribution review remain open. No production release is approved.
