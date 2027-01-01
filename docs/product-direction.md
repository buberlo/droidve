# DroidVE as a personal server

A spare Android device can host a private development service even when the laptop is away. The tablet is the server, its local control panel and the place to approve interactive access. The browser on a Mac is another view of the same host. Start with one host. Surface node selection and placement when a second worker joins.

## The first afternoon

1. Open DroidVE. Show the host name, connection state and management address. Keep the existing inventory in view.
2. On the Mac, sign in and choose **New Guest → Linux service → Gitea**. Review the name, memory and destination. Keep start commands and custom storage under **Advanced settings**. After deployment, open Gitea from its row. A working endpoint is stronger evidence than a running process.
3. Add a Debian shell and open its terminal. The shell and Gitea should keep working while an interactive guest is open.
4. For a graphical environment, choose **Interactive session**. Set up and start it on the tablet. On the Mac the row tells the user when to share and when to connect. One browser can connect. A status message never grants access. File and clipboard permissions start off and expire with the session.
5. For a separate kernel, choose **ISO virtual machine**. Report hardware support before a large download. On hosts without KVM, keep media import available and explain why boot is unavailable. Never fall back to software CPU emulation.

Keep one searchable inventory. A service, session and VM have different controls because their lifecycles differ. Show the actual guest name throughout setup. Avoid asking users to learn engine names to pick a task. Offer manual overrides for compatible alternatives.

## Boundaries that matter

- Native Linux services share the Android kernel. Native Apple and Windows environments use compatibility layers. All integrated runtimes share the app identity and must run trusted software.
- Apple profiles share a runtime. Warn before switching away from an active guest. Interactive access needs a foreground tablet and time-limited consent. Never treat a Mac request as permission to switch or unlock a guest.
- Storage, temperature, Android power management and Wi-Fi stability affect every service. The address, health and last successful connection should be easy to find. A stale report must never be shown as proof of availability.

## Next experiments and release gates

These are proposed acceptance tests. The device report records actual results.

| Priority | User outcome | Evidence required |
| --- | --- | --- |
| 1 | Leave the tablet on a shelf | Monitor a locked host for 72 hours with an independent LAN client. Record separate checks for controller, Debian shell and Gitea. Log gaps, battery and temperature. After an isolated Wi-Fi interruption, measure time until all three respond. Target 30 seconds from reconnection. |
| 2 | Get real work done from a Mac | Provide a service link and copyable connection details for the services actually enabled. From a fresh browser session, open a shell and push a disposable commit to a test Gitea repository without consulting documentation. Target two minutes after provisioning. |
| 3 | Recover a broken service | Back up an isolated test service to the Mac. Restore under a new name and port, verify Git object IDs and database integrity, then remove the test copy. Keep the original intact. |
| 4 | Approve a desktop at the desk | Request a session from the Mac, approve locally on the tablet and connect to the requested guest. Test rejection, expiry, a second browser, and tablet lock. No unattended takeover. |

Longer term, use the same inventory for several retired phones. Show which nodes can host a workload before selection. Keep the first device useful without any cluster configuration.
