# DroidVE – Konzept für einen rootlosen Android-Systemmanager

**Arbeitstitel:** DroidVE (von AGY vorgeschlagen; Marken- und Namensprüfung steht aus)
**Stand:** 30.12.2026
**Grundlage:** Entwurf von Codex (gpt-6.3-astra), Kritik von AGY (Gemini 4 Neon), Prüfung der Upstream-Repos
**Kennzeichnung:** **[belegt]** = in Repo/README geprüft · **[Annahme]** = plausibel, nicht geprüft · **[Schätzung]** = grobe Planungswerte · **[offen]** = muss der Prototyp klären

---

## 1. Kernprinzip: installieren, beitreten, zentral verwalten

1. **Ein Telefon braucht nur zwei Schritte:** App installieren und dem Cluster beitreten (QR-Code, 6-stelliger Pairing-Code oder LAN-Erkennung). Danach zeigt die Telefon-App nur noch Status: Knotenname, laufende Gäste, RAM, Temperatur, Akku, Verbindung zum Controller, dazu einen Not-Aus.
2. **Eine zentrale Web-UI für alle Knoten**, im Aufbau wie Proxmox VE: links ein Baum aus Datacenter → Nodes → Gästen, rechts Ansichten für Übersicht, Konsole, Snapshots, Netzwerk, Aufgabenprotokoll. Erstellen, Starten, Stoppen, Klonen, Konsole und Portweiterleitung laufen ausschließlich hier.
3. **Wo der Controller läuft:**
   - **Empfohlen: ein PC im LAN**, also der Mac mini oder das Windows Dev Kit 2023. Er läuft stabil, kennt kein Doze, keinen Akku und keine Hintergrundlimits, und der Browser auf dem PC ist ohnehin Konrads Verwaltungsort.
   - **Optional: ein gewähltes Android-Gerät** (z. B. das Astra) als Controller. Dann läuft dieselbe App mit aktivierter Controller-Rolle, und die Web-UI ist im LAN unter `https://<gerät>:8443` erreichbar.
   - Der Controller speichert Cluster-Zustand, Appliance-Katalog und Aufgaben. Fällt er aus, laufen die Gäste auf den Knoten weiter; nur Verwaltung und neue Platzierungen pausieren.
4. **Möglichst keine Einrichtung pro Gerät von Hand.** Entwickleroptionen sind kein Pflichtschritt (siehe Abschnitt 10). Verbleibende Einmalschritte führt ein Assistent direkt zu den jeweiligen Systemdialogen.

## 2. Vision und Zielgruppen

DroidVE macht aus alten Android-Geräten verwaltbare Knoten, auf denen mehrere vollständige Gastsysteme gleichzeitig laufen: Linux-Server, später Windows (PocketNT/WinDroid), HarmonyOS (Droidmony) und Apple-Systeme (iDroid). Die Basis sind Userspace-Kernel, die die Systemaufrufe des Gastes per seccomp abfangen. Die Gäste laufen nativ auf dem Android-Kernel, ohne Root, ohne VM und ohne Hypervisor. Deshalb sind es keine VMs im Proxmox-Sinn, sondern „Gastsysteme“ mit eigenem Userspace und eigenem Kernelzustand im Userspace.

Darauf bauen drei Bereiche auf:
- **Personal Cloud:** Gitea, Datenbanken, Wikis, Automatisierung als Ein-Tipp-Appliances.
- **Edge-Inferenz:** llama.cpp-Server und Embedding-Dienste als Appliances, verteilt auf mehrere Geräte.
- **Multi-OS-Testfarm:** reproduzierbare Testläufe in verschiedenen Gastsystemen auf alten Geräten.

Zielgruppen: Homelab-Betreiber, Entwickler, Bildungseinrichtungen und alle, die alte Telefone weiter nutzen wollen.

## 3. Abgrenzung

| Projekt | Ansatz | Unterschied zu DroidVE |
|---|---|---|
| [Droidspaces](https://www.droidspaces.org/) | LXC-artige Container mit systemd, Web-Panel, mehrere Container | Braucht Root **[belegt]**; nur Linux |
| [Trierarch](https://github.com/Beauty114514/trierarch-app) | Linux-Workstation mit PRoot (ohne Root), chroot/DroidSpaces (mit Root) | Ohne Root nur PRoot; Desktop-Fokus, keine zentrale Mehrknoten-Verwaltung |
| [Homedroid](https://github.com/sudiptacmd/homedroid) | Termux-basierter Homeserver ohne Root | Einzelgerät, feste Serverdienste, keine Gastsysteme |
| [DroidNode](https://github.com/c0d3g3n13/droidnode) | Android-App als virtueller k3s-Node, Container per proot | Bindet an Kubernetes; keine Vollsysteme, keine eigene Verwaltung |
| **DroidVE** | Userspace-Kernel-Laufzeiten hinter einer Adapter-Schnittstelle | Mehrere Vollsysteme pro Gerät, zentrale Proxmox-artige UI über alle Knoten, Appliances, Testfarm |

Das Alleinstellungsmerkmal ist die gemeinsame Verwaltung verschiedener Userspace-Kernel (Linux, NT, XNU, HarmonyOS) über eine Schnittstelle und eine zentrale UI. Dass es so etwas noch nicht gibt, ist eine Einschätzung aus der Recherche in Runde 2, kein Beweis.

## 4. Architektur

### 4.1 Überblick

```text
  PC-Browser (Mac mini / Dev Kit)          Telefon-App (nur Status)
            │ HTTPS                                │
            ▼                                      │
 ┌───────────────────────────┐                     │
 │ Controller (PC oder       │◄──── mDNS/NSD ───────┤ Beitritt: QR / Code / LAN
 │ gewähltes Android-Gerät)  │                     │
 │ Web-UI · REST · Scheduler │◄══ mTLS, vom Knoten ═┤
 │ Katalog · Aufgaben · DB   │    aufgebaut         │
 └────────────┬──────────────┘                     │
              │ pro Knoten                          │
 ┌────────────▼─────────────────────────────────────▼──┐
 │ Knoten-Agent (gleiches Binary wie Controller)        │
 │ Instanzverwaltung · Port-Proxy · Konsole · Metriken │
 ├──────────────┬───────────────┬──────────────────────┤
 │ Runtime-     │ Runtime-      │ Runtime-Adapter      │
 │ Adapter Linux│ Adapter NT    │ XNU / HarmonyOS      │
 ├──────────────┼───────────────┼──────────────────────┤
 │ Gast :guest01│ Gast :guest02 │ (später)             │
 │ Debian+Gitea │ Debian+llama  │                      │
 └──────────────┴───────────────┴──────────────────────┘
        Android-App-Sandbox · Android-Kernel · ARM64
```

### 4.2 Komponenten

- **Ein portables Kern-Binary (Go oder Rust)** enthält Controller und Knoten-Agent. Dasselbe Binary läuft auf Android (in der App gestartet), auf dem Mac mini und auf dem Windows Dev Kit. AGY hat zu Recht kritisiert, dass Codex' Stack aus fünf Toolchains (Kotlin/Compose, Rust, SQLite, Vue, NDK) den Machbarkeitsnachweis bremst. Die Android-Hülle bleibt dünn: Foreground Service, Beitritt, Status.
- **Web-UI:** statische Web-App, vom Controller ausgeliefert, mit Baum-Navigation wie in Proxmox und xterm.js für Konsolen.
- **Knoten-Agent:** hält die ausgehende, gegenseitig authentifizierte TLS-Verbindung zum Controller. So muss kein Telefon einen eingehenden Verwaltungsport öffnen, und Geräte hinter wechselnden IPs bleiben erreichbar.
- **Runtime-Adapter:** eine Schnittstelle je Gast-OS.

```text
RuntimeAdapter
  probeHost() -> Fähigkeiten des Geräts (Android, Kernel, Seitengröße, RAM, GPU)
  capabilities() -> HEADLESS, MULTI_INSTANCE, TEXT_CONSOLE, GRAPHICAL_CONSOLE,
                    GPU_VULKAN, SNAPSHOT_FS, GUEST_EXEC, PORT_MAPPING
  create(instanceSpec) / start(id) / stop(id) / kill(id)
  status(id) / metrics(id) / logs(id)
  exec(id, cmd) / openConsole(id) -> PTY oder Grafik-Stream
  exportFs(id) / importFs(id)
```
Die UI bietet nur an, was der Adapter meldet.

### 4.3 Instanzmodell

```text
nodes/<node>/instances/<uuid>/
  config.json      Laufzeit, Image, Startkommando, Ports, Ressourcen-Zielwerte
  rootfs/          eigenes Root-Dateisystem der Instanz
  data/            persistente Appliance-Daten
  runtime/         Sockets, PID-Dateien, Logs der Laufzeit (pro Instanz getrennt)
  snapshots/<n>/
```
Zustände: CREATING → STOPPED → STARTING → RUNNING → STOPPING → FAILED. Jede Instanz hat eine eigene Kontrollverbindung zum Agenten, weil PIDs allein nach einem Neustart nicht eindeutig sind.

### 4.4 Storage und Snapshots

- Basis-Images liegen einmal pro Knoten als entpacktes Root-Dateisystem vor.
- **Klone:** vollständige Kopie des Basis-Images **[Schätzung: wenige hundert MB bis ca. 1–2 GB je Debian-Basis]**. Später inhaltsadressierte Ablage gleicher Dateien.
- **Snapshots:** Gast sauber stoppen, Dateisystem kopieren bzw. archivieren, mit Prüfsummen. Ob Copy-on-Write auf dem Android-Dateisystem (meist f2fs oder ext4) nutzbar ist, ist **[offen]**.
- Live-Snapshots mit RAM-Zustand sind nicht Teil des Plans.

### 4.5 Netzwerk ohne Root

- Jeder Gast-Dienst bekommt einen eigenen Loopback-Port, z. B. Gitea 13001 und llama.cpp 18001.
- Der Agent leitet LAN-Ports (z. B. 3000, 8080) per TCP-Proxy auf diese Loopback-Ports weiter. Apps dürfen Ports ab 1024 binden.
- **Einschränkung (AGY):** Ohne Netzwerk-Namespaces kann ein Gast selbst auf `0.0.0.0` binden und den Proxy umgehen. Zwei Gäste mit gleichem Standardport kollidieren. Deshalb setzt die Appliance-Konfiguration die Ports im Gast (z. B. `GITEA__server__HTTP_PORT`), und die Portweiterleitung gilt als Komfortfunktion, nicht als Firewall. Ob sich `bind()` in der Laufzeit pro Instanz umschreiben lässt, ist **[offen]**.
- Zwischen Knoten: direkte LAN-Verbindungen; optional später ein Overlay-Netz.

### 4.6 Konsole, API, Authentifizierung

- **Linux-Konsole:** Pseudoterminal im Gast, per WebSocket an xterm.js in der Web-UI.
- **Grafische Gäste** (Windows, iOS, HarmonyOS): später Bild-Stream plus Eingabe-Injektion. WinDroid bringt ein Web Device Portal mit **[belegt]**, das als Steuerkanal dienen könnte **[Annahme]**.
- **API (Auszug, an Proxmox angelehnt):**
```http
GET  /api/v1/cluster/resources
GET  /api/v1/nodes
POST /api/v1/nodes/{node}/join-token
GET  /api/v1/nodes/{node}/instances
POST /api/v1/nodes/{node}/instances
POST /api/v1/nodes/{node}/instances/{id}/start | stop | clone
POST /api/v1/nodes/{node}/instances/{id}/snapshots
GET  /api/v1/nodes/{node}/instances/{id}/console   (WebSocket)
```
- **Auth:** Ersteinrichtung legt ein Admin-Passwort fest. Sitzungen per Cookie, API-Tokens für Automatisierung, Audit-Log. HTTPS mit eigener Cluster-CA; der Fingerabdruck steht im Beitritts-QR-Code. Cluster- und TLS-Schlüssel auf Android im Android Keystore ablegen, nicht als Datei im App-Verzeichnis, weil Gäste derselben UID Dateien lesen könnten (AGY).

## 5. Mehrere Instanzen gleichzeitig und Isolation ohne Root

| Ansatz | Vorteil | Nachteil | Entscheidung |
|---|---|---|---|
| Mehrere deklarierte Service-Prozesse in einer App (`:guest01`, `:guest02`) | Eine APK, einfaches Onboarding; jeder Prozess startet frisch aus der Zygote, sodass seccomp-Filter eines Gastes nicht an andere vererbt werden **[Annahme]** | Gemeinsame UID: Gäste können Dateien der anderen Instanzen und des Agenten lesen | **Prototyp**, nur mit vertrauenswürdigen Images |
| Mehrere Paket-Klone (eigene applicationId, eigene UID) | Echte UID-Trennung; eigenes 32-Prozess-Budget je Paket **[Annahme]** | Mehrere APKs installieren und aktualisieren; Kommunikation über localhost | **Rückfalloption** und später für stärkere Trennung |
| `android:isolatedProcess` | eigene eingeschränkte Identität | kein Netzwerk- und kaum Dateizugriff; fast alle Syscalls müssten getunnelt werden | **Gestrichen** (AGY) |
| Arbeitsprofil | getrennte App-Daten | Einrichtungsaufwand, schlecht skalierbar | Nicht geplant |

Belegt ist nur, dass NixBox Beta sich neben NixBox mit eigenem Linux installiert **[belegt]**. Das zeigt getrennte Installationen, nicht gleichzeitigen Betrieb in einer UID.

Zu prüfen sind globale Kollisionen: feste Socket-Namen, Shared-Memory-Namen, temporäre Pfade, PID-Dateien, Standardports. Falls die Laufzeit solche Namen fest verdrahtet, müssen sie pro Instanz parametrisiert werden.

**Sicherheitsgrenze:** Ohne Root gibt es keine VM-artige Isolation. DroidVE ist für eigene, vertrauenswürdige Workloads gedacht, nicht für fremde Mandanten.

## 6. Laufzeitvergleich

| Laufzeit | Lizenz **[belegt]** | Quellcode | Android-Minimum **[belegt]** | RAM | Speicher **[belegt]** | GPU | Mehrere Instanzen | Headless |
|---|---|---|---|---|---|---|---|---|
| [PocketLinux](https://github.com/GHDD02/PocketLinux) | GPL-3.0 | öffentlich | 10 (Laufzeit API 29) | unbekannt | unbekannt | Vulkan-ICD + Zink | unbekannt | unbekannt |
| [NixBox](https://github.com/ecooxai/nixbox) | **keine Lizenzdatei** | einsehbar, aber ohne Nutzungsrecht | 13 | unbekannt | ~2,5 GB frei empfohlen | Snapdragon (Turnip/zink) | zweite App-Kennung belegt | unbekannt |
| [PocketNT](https://github.com/everettjf/PocketNT) | GPL-3.0 + Namens-/Icon-Auflagen | öffentlich | 10 | unbekannt | ca. 14 GB | D3D11 über Vulkan | unbekannt | unbekannt |
| [WinDroid](https://github.com/WindySha/WinDroid) | GPL-3.0 | öffentlich | 12, nur 4-KB-Seiten | unbekannt | ca. 4–5 GB | Software (WARP), Vulkan optional | unbekannt | unbekannt |
| [Droidmony](https://github.com/NarYuki/Droidmony) | AGPL-3.0 | öffentlich | 12, Kernel ≥ 4.19 | unbekannt | 13 GB (Desktop 22 GB) | Snapdragon, Mali im Test | mehrere angelegt, eins läuft | unbekannt |
| [iDroid](https://github.com/tiann/iDroid) | GPL-3.0-or-later | öffentlich | GPU ab 11; Kernel ≥ 4.19 | 6 GB min., 8 GB empfohlen | 50 GB für iOS | unterstützte GPUs | mehrere installiert, eins läuft | unbekannt |

Weitere belegte Punkte: PocketLinux ist ein Fork von PocketNT v0.2.5, unterstützt 4-KB- und 16-KB-Seiten und ist bewusst prozessarm gebaut. NixBox bringt echtes systemd, aber dessen Limits und Unit-Sandboxing wirken nicht, und Docker geht nicht. PocketNT verlangt eine Windows-11-Lizenz und wurde bisher nur auf einem Pixel 10 Pro getestet.

**Basis für den Prototyp: PocketLinux.** Es ist GPL-3.0, also rechtlich nutzbar, unterstützt beide Seitengrößen, ist prozessarm, und Debian 13 passt für Gitea und llama.cpp. Risiko: sehr junges Projekt (3 Sterne). NixBox ist technisch interessant, darf aber ohne Erlaubnis des Autors nicht übernommen werden. Fällt PocketLinux aus, dient ein PRoot-Adapter nur als Übergang, damit UI und Cluster weiterentwickelt werden können.

## 7. Appliance-Format

```yaml
apiVersion: droidve/v1
kind: Appliance
metadata: { name: gitea, version: 1.0.0 }
runtime: { adapter: linux-pocketlinux, arch: arm64, base: debian-13 }
image: { url: "...", sha256: "..." }
start: { command: ["/opt/gitea/gitea", "web"], env: { GITEA__server__HTTP_PORT: "13001" } }
ports: [{ name: http, guest: 13001, lan: 3000 }]
volumes: [{ name: data, path: /var/lib/gitea }]
healthcheck: { http: "http://127.0.0.1:13001/api/healthz", intervalSeconds: 30 }
resources: { memoryTargetMiB: 768 }   # Zielwert, keine harte Grenze
requirements: { minRamMiB: 2048, headless: true }
license: { image: "MIT (Gitea)", notes: "..." }
```
Ein Tipp im Katalog der Web-UI wählt einen Knoten (oder lässt den Scheduler wählen), prüft RAM, Speicher und Ports, legt die Instanz an und startet sie. Modellgewichte für Inferenz-Appliances werden getrennt verwaltet. Manifeste sind signiert.

## 8. Cluster und Onboarding

### 8.1 Ablauf auf einem Telefon
1. APK installieren (GitHub Releases, optional über Obtainium).
2. App öffnen. Sie sucht per mDNS/NSD nach einem Controller im LAN.
3. Beitritt: gefundenen Controller antippen und Pairing-Code eingeben, oder den QR-Code vom Controller scannen.
4. Einmal-Assistent (geführt, siehe 8.3).
5. Fertig. Die App zeigt nur Status.

Beim ersten Start eines Geräts, auf dem noch kein Controller existiert, fragt die App wie früher gewünscht: **Controller** oder **Worker**. Standard ist Worker; Controller auf Android ist die Option, wenn kein PC genutzt wird. Ein PC-Controller wird als normales Programm installiert und zeigt beim ersten Aufruf den QR-Code.

### 8.2 Beitritt und Vertrauen
Der QR-Code enthält Controller-Adresse, Fingerabdruck der Cluster-CA und ein kurzlebiges Einmal-Token. Der Knoten erzeugt ein Schlüsselpaar, registriert sich und wartet auf Bestätigung in der Web-UI („Neuer Knoten: RG Rotate – annehmen?“). Danach nur noch mTLS.

### 8.3 Geführte Einmalschritte
- **Benachrichtigungen erlauben:** direkter Systemdialog.
- **Akku-Optimierung ausnehmen:** direkter Systemdialog „Nicht optimieren“.
- **Herstellerspezifische Hintergrundsperren:** gerätespezifische Kurzanleitung mit Direktlink, soweit möglich **[Annahme: je Hersteller unterschiedlich]**.
- **Akkuschonung beim Laden:** Hinweis auf Ladebegrenzung bzw. Bypass-Laden, wo das Gerät es bietet **[Annahme für Astra/Fold7]**.
- **Entwickleroptionen:** nicht erforderlich, solange die Gäste zusammen unter dem Prozesslimit bleiben (Abschnitt 10). Nur als optionaler Expertenmodus.

### 8.4 Scheduling und Ausfälle
- Kriterien: freier RAM und Speicher, Seitengröße, vorhandene Adapter, Temperatur, Akkustand/Ladezustand, bereits laufende Gäste, lokal vorhandene Images und Modelle.
- Heartbeats alle 10 s, nach 45 s ohne Antwort gilt ein Knoten als offline **[Entwurfswerte]**.
- Zustandslose Appliances können auf einem anderen Knoten neu erzeugt werden. Zustandsbehaftete brauchen Replikation oder Backup. Die erste Version stellt nur manuell wieder her.

## 9. Multi-OS-Testfarm

Ein Testauftrag in der Web-UI wählt Gastsystem und Image, der Scheduler sucht einen passenden Knoten. Der Knoten klont den Ausgangszustand, startet den Gast, führt den Test aus und sammelt Logs, Screenshots und Messwerte. Danach wird der Klon gelöscht. Linux-Gäste werden per `exec` gesteuert; für grafische Gäste braucht es einen eigenen Steuerkanal **[offen]**. Ergebnisse gelten nur zusammen mit Hostgerät, Laufzeitversion und Image, weil die Userspace-Kernel nicht jedes Verhalten echter Geräte abbilden. Speicherbedarf ist hoch: iDroid braucht 50 GB frei für iOS **[belegt]**.

## 10. Hintergrundbetrieb auf Android

- Agent und Gäste laufen in einem Foreground Service mit Statusbenachrichtigung. Typ `specialUse` statt `dataSync`, weil `dataSync` ab Android 15 zeitlich begrenzt ist (frühere Recherche: max. 6 h pro 24 h).
- **32-Kindprozess-Limit (Android 12+):** Headless-Appliances ohne Desktop und ohne systemd starten nur wenige Prozesse. PocketLinux ist bewusst prozessarm **[belegt]**. Ziel: alle Gäste eines Geräts zusammen unter 32 Kindprozessen, damit keine Entwickleroption nötig ist **[offen: tatsächliche Prozesszahl messen]**. Reicht das nicht, werden Gäste auf Paket-Klone verteilt, die je ein eigenes Budget haben **[Annahme]**.
- Nach einem Neustart startet der Agent per Boot-Empfänger und fährt als „beim Start aktiv“ markierte Gäste hoch **[Annahme: Hersteller können das blockieren]**.
- Dauerbetrieb muss durch Langzeittests belegt werden.

## 11. Gerätestufen für alte Hardware

Alle Zuordnungen sind **[Schätzung]**.

| Stufe | RAM | Rolle |
|---|---|---|
| Minimal | 3 GB | Nur Agent/Monitoring oder eine sehr kleine Linux-Appliance, Best Effort. Android selbst belegt viel RAM |
| Klein | 4–6 GB | Eine Linux-Appliance |
| Mittel | 8 GB | Zwei leichte Appliances oder kleine Inferenz; iDroid ab 6 GB möglich **[belegt]** |
| Groß | 12 GB+ | Mehrere Gäste, Inferenz, später Windows/HarmonyOS |

- **RedMagic Astra (12 GB):** Entwicklung, erster Worker, optional Controller.
- **Galaxy Z Fold7:** zweiter leistungsfähiger Knoten.
- **RG Rotate (3 GB, Android 12, Unisoc):** Minimal-Stufe; Kompatibilität der Laufzeiten ungeklärt.
- **iPhone/iPad:** nur Browser-Clients für die Web-UI. iDroid-Forks für iOS existieren, sind aber nicht Teil des Plans.
- **Mac mini / Windows Dev Kit:** bevorzugter Controller, Build- und Backup-System. iDroid läuft auch auf arm64-Linux **[belegt]**, ein PC könnte also später selbst Knoten sein.

## 12. Risiken und Gegenmaßnahmen

| Risiko | Gegenmaßnahme |
|---|---|
| Zwei Instanzen in einer App kollidieren | Namen/Ports parametrisieren; Rückfall auf Paket-Klone |
| Headless-Start nicht möglich | Startskripte der Laufzeit anpassen; Desktop-Prozesse nicht starten |
| Keine harten Ressourcenlimits ohne Root | Messen, Zielwerte, Start verweigern bei Überbelegung |
| Gemeinsame UID | Nur vertrauenswürdige Images; Schlüssel im Keystore; später Paket-Klone |
| Android beendet Gäste | Foreground Service `specialUse`, Überwachung, Neustart |
| Hitze und Akkualterung im 24/7-Betrieb | Telemetrie, Lastverteilung, Ladebegrenzung |
| Flash-Verschleiß | Logrotation, Schreiblast senken, Backups auf PC |
| Junge Upstream-Projekte | Versionen festschreiben, eigene gepflegte Forks, Regressionstests |
| Google Play beschränkt Nachladen von Code **[Annahme]** | Verteilung über GitHub Releases/F-Droid; Updates zentral aus der Web-UI anstoßen |

**Lizenzen:**
- PocketLinux, PocketNT, WinDroid (GPL-3.0) und iDroid (GPL-3.0-or-later) dürfen unter GPL-Bedingungen eingebunden werden. DroidVE selbst wird dann GPL-3.0.
- PocketNT verlangt, dass geänderte Versionen anders heißen und ein anderes Icon haben **[belegt]**.
- Droidmony ist AGPL-3.0: Bei Netzwerknutzung muss der Quellcode angeboten werden. Eine Trennung als eigenes Runtime-Paket mit Protokollgrenze ist zu prüfen.
- NixBox hat keine Lizenz und wird nicht übernommen.
- **Proprietäre Gast-Images:** Windows, Windows 10 Mobile, HarmonyOS- und Apple-Firmware werden nicht mitgeliefert. Der Nutzer stellt eigene Images bereit bzw. lädt sie wie in den Original-Apps vom Hersteller; die Einhaltung der Herstellerlizenzen liegt beim Nutzer. Der Import prüft Format, Architektur und Prüfsumme.

## 13. Roadmap

| Phase | Inhalt | Abnahmekriterium |
|---|---|---|
| P0 Machbarkeit | PocketLinux unverändert auf dem Astra | Debian startet ohne Root reproduzierbar |
| P1 Headless + 2 Instanzen | Desktop entfernen; Gitea und llama.cpp in zwei Instanzen | Beide laufen gleichzeitig, ein Gast lässt sich neu starten, während der andere weiterläuft |
| P2 Zentrale Web-UI | Controller auf dem Mac mini, Proxmox-artige UI; Astra tritt per QR/Code bei | Vom PC aus beide Gäste starten/stoppen, Status, Logs, Konsole |
| P3 Zweiter Knoten | Fold7 tritt bei, Appliance wird dort platziert | Zweiter Knoten erscheint im Baum, Gast läuft dort und ist im LAN erreichbar |
| P4 Snapshots, Klone, Ports | Snapshot/Restore, Klonen, Portweiterleitung | Wiederherstellung mit geprüften Prüfsummen |
| P5 Appliance-Katalog | Ein-Tipp-Installation | Gitea und llama.cpp aus Manifest installierbar |
| P6 Weitere Laufzeiten | NT-Adapter (PocketNT oder WinDroid) | Windows-Gast über dieselbe API und UI steuerbar |
| P7 Testfarm | Automatisierte Testläufe | Klonen, Test, Artefakte, Löschen reproduzierbar |

Aufwand P0–P3: **[Schätzung]** etwa 4–10 Personenwochen; Änderungen am Userspace-Kernel können das deutlich erhöhen.

## 14. Prototypplan für das Astra

```text
Mac mini (Controller)                         RedMagic Astra (Worker, ohne Root)
┌──────────────────────────┐   mTLS   ┌────────────────────────────────────┐
│ Web-UI https://…:8443    │◄════════►│ Agent (Foreground Service)         │
│ Baum: Datacenter         │          │  ├─ :guest01 Debian 13 → Gitea     │
│  └ astra                 │          │  │    127.0.0.1:13001 → LAN :3000   │
│     ├ gitea              │          │  └─ :guest02 Debian 13 → llama.cpp │
│     └ llama              │          │       127.0.0.1:18001 → LAN :8080  │
└──────────────────────────┘          └────────────────────────────────────┘
```

Ressourcen **[Schätzung]**: Android und Reserve 4–5 GB, Agent und Laufzeiten 150–300 MB, Debian + Gitea 0,5–1 GB, Debian + llama.cpp 2–4 GB. Mindestens 25 GB freier Speicher. Kleines GGUF-Modell mit 1–3 Mrd. Parametern, 4-Bit, zuerst auf der CPU.

Schritte:
1. Gerät erfassen: Seitengröße, Kernel, RAM, Prozesslimit.
2. PocketLinux unverändert starten.
3. Headless-Betrieb: Labwc und Desktop-Dienste nicht starten; Prozesszahl messen.
4. Gitea starten, Push/Pull vom Mac mini.
5. Zweite Instanz in eigenem Service-Prozess mit eigenem Root-Dateisystem; llama.cpp-Server starten, Anfrage über die API.
6. Parallelbetrieb unter Last.
7. Controller auf dem Mac mini, Beitritt des Astra per QR-Code, Steuerung über die Web-UI.
8. Dauerlauf: Display aus, Netzunterbrechung, Temperatur und Akku protokollieren.

Abnahme:
- Beide Instanzen laufen mindestens 8 Stunden gleichzeitig.
- Gitea nimmt Push/Pull an, llama.cpp antwortet über das LAN.
- Vom PC aus lassen sich beide unabhängig starten und stoppen; Status, RAM und Logs sind sichtbar.
- Das Astra wurde nur per App-Installation und QR-Beitritt eingerichtet, ohne Entwickleroptionen.
- Kein Root, kein entsperrter Bootloader.
- Danach 72-Stunden-Test.

## 15. Wo Codex und AGY uneinig waren

- **Bedienung und Roadmap:** Codex plante eine lokale Web-UI auf dem Gerät und den Cluster erst in P6. AGY wollte Control Plane und Agent von Anfang an trennen, eine minimale Telefon-UI und die zentrale UI auf PC oder gewähltem Telefon, mit Mehrknoten-Verwaltung in P2/P3. **Entscheidung:** AGY folgen, passend zu Konrads neuer Vorgabe.
- **Isolation:** Codex führte `isolatedProcess` als spätere Option. AGY hält das wegen fehlendem Netz- und Dateizugriff für untauglich. **Entscheidung:** gestrichen.
- **Stack:** Codex schlug Kotlin/Compose, Rust, Vue und Binder vor. AGY empfahl ein portables Binary für Android und PC. **Entscheidung:** AGY folgen.
- **Netzwerk:** AGY wies darauf hin, dass ein Loopback-Proxy ohne Netzwerk-Namespaces keine Sicherheitsgrenze ist. **Übernommen.**
- **Einig:** PocketLinux als Basis, NixBox wegen fehlender Lizenz nicht übernehmen, Runtime-Adapter mit Fähigkeiten, keine Live-Snapshots, Astra-Testplan mit CPU-Inferenz zuerst.

## 16. Offene Fragen für den Prototyp

1. Läuft PocketLinux auf dem Astra (Android 16)?
2. Startet Debian headless, und wie viele Prozesse braucht eine Appliance?
3. Laufen zwei Laufzeit-Instanzen in einer App gleichzeitig, und welche globalen Namen kollidieren?
4. Sind Gastdienste über Loopback und LAN erreichbar?
5. RAM-Bedarf je Instanz?
6. Läuft llama.cpp mit Vulkan in PocketLinux?
7. Überleben Agent und Gäste Display-aus und Neustart?
