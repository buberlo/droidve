# DroidVE – Native Gäste und ISO-VMs

DroidVE soll auf dem RedMagic Astra virtuelle Maschinen aus ISO-Dateien erstellen können. Geeignete Systeme sollen ihre Programme direkt auf der ARM-CPU ausführen, um den Aufwand der Emulation zu vermeiden. Das Tablet betreibt bereits Controller und Worker. Das Dashboard ist in der Android-App und vom Mac aus erreichbar.

**Änderung vom 30.12.2026.** Weitere x86- und x64-Installationen auf dem Astra entfallen wegen der Emulationsgeschwindigkeit. Die Profile bleiben manuell verfügbar. Der Test von Windows 11 x64 endete bei 25 %. Für v0.6.0 und v0.7.0 haben die ARM64-VM und PocketNT Vorrang. Die x86- und x64-Programme in PocketNT bleiben Teil des Vergleichs. Der [Testbericht](vm-testing.md) enthält die Ergebnisse.

**Aktuelle Vorgabe vom 30.12.2026.** ARM64-Programme laufen bevorzugt direkt über PocketLinux, PocketNT oder iDroid. Für vollständige Gäste mit eigenem Kernel ist KVM zwingend. Ohne KVM bleibt der ISO-Start gesperrt. Die folgenden ursprünglichen Emulationsziele und Tests gelten nur noch, soweit sie mit dieser Vorgabe vereinbar sind.

## Umfang

- ARM64, x86 und x64 unterstützen, einschließlich Linux und Windows.
- Windows XP, 7, 10 und 11 auf dem Astra installieren und jeweils Bootzeit und Bedienbarkeit prüfen.
- Eine ISO-Datei als Installationsmedium für eine neue VM auswählen.
- Installationsmedien über Android, Browser, USB, NAS, URL oder den Betriebssystemkatalog beziehen.
- Manuelle Installation und automatische Schnelleinrichtung für unterstützte Systeme anbieten.
- Einen vollständigen Remote-Desktop in der Android-App und im Mac-Browser anbieten.
- Virtuelle Festplatten wahlweise im internen Speicher, auf einer USB-SSD oder auf Netzwerkspeicher ablegen.
- Netzwerkplatten über SMB, NFS und iSCSI unterstützen.
- Für geeignete Systeme einen CPU-nativen Betrieb nach dem Vorbild von NixBox anbieten.
- PocketNT für Windows-Programme auf ARM64 unterstützen.
- Über iDroid iOS, iPadOS, macOS, watchOS und tvOS unterstützen.
- Die vorhandenen Debian- und Gitea-Gäste mit ihren Daten erhalten.

## Betriebsarten

**Nativer Gast.** [NixBox](https://github.com/ecooxai/nixbox#how-it-works) führt Linux-Programme mit dem Kernel des Android-Geräts aus. Auch die vorhandenen Debian- und Gitea-Gäste laufen bereits auf diesem Weg mit DroidVEs eigener PocketLinux-Laufzeit. Ein passendes ARM64-Dateisystem kann dafür als Installationsquelle dienen. Ob sich dieses direkt aus einer bestimmten ISO gewinnen lässt, ist je Medium zu prüfen.

**PocketNT.** [PocketNT](https://github.com/everettjf/PocketNT#install) führt Windows-11-ARM64-Programme direkt aus und übersetzt x86- und x64-Programme. Die Einrichtung setzt laut Projekt eine Windows-11-Lizenz und rund 14 GB freien Speicher voraus. PocketNT lädt Windows-Komponenten von Microsoft. Ein Import beliebiger Windows-ISOs ist nicht belegt. Das integrierte Modul erreichte auf dem Astra den Windows-Desktop. ARM64-, x64- und x86-Testprogramme lieferten dieselbe Prüfsumme. Die temporären Installationen wurden entfernt. Diese Prüfung zählt getrennt von den fünf vollständigen Windows-Installationen.

**iDroid.** Für alle fünf Apple-Systeme dient die passende Firmware als Quelle. Die folgende Tabelle zeigt den [Stand von iDroid](https://github.com/tiann/iDroid#supported-systems). Alle fünf integrierten Profile erreichten auf dem Astra die Oberfläche und ließen sich vom Mac bedienen. Die [Abnahmematrix](vm-testing.md#milestone-acceptance) trennt diese Ergebnisse von den offenen Fernsteuerungstests.

| System | Stand bei iDroid | Benötigter freier Speicher laut Projekt |
|---|---|---|
| iOS | Am weitesten entwickelt | 50 GB |
| iPadOS | Unterstützt | 50 GB |
| macOS | Experimentell | 65 GB |
| watchOS | Experimentell | 24 GB |
| tvOS | Experimentell | 26 GB |

Nach den Tests blieben beide iOS-Installationen erhalten. Am 31.12.2026 waren rund 35 GiB frei. Für einen erneuten Test des iPadOS-Helfers reicht der freie Speicher derzeit selbst mit lokaler Firmware nicht aus.

**Vollständige VM.** Wenn ein eigener Kernel, ein regulärer ISO-Installer oder ein anderer Prozessortyp benötigt wird, soll der VM-Modus zur Verfügung stehen.

## Auswahl der Laufzeit

**Automatische Empfehlung mit manueller Auswahl.** DroidVE empfiehlt für das gewünschte System und das gewählte Medium die voraussichtlich schnellste kompatible Laufzeit. Vor der Installation kann der Nutzer die Empfehlung ändern und bei passendem Medium eine vollständige VM wählen. Wenn eine Alternative eine andere Quelle benötigt, erklärt der Assistent den Wechsel vor dem Start.

| Beispiel | Empfehlung | Alternative |
|---|---|---|
| Vorbereitetes Debian-ARM64-Dateisystem | Nativ mit PocketLinux | Für den vollständigen Installationsablauf eine bootfähige ISO wählen |
| Windows 11 vom x64-Installationsmedium | Vollständige VM | Für PocketNT die Windows-11-ARM64-Einrichtung wählen |
| Unterstützte Apple-Firmware | iDroid | Nur nachweislich kompatible Alternativen anbieten |

## Medienbibliothek und Betriebssystemkatalog

DroidVE bietet sechs Quellen für Installationsmedien an. Der Nutzer kann eine Datei auf Android auswählen, sie vom Mac im Browser hochladen, auf einer USB-SSD oder einem NAS auswählen, eine Download-URL angeben oder ein System im integrierten Katalog wählen.

**Katalog.** Der Nutzer wählt das Betriebssystem aus und startet die Einrichtung aus einer offiziellen Quelle, sofern verfügbar. Eigene Installationsmedien bleiben möglich. Für Windows XP und 7 ist bisher kein öffentlicher Herstellerdownload bestätigt. Eigene Installationsmedien für beide Versionen fehlen. Die Installationstests auf dem Astra bleiben offen, bis geeignete Medien aus einer autorisierten Quelle verfügbar sind.

**Vorschlag zur Bedienung.** Jeder Eintrag zeigt System, Version, Architektur, Quelle, Platzbedarf und passende Laufzeiten. Die Schaltfläche zeigt je nach Verfügbarkeit „Herunterladen“, „Beim Hersteller öffnen“ oder „Eigene Datei auswählen“. Mehrere VMs können dieselbe ISO schreibgeschützt verwenden.

Als Quellen kommen beispielsweise [Debian](https://www.debian.org/CD/netinst/) und [Ubuntu Server](https://ubuntu.com/download/server/arm) mit geprüften Downloads infrage. Für Windows soll der Katalog zur Medienauswahl bei Microsoft führen, wenn ein direkter Bezug nicht möglich ist. [PocketNT](https://github.com/everettjf/PocketNT/blob/main/docs/windows-image.md) und iDroid haben eigene Einrichtungsabläufe.

## Installation

**Manuell.** Bei einer vollständigen VM startet der Nutzer den Installer von der gewählten ISO und steuert ihn über die grafische Konsole.

**Automatisch.** Für unterstützte Systeme bietet der Assistent eine Schnelleinrichtung an. Er fragt die benötigten Einstellungen vor dem Start ab und führt die Installation mit diesen Werten aus.

**Vorschlag für die Übergabe.** DroidVE zeigt an, welche Kombinationen aus System, Version und Medium automatisch eingerichtet werden können. Braucht der Installer eine Eingabe, zeigt das Dashboard „Eingabe erforderlich“ und öffnet auf Wunsch die laufende Konsole. Eine begonnene Installation bleibt dabei erhalten.

**Automatische Installation prüfen.** Für [Debian](https://www.debian.org/releases/stable/amd64/apbs02.en.html) kommt Preseed infrage, für [Ubuntu Server](https://canonical-subiquity.readthedocs-hosted.com/en/latest/tutorial/providing-autoinstall.html) Autoinstall. Für [Windows 10 und 11](https://learn.microsoft.com/en-us/windows-hardware/manufacture/desktop/windows-setup-automation-overview) soll DroidVE eine temporäre Autounattend.xml bereitstellen. Windows 7 separat prüfen und für XP einen eigenen Versuch mit WINNT.SIF einplanen.

Nur eindeutig zugewiesene, leere virtuelle Platten automatisch partitionieren. Bei unklarer Zuordnung anhalten. Dauerhafte Kennwörter und Produktschlüssel aus Vorlagen und Protokollen heraushalten.

## Remote-Desktop

**Vollständiger Remote-Desktop auf beiden Geräten.** Die Android-App und der Mac-Browser sollen Bild, Ton, Touch, Maus, Tastatur, Vollbild, Zwischenablage und Dateiübertragung unterstützen. Die vorhandene Textkonsole bleibt erhalten.

**Vorschlag für die Abnahme.** Auf dem Tablet das Bootmenü öffnen und die Installation starten. Im Mac-Browser dieselbe Sitzung übernehmen, die Installation abschließen und ohne eingelegte ISO von der virtuellen Platte starten. Anschließend auf beiden Geräten Audio und Eingaben testen, Text in beide Richtungen kopieren und eine Datei hin und zurück übertragen. Den Inhalt nach der Übertragung vergleichen.

Für jede Laufzeit ist einzeln zu prüfen, welche Funktionen bereits im Installer bereitstehen und welche zusätzliche Software im Gast benötigen. Offene Funktionen sollen im Dashboard als solche erkennbar sein.

**Technischer Vorschlag.** Die VM-Konsole über einen privaten [QEMU](https://www.qemu.org/docs/master/system/invocation.html)-Socket und eine authentifizierte Verbindung mit [noVNC](https://github.com/novnc/noVNC) bereitstellen. Ton separat übertragen. Nur ein Gerät gleichzeitig steuert die Sitzung. Zwischenablage und Dateiaustausch je Sitzung freigeben. Für [iDroid](https://github.com/tiann/iDroid/blob/main/docs/development.md) und [PocketNT](https://github.com/everettjf/PocketNT/blob/main/docs/use.md) jeweils zuerst Bild, Eingabe und Ton im Browser erproben.

## Technische Ausgangslage

Der [bisherige Adapter](../core/internal/runtime/pocketlinux.go) startet Prozesse in einem entpackten Linux-Dateisystem. Für die Installation von einer ISO muss DroidVE einen eigenen Gastkernel booten. Auf dem Astra war bei der Prüfung kein /dev/kvm verfügbar. Als Vorschlag steht [QEMU mit Softwareemulation](https://www.qemu.org/docs/master/about/emulation.html) zur Prüfung. Die Geschwindigkeit ist offen.

Auf dem Astra waren rund 32 GiB frei. [Windows 11](https://learn.microsoft.com/en-us/windows/whats-new/windows-11-requirements) verlangt mindestens 4 GB RAM, 64 GB Speicher, TPM 2.0 und Secure-Boot-fähige UEFI-Firmware. Eine dynamisch wachsende virtuelle Platte spart anfangs Platz. Das Risiko, dass der Speicher im Betrieb ausgeht, bleibt.

## Speicher für virtuelle Festplatten

Für jedes Ziel muss der Test zeigen, dass eine VM direkt von dort starten, Änderungen schreiben und sie nach einem Neustart wieder lesen kann. SMB, NFS und iSCSI wurden mit isolierten Testservern auf dem Mac geprüft. Eine USB-Festplatte am Mac diente als weiteres Testziel. Der direkte SSD-Test am Tablet sowie die KVM-Starts von diesen Zielen sind offen.

**Vorschlag für Netzwerkplatten.** SMB und NFS stellen Dateien bereit. Für [iSCSI](https://www.qemu.org/docs/master/system/images.html#iscsi-luns) soll jede VM einen exklusiv zugewiesenen Datenträger erhalten. DroidVE soll diesen weder automatisch formatieren noch beim Löschen einer VM leeren.

**Vorschlag für Verbindungsabbrüche.** Wenn ein Schreibzugriff scheitert, soll DroidVE die betroffene VM nach Möglichkeit pausieren und den Grund anzeigen. Vor dem Fortsetzen soll DroidVE prüfen, ob wieder dieselbe Festplatte verfügbar ist. Die anderen Gäste sollen weiterlaufen.

## Windows-Testmatrix

Alle vier Versionen sind Testziele. Die Architektur und die Firmware sind Vorschläge. Für jeden Versuch dokumentieren wir die Installation, den Neustart ohne ISO, die Zeit bis zum Desktop und die Reaktion auf Eingaben. Bei einem Abbruch halten wir den letzten erfolgreichen Schritt und die Ursache fest.

| Windows | Vorgeschlagenes Testprofil | Ergebnis |
|---|---|---|
| XP | x86, klassisches BIOS | Kein Medium. Weitere x86-Installationen abgewählt |
| 7 | x64, klassisches BIOS | Kein Medium. Weitere x64-Installationen abgewählt |
| 10 | x64, UEFI | ISO auf dem Mac verifiziert. Installation abgewählt |
| 11 | Vollständige ARM64-VM, UEFI und virtuelles TPM 2.0 | Früherer Emulationstest bei 20 % beendet. KVM fehlt |
| 11 | Vollständige x64-VM, UEFI und virtuelles TPM 2.0 | Bei 25 % auf Nutzerwunsch beendet |
| 11 | PocketNT auf ARM64, Start von Windows-Programmen | Drei Architekturen getestet. Vergleich mit vollständigen VMs offen |

Für Windows 11 muss der Zustand des [virtuellen TPM](https://www.qemu.org/docs/master/specs/tpm) über Neustarts erhalten bleiben. Ob das auf dem Astra funktioniert, ist offen. Die ARM64-VM benötigt eine [eigene ISO](https://www.microsoft.com/en-us/software-download/windows11arm64) und passende Treiber.

**Vergleich der drei Windows-11-Varianten.** Auf demselben Astra nacheinander dieselbe Anwendung in derselben Version und Architektur mit derselben Datei testen. Startzeit der Anwendung, Dauer einer festen Aufgabe, RAM-Verbrauch und Kompatibilitätsprobleme festhalten. Die Zeit vom Einschalten bis zum Desktop nur für die beiden vollständigen VMs ausweisen.

**Nur temporäre Installationen.** Die fünf Windows-VMs und PocketNT einzeln einrichten und testen. Nach jedem Durchlauf die Messwerte und Fehlerberichte sichern und nur die dafür neu angelegte Testinstallation samt zugehörigen temporären Dateien entfernen. Bestehende Gäste, insbesondere Debian und Gitea, eigene Installationsmedien und fremde Datenträger bleiben unangetastet. Vor dem nächsten Durchlauf den freien Speicher und die Erreichbarkeit von Debian und Gitea vom Mac prüfen.

## Freigegebene Meilensteine ab v0.1.2

Der [Abnahmestand vom 31.12.2026](vm-testing.md#milestone-acceptance) dokumentiert die Ergebnisse und offenen Voraussetzungen. Die folgende Tabelle enthält die ursprünglichen Ziele.

Die Versionsnummern sind Planungsziele für den [bestehenden MVP](astra-0.1.2.md). Die Reihenfolge prüft zuerst, ob eine vollständige VM auf dem Astra ohne KVM praktisch bedienbar ist. Ein blockierter Einzeltest bleibt offen, während unabhängige Arbeiten weitergehen.

**Erste Installation.** Im Android-Dashboard „VM erstellen“ wählen, eine Debian-ARM64-ISO öffnen und die interne Testplatte anlegen. Der Controller speichert die gewählte Laufzeit, die Medienreferenz und die Zuordnung zum Worker. Der Worker prüft Speicher und Architektur, startet die VM und meldet den Zustand an beide Oberflächen. Vom Mac aus die Installation abschließen, die ISO auswerfen und von der Platte booten.

| Version | Was danach funktionieren soll | Abnahmetest auf dem Astra |
|---|---|---|
| v0.2.0 | Manuelle ARM64-Installation mit grafischer Konsole und interner Platte | Den beschriebenen Ablauf durchführen. Eine Datei anlegen, die VM vollständig stoppen und wieder starten. Datei prüfen, Bootzeit und RAM-Bedarf messen. |
| v0.3.0 | x86 und x64, Medienbibliothek, Katalog und Laufzeitauswahl | Je ein x86- und x64-Linux installieren und ohne ISO starten. Alle sechs Quellen einzeln prüfen. Für ein Debian-Dateisystem den nativen Start und für eine ISO die VM wählen. Empfehlung ändern und eine inkompatible Kombination vor dem Start abfangen. |
| v0.4.0 | Automatische Installation und vollständiger Remote-Desktop | Debian automatisch bis zum Start von Platte installieren. In einem zweiten Lauf eine erforderliche Eingabe am Mac übernehmen. Auf beiden Geräten den Remote-Desktop-Test einschließlich Ton und Dateivergleich bestehen. |
| v0.5.0 | Direkte Nutzung von USB-SSD, SMB, NFS und iSCSI | Pro Ziel eine eigene Testplatte verwenden. Schreiben, neu starten und Prüfsumme vergleichen. An Testdaten einen Verbindungsabbruch prüfen. Ein falsches Ersatzmedium muss gesperrt bleiben. |
| v0.6.0 | Windows XP, 7, 10 und beide vollständigen Windows-11-VMs | Jedes VM-Profil separat installieren und ohne ISO neu starten. Vor dem Entfernen beider Windows-11-VMs jeweils den Anwendungstest durchführen. Für beide Windows-11-VMs den TPM-Zustand prüfen. Automatische Einrichtung je unterstütztem Medium zusätzlich testen. |
| v0.7.0 | PocketNT und Vergleich der drei Windows-11-Varianten | Dieselbe Anwendung wie in v0.6.0 starten, bedienen und messen. ARM64-, x86- und x64-Programme separat prüfen. Ergebnisse samt Einschränkungen in der Empfehlung berücksichtigen und Testinstallation entfernen. |
| v0.8.0 | iDroid für iOS und iPadOS | Jeweils einzeln Firmware einrichten, Oberfläche erreichen, App starten, über den Mac bedienen und nach Neustart gespeicherte Einstellungen prüfen. |
| v0.9.0 | Experimentelle iDroid-Profile für macOS, watchOS und tvOS | Dieselben Prüfungen je System wiederholen. Fehlende Funktionen pro System sichtbar ausweisen. Ein erfolgreicher Firmware-Import allein reicht nicht aus. |

**Abnahme je Version.** Vor und nach dem Test Debian und Gitea vom Mac aus erreichen und vorhandene Daten prüfen. Auf dem Astra muss die App das Dashboard mit lesbarer Webadresse und frei bedienbaren Symbolen öffnen. Für jede neue grafische Laufzeit den Remote-Desktop-Test wiederholen.

**Nachweise.** Im Testbericht Gerät, Build, Medium, Architektur, Laufzeit, Speicherziel, Messwerte und Ergebnis je Prüfung festhalten. Nur tatsächlich bestandene Gerätetests als bestanden ausweisen. Bei fehlenden Medien, Speicherplatz, Treibern oder Testgeräten die konkrete Voraussetzung dokumentieren. Lokale Softwaretests ersetzen keine Geräteabnahme.
