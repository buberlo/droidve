# RedMagic Astra • v0.1.2-mvp • 2026-12-30

## Reproduce the Mac and Android check

1. Build the Go binaries, Android runtime and APK as described in the README. Use the ARM64 Debian minimal and Gitea tarballs from v0.1.1-mvp, checked against that release's SHA256SUMS.txt. Place them with the appliance YAML files. For this test use Gitea guest port 13001 and LAN port 0 in the instance request, disabling direct phone forwarding.
2. Run the Mac controller with a persistent data directory, the image directory, the Mac's current HTTPS LAN URL and the extra flags below. This profile reserves one local port for Gitea. Use a larger port range for multiple HTTP services.

       --proxy-bind 127.0.0.1 --proxy-port-start 20000 --proxy-port-end 20000

3. Install the APK, create a pairing ticket and open its join URI on the worker. Confirm the connection to the Mac. The controller sends the CA with its leaf. The pinned agent verifies the leaf against that CA and checks the hostname.
4. Deploy debian-shell and gitea. Open https://127.0.0.1:8443 on the Mac. In the Debian Console run pwd, cat /etc/debian_version and uname -m. Expect /root, 13.8 and aarch64.
5. On the Gitea Summary tab open the service. Check http://127.0.0.1:20000/api/healthz and sign in. Create a private repository, push a commit, clone into a second directory, then push another commit and pull there. Compare files after the pull.
6. Stop each guest while using the other, start it again and test Restart. Check the phone process list as well as dashboard status. Restart the Mac controller and repeat the console and repository checks.

## Observed on NP05J

Android 16, ARM64, 4096-byte pages, debug-signed APK, USB installation and join URI via ADB. Guest control and Git used the LAN WebSocket connection. Both guests ran under the ordinary app UID. Chrome exercised dashboard login, shell commands, Gitea restart and repository sign-in. Cache and SQLite health passed. Git push, clone and subsequent fast-forward pulls matched. Gitea stopped without leaving a replacement process. Both guests stayed up during the controller restart and the worker reconnected.

One idle sample showed approximately 325 MiB RSS for Gitea, 1.8 MiB for the shell and 17 MiB for the Go worker. Each read 0% CPU in that one-second sample. Instance directories occupied 342 MiB and 112 MiB respectively, excluding image cache. These are spot checks, not load or endurance measurements.

Android denied hardlink creation during extraction. The extractor copies regular files and their guest metadata in this case, so hardlink inode sharing is lost. The runtime distinguishes its own syscall traps from inherited denials and reports unavailable calls to guests. Only trusted guest images should be used.

Not exercised here: camera scanning, installation without developer options, boot recovery, long-duration battery and thermal behavior, 16 KiB pages, other OEMs and llama.cpp.
