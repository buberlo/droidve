# Temporary WireGuard access

[Documentation](README.md) · [Network troubleshooting](operations.md#troubleshooting)

Use **Host → Remote access** or **App Store → WireGuard → Manage** from the HTTPS dashboard. Generate the client key in a WireGuard client. Paste the client public key, choose an unused UDP port and leave the LAN network empty for dashboard access only. Enter a private IPv4 subnet such as `192.168.1.0/24` to allow TCP and UDP connections to that subnet, or a single `/32` to allow one target. The gateway makes outgoing connections as the tablet. It does not forward broadcast traffic or act as an internet exit.

Choose **Access duration** (1, 5, 15, 30 or 60 minutes) and select **Enable access**. One hour is the default and maximum. The countdown comes from the controller. The grant expires even if the browser is closed. To end it sooner, select **Revoke access**. Set the client address to `10.210.77.2/32` and expand **WireGuard client configuration** to copy the peer section into the client configuration. Replace a private endpoint with your reachable address when away. The default dashboard address is `https://10.210.77.1:8443`. Use the controller port displayed in the dialog if different. While access is enabled, the panel refreshes every three seconds. Relay status describes the connection from the server to the relay. It does not confirm client reachability. New controller certificates include this tunnel address. Builds with automatic address refresh reissue the server certificate under the existing cluster CA if a required address is missing. This changes the server fingerprint. Compare it again on the tablet. If this address is missing from an older server certificate, use the original authenticated server name with a client-side address override. Do not ignore a certificate error. Revoke the grant from Manage when done. A server restart also ends the grant. Key material is not persisted for the session.

## Which endpoint should I use?

With a relay configured, **Standard WireGuard endpoint** selects the address in the displayed peer section. A connected relay is preferred when the dialog initializes. Choose **Direct UDP** on a reachable network or **Self-hosted relay** when direct routing is unavailable. Apply the updated peer section in your WireGuard client. The selector only changes the suggested configuration.

The Android dashboard uses the reported LAN address. If it disappears and you choose direct mode, replace the `HOST` placeholder with a reachable address. Never copy a loopback address from the tablet into a different device. Check the port after a network change. The optional DroidVE client can try a relay after a direct failure when configured for both paths.

On the Astra, cross-device revocation was checked with an actual temporary grant. The address replacement and loss drill used simulated LAN values. Direct and relay traffic ran on a shared network. A successful local test does not establish off-site reachability through a particular router or mobile carrier.

## Optional personal relay

This is an experimental transport for a single peer. Run it on a server you control. Build locally in `core` with `go build -o relay ./cmd/relay`. Provide a TLS certificate and private key for your relay hostname and a private file with a dedicated random token. The relay needs one TCP listener for the tablet and a UDP listener for the client. Limit ingress to the intended peers. The UDP listener pins the first sender address until disconnection. A network change requires a new session.

```sh
umask 077
openssl rand -hex 32 > relay.token
./relay -listen :9443 -udp :51831 -cert fullchain.pem -key privkey.pem -token-file relay.token
```

In Manage, expand **Self-hosted relay**. Enter the secure WebSocket URL ending in `/wireguard`, the UDP address the client can reach and the token. If necessary supply the private CA certificate in PEM format. Keep the CA private key off the tablet. The relay carries WireGuard packets. It observes timing and client addresses. Automatic discovery of public endpoints remains open.

## Diagnostic client

Build `./cmd/wgcheck` locally. Its standard output begins with an ephemeral public key. Send the controller grant JSON over standard input, then wait for the REVOKE line. Revoke via the dashboard and send a newline. The diagnostic uses an isolated network stack, checks the controller certificate against the original host address, and opens short-lived TCP and UDP echo endpoints on a selected private test address. Use a trusted test LAN. A same-LAN demonstration does not verify WAN traversal.

## Optional desktop client

Build from the core directory with `go build -o client ./cmd/client`. The client creates an ephemeral key pair, prints its public key for the dashboard and waits for the server public key. Set the direct and optional relay UDP endpoints to reachable numeric IPv4 addresses. Use the same LAN permission on both sides, or omit it on both. For example, on a private test network run

```sh
./client -host 192.168.1.50 -ca controller-ca.pem -direct 192.168.1.50:51820 -relay 192.168.1.60:51831 -lan 192.168.1.80/32
```

Use a dedicated browser profile with HTTPS proxy 127.0.0.1 port 18843 and open the original HTTPS address. The default dashboard port is 8443. For a controller listening on another port, add `-dashboard-port 9444` (replace 9444 with the actual port) and use that same port in the browser. The separate `-port` option changes only the local CONNECT listener. Only HTTPS CONNECT requests to that address and the allowed IPv4 subnet are forwarded. Other destinations are denied through this proxy. Other programs keep their normal routes. The browser still needs the controller CA. Local processes on the client machine can also use this proxy until the grant expires, so run it on a trusted computer. Stop the client and revoke the peer when finished. Standard WireGuard clients remain the option for UDP applications.

The optional client checks dashboard TLS through the encrypted tunnel and changes endpoints after a failed check. Existing connections may need a reload. The controller reconnects to its configured WSS relay after a disconnect with retry delays up to 30 seconds. Both actions stop providing access after revocation. A same-WLAN test disabled the direct UDP path, verified HTTPS through the relay, restarted the relay, verified HTTPS again and revoked the peer. Internet routing and roaming still require an external test.

## Signed Android rehearsal

With the integrated build environment, Android serial and DROIDVE_RUNTIME_DIR configured, set DROIDVE_ASTRA_IP and DROIDVE_MAC_IP to the private IPv4 addresses of the test devices. Run `bash scripts/archive-check/upgrade/run.sh` on a trusted LAN. Omit both IP variables for an offline upgrade drill. The optional phase starts temporary TCP and UDP echo listeners on the selected Mac interface and grants one WireGuard peer access to that Mac /32 for one minute. Allow the local test listeners through the firewall only on the test network.

The Android instrumentation starts the controller from the signed rehearsal APK. ADB carries the test control messages, public keys and disposable CA. The client verifies the tunnel dashboard address using that CA and checks TCP and UDP over Wi-Fi. After the grant expires, all three requests must fail while a local authenticated check still succeeds. The test only addresses the isolated rehearsal package. It does not install over the main server.

### Optional browser split routing

Add `-pac` to the client command to serve a browser proxy auto-configuration file. Use the printed loopback URL in a dedicated browser profile. With the default local port it is `http://127.0.0.1:18843/proxy.pac`. Select automatic configuration instead of configuring the fixed proxy. Keep the client running while the profile is open. Close the profile before stopping the client.

The policy selects the proxy for the dashboard hostname and literal IPv4 addresses inside the authorized LAN prefix. Use HTTPS and the configured dashboard port. Use numeric addresses for LAN services. Other names go directly to the local network even if their DNS records resolve to home addresses. The policy does not look up names or send unrelated traffic to the tunnel. It provides no direct fallback for selected hosts while loaded. Browser bypass rules and an unavailable configuration file can change browser behavior, so the policy is not a network kill switch. The proxy independently checks CONNECT requests. Leave the option off to disable the local configuration endpoint.

The test suite in core/cmd/client checks endpoint restrictions and runs the generated policy with Node when available, including no LAN, a single host, /24 and /16 networks.
