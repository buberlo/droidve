# App Store and device results

[Documentation](README.md) · [Operating guide](operations.md) · [Detailed evidence](v1-current.md#catalogue)

This is the 1 January 2027 preview checkpoint. In **App Store**, search by application or category. Expand **Astra test** to see what the development team checked. Use the result filter to isolate limited applications. **Experimental** describes support maturity. The live guest status and the historical test badge answer different questions.

## How to read the results

* **Store** reproduces the development reports compared in the Android WebView and Mac Chrome during rehearsal 355. These are historical results from several builds. Older installed APKs may contain earlier reports.
* **Repeat** covers one installed ARM64 rehearsal APK, SHA-256 `533f1ddb4e9efa670492995a98cd137e3540b3187e282448ad884b875ecb5b33`. A pass requires installation, a functional check from the Mac, restart, data readback, encrypted recovery into another guest and removal. The private test controller and worker ran on the Astra. Mac clients used ADB forwarding. This does not certify external connectivity.
* **Open** means the comparable check has not been completed on that APK. **Retry** identifies an incomplete attempt. WireGuard has a separate network test because it is a built-in controller feature.
* Eight of 26 entries passed the repeat. The other 18 still need evidence. The 27th card is an additional Linux desktop. See the original records for [shells](v1-current.md#356--three-linux-shells-on-one-signed-rehearsal-apk), [databases and MQTT](v1-current.md#357--postgresql-redis-and-mosquitto-on-the-same-apk) and [File Browser](v1-current.md#358--file-browser-on-the-same-apk). The editor follow-up is in the [editor checkpoint](v1-current.md#359360--release-preview-checkpoint).

## Linux

| Entry | Store | Repeat | What the check establishes |
| --- | --- | --- | --- |
| Debian | Passed | Pass | A Debian shell returned its OS ID and a random file after both starts. This run used the bundled ARM64 base. |
| Ubuntu | Passed | Pass | Ubuntu Base returned the saved file in a fresh shell and in the restored copy. |
| Alpine | Passed | Pass | The minimal shell retained its file. An earlier drill also checked three incremental recovery points. |

These templates share Android's kernel. For a graphical guest with a separate Linux kernel see [DroidX](droidx.md).

## Development

| Entry | Store | Repeat | What the check establishes |
| --- | --- | --- | --- |
| PostgreSQL | Passed | Pass | A client committed a row and read exactly one matching value after restart and recovery. |
| Redis | Passed | Pass | An authenticated SET and GET returned identical bytes after restart and recovery. |
| Gitea | Passed | Open | A repository accepted a push. The restored Git HEAD matched and SQLite passed its integrity check. |
| code-server | Passed | Pass | Chrome edited and saved a file. Fresh authenticated editor sessions reopened it after restart and recovery. |

For a new Gitea deployment, set a unique 16–128 byte administrator password and sign in as `server-admin`. New installations disable public registration. Existing installations retain their previous policy. Keep raw LAN forwarding off.

## Smart home

| Entry | Store | Repeat | What the check establishes |
| --- | --- | --- | --- |
| Mosquitto | Passed | Pass | A fresh subscriber received a retained QoS 1 publication after the publisher disconnected, after restart and after recovery. |
| Node-RED | Passed | Retry | Earlier deployments returned the expected HTTP flow response. The repeat hit an install timeout, then a five-second flow request timeout after deployment. The revised readiness check awaits a run. |
| Home Assistant | Limited | Open | A virtual light changed state before and after recovery. Android restricted adapter discovery. Physical devices and radio pairing remain unverified. |

The supplied Node-RED setup disables the exec node and external function modules. Restrict editor access to trusted users.

## Network

| Entry | Store | Repeat | What the check establishes |
| --- | --- | --- | --- |
| AdGuard Home | Limited | Open | Allowed and blocked DNS answers over UDP and TCP on port 15354. Android denied port 53. |
| Pi-hole | Limited | Open | Admin login and DNS filtering with a custom loopback build. LAN forwarding was checked separately on port 15359. |
| WireGuard | Limited | Open | Dashboard access, selected LAN TCP and UDP, relay failover and revocation worked on a shared network. Internet roaming remains unverified. |

The DNS ports are test examples. Clients that only accept a DNS host on port 53 cannot use those custom ports directly. Test a single client before changing any network-wide setting. See [temporary access](remote-access.md) for the distinction between direct and relayed connections.

## Private cloud

| Entry | Store | Repeat | What the check establishes |
| --- | --- | --- | --- |
| Nextcloud | Passed | Open | Automatic SQLite setup and a 64 KiB WebDAV upload and download. A restored file matched the source. |
| Syncthing | Passed | Open | A newly paired Mac exchanged three changes in alternating directions after recovery. Keep the original identity offline while testing its copy. |
| File Browser | Limited | Pass | After interruption at 2 MiB the partial object returned 404. A 100 MiB retry, restart and restored download had identical SHA-256 values on internal storage. Physical external storage is still open. |

## Photos

| Entry | Store | Repeat | What the check establishes |
| --- | --- | --- | --- |
| Immich | Passed | Open | Automatic dependency setup and a separate recovery drill were exercised. Camera metadata found two photos. Both files matched after restart. |
| PhotoPrism | Passed | Open | Indexing and camera search found the imported photos after recovery. The checked file matched. |

For Immich, preserve PostgreSQL and Redis alongside the front end and photo files. Record which ports and instances the front end uses. Follow the [stack recovery procedure](server-recovery.md#immich-with-postgresql-and-redis).

## Media

| Entry | Store | Repeat | What the check establishes |
| --- | --- | --- | --- |
| Jellyfin | Passed | Open | Direct H.264 playback and seeking worked after recovery. Transcoding was not tested. Network change monitoring is disabled. |
| Navidrome | Passed | Open | Authenticated streaming returned all 36,023 test bytes before and after recovery. |
| Audiobookshelf | Passed | Open | The test stream resumed at 32 seconds after restart and encrypted recovery. |

## Local AI

| Entry | Store | Repeat | What the check establishes |
| --- | --- | --- | --- |
| llama.cpp | Passed | Open | A local GGUF model generated text, served a client and responded again on a restored port. |
| Open WebUI | Passed | Open | Two replies came from a local model. The original login worked after recovery. |

Start the model first. When multiple model servers are available, select the intended instance explicitly. After a restore, check the linked service and its new port before starting the front end.

## Security

| Entry | Store | Repeat | What the check establishes |
| --- | --- | --- | --- |
| Vaultwarden | Passed | Open | A synthetic secure note was saved, hidden on lock and read after unlock and recovery with a local HTTPS proxy. This was a functional test. No independent security review is claimed. |

## Monitoring

| Entry | Store | Repeat | What the check establishes |
| --- | --- | --- | --- |
| Uptime Kuma | Passed | Open | A controlled HTTP target changed from 200 to 503 and back. The restored monitor also detected outage and recovery. |
| Grafana | Passed | Open | The series 12, 19, 15, 24, 18 returned after restart. The restored database matched. |

## Additional desktop

**DroidX · Arch Linux ARM** has a Limited development result outside the 26 entries. The Astra ran an independent User-Mode Linux kernel, the Aurora desktop and a Wine ARM64 editor. The guest has no demonstrated hardware VM isolation or GPU acceleration. Check [page size, disk space, initial passwords and shutdown](droidx.md) before installation.

## Published rc.1 on the main Astra

On 2 January 2027 the published v0.9.11-rc.1 APK was installed fresh on the main REDMAGIC Astra NP05J. It uses a different signing certificate from the earlier debug-signed development build and cannot update that build in place. 9 Passed, 15 Limited, 2 Failed and 0 Untested among the 26 catalogue entries; DroidX: Limited. See [evidence 361](v1-current.md#361--published-rc1-fresh-installation-and-catalogue-run-2-january-2027). Gitea and llama.cpp could not be installed because their image archives were missing from the fresh controller. The historical tables above retain their earlier results.

| Entry | Published rc.1 |
| --- | --- |
| Debian | Passed |
| Ubuntu | Passed |
| Alpine | Passed |
| PostgreSQL | Passed |
| Redis | Passed |
| Gitea | Failed |
| code-server | Limited |
| Mosquitto | Passed |
| Node-RED | Passed |
| Home Assistant | Limited |
| AdGuard Home | Limited |
| Pi-hole | Limited |
| WireGuard | Limited |
| Nextcloud | Limited |
| Syncthing | Limited |
| File Browser | Passed |
| Immich | Limited |
| PhotoPrism | Limited |
| Jellyfin | Limited |
| Navidrome | Passed |
| Audiobookshelf | Limited |
| llama.cpp | Failed |
| Open WebUI | Limited |
| Vaultwarden | Limited |
| Uptime Kuma | Limited |
| Grafana | Limited |
| DroidX (additional desktop) | Limited |
