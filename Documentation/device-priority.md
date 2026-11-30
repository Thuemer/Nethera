# Gerätepriorität (#24): Routerinstallation und späterer Cloud-Rollout

Stand: 27. November 2026. Die neue Funktion entspricht **Schutz → Priorität → Normal / Bevorzugt**.

## Was liegt wo?

- **GitHub:** Nach Commit und Push liegen Quellcode, Tests, Migration und Installationsdateien im Repository. Git-Push installiert nichts auf einem Router und startet keinen Cloud-Rollout.
- **Cudy:** `/usr/bin/nethera-priority` läuft als separater procd-Dienst. `/usr/bin/nethera-agent` und sein Dienst bleiben unverändert. Die neue Komponente nutzt die vorhandene `/etc/config/nethera` lesend, mit eigener MQTT-Client-ID `nethera-priority-<id>`.
- **Backend:** Speichert Gerätewünsche separat von DNS-/Vorlagenzuweisungen. Neue Tabelle `device_priority`; eigene Version/Rückmeldung in `priority_control_state`.
- **Frontend:** Bei einem Live-Router schreiben AdBlocker und Website-/Geräte-/Gruppensperren weiterhin live wie im bisherigen Cloud-Release. Die Gerätepriorität verwendet bei `capabilities.devicePriority: true` ihren getrennten Schreibweg. Demo/Offline bleibt ein lokaler Entwurf.

## Nachricht vom Frontend bis zum Router

1. `PUT /api/router-control/priority/devices/{deviceId}` mit `{"mode":"high"}` oder `{"mode":"normal"}`. Im normalen Quellstand wird das Gerät gegen den Router des Kontos geprüft. Der kompatible Cloud-Build erhält stattdessen die bisherige authentifizierte gemeinsame Nutzung und prüft gegen `nethera.router.id`; keine frei wählbare Router-ID.
2. Nach erfolgreichem Datenbank-Commit veröffentlicht das Backend den vollständigen Wunsch auf `nethera/<id>/config/priority` mit QoS 1 und retained:

   ```json
   {"v":1,"version":1795780000000,"devices":{"02:00:00:00:00:01":"high"}}
   ```

3. Der Router validiert und speichert den Wunsch in `/etc/nethera-priority.json`. Er gleicht ihn alle 30 Sekunden sowie nach MQTT-Verbindungsaufbau ab. Bei Neustart wird der gespeicherte Wunsch auch ohne Internet versucht; nicht verfügbare Interfaces werden später erneut geprüft.
4. Die Antwort kommt auf `nethera/<id>/telemetry/priority`. `applied` bestätigt nachgelesene Regeln und Warteschlangen, nicht garantierte ISP-Bandbreite.
5. `GET /api/router-control/status` liefert pro Geräte-ID Mode und Bestätigung. Nur übereinstimmende Version, Inhalt, Online-Verbindung und eine höchstens 90 Sekunden alte Routerantwort gelten als bestätigt. „Status prüfen“ aktualisiert die Anzeige.

Der Router kann beim Cloud-Rollout ausgeschaltet oder an einem anderen Ort sein. Er holt den letzten retained Wunsch nach, sobald er Internet und MQTT-Zugang hat. Für einen echten End-to-End-Test muss er online sein.

## Umsetzung und Grenzen

- Eigene nftables-Tabelle `inet nethera_priority`; keine Änderung an `fw4`, DSCP, Conntrack-Markierungen, UCI-Netzwerk, WLAN, DNS oder Werbeschutz.
- Upload anhand der Geräte-MAC, Download anhand aktueller IPv4-/IPv6-Nachbartabellen. Wechselnde Adressen werden spätestens beim nächsten 30-Sekunden-Abgleich aktualisiert. Ein noch nicht bekanntes Gerät wird nicht vollständig bestätigt.
- WAN über logisches Interface `wan`, LAN über das geroutete Bridge-Interface von `lan`. Änderungen an diesen Netzen werden erkannt; zusätzliche benannte Gäste-/VPN-/Multi-WAN-Netze sind nicht abgedeckt.
- CAKE mit Geräte-Fairness: Upload `nat dual-srchost`, Download `nonat dual-dsthost ingress`, jeweils `diffserv3`, `split-gso` und RTT-Profil 100 ms. Normale weitergeleitete Pakete werden explizit dem Bulk-Tin, bevorzugte dem Best-Effort-Tin zugeordnet. Normale Geräte können weiterhin senden und freie Kapazität nutzen; es gibt keine feste 2:1-Zusage.
- Keine fest eingetragene Tarifgeschwindigkeit. Optional passt die lokale Automatik die Download-Regelrate anhand von Last und Latenz an; das ist keine Messung der vertraglichen ISP-Kapazität. Wenn der Engpass außerhalb des Routers liegt, sind weder bessere Internetlatenz noch eine feste Bandbreitenverteilung garantiert. Ein Lasttest im späteren Zielnetz bleibt erforderlich.
- Fremde Root-Warteschlangen oder aktiviertes Flow-Offloading werden nicht umgestellt; Aktivierung meldet dann einen Fehler. Die neue Root-Warteschlange verwendet Handle `7d00:`; frühere eigene DRR-/HTB-Warteschlangen werden beim Wechsel gezielt entfernt.
- Alle Geräte auf Normal entfernt nur die eigenen Warteschlangen und die eigene Tabelle. Stoppen des neuen Diensts entfernt sie ebenfalls. Bei einem fehlgeschlagenen Abgleich zeigt die API keine erfolgreiche Übernahme an; keine Änderung fremder Einstellungen als Fallback.
- Abhängigkeiten: `tc-full`, `kmod-sched-core`, `kmod-sched-cake`, `bash`, `fping` und ihre Bibliotheken; kein Firmware-/Paket-Upgrade.

## Übergabe an den Kollegen mit LeoCloud-Zugriff

**Der Router muss dafür nicht beim Kollegen stehen.** Voraussetzung: Diese Änderungen wurden committet und gepusht.

1. Änderungen pullen und [AGENTS.md](../AGENTS.md) sowie `https://cloud.htl-leonding.ac.at/llms.txt` befolgen. Vor jedem Rollout die dort verlangten Skills lesen. Bestehende Images/Deployment-Konfiguration und Datenbank sichern.
2. Nacheinander `Backend/Nethera/migrations/20261127_device_priority.sql` und `20261127_priority_bandwidth.sql` aus dem kompatiblen Release auf die bestehende Anwendungsdatenbank anwenden. Die Migrationen erweitern nur die bestehenden Datenstrukturen. Keine Datenbank zurücksetzen, kein `drop-and-create`, keine PVCs löschen.
3. Den gemeinsamen Release ausschließlich mit `deploy/leocloud/prepare-time-release.mjs` aus dem integrierten Commit erzeugen (siehe neue Anleitung in `deploy/leocloud/README.md`). Backend und Frontend aus dem erzeugten Ordner bauen und nach dem bestehenden Verfahren ausrollen. LeoCloud benötigt `linux/amd64`-Images. Keine Keycloak-, Broker-, Router- oder Zugangsdaten ersetzen.
4. Die vorhandene MQTT-ACL muss dem Backend Schreiben auf `nethera/+/config/#` und dem jeweiligen Router Lesen auf `nethera/<id>/config/#` sowie Schreiben auf `nethera/<id>/telemetry/#` erlauben. Die Repository-ACL erlaubt das bereits. Die aktive Cloud-ACL vor Änderung prüfen; keine neuen Rechte vergeben, wenn die Regeln vorhanden sind.
5. Mit dem Konto anmelden, das den Cudy besitzt. In Schutz → Priorität ein bekanntes Gerät wählen, Bevorzugt speichern, danach Status prüfen. Anschließend Normal speichern und Entfernung bestätigen. Nicht bloß den HTTP-Erfolg als Hardware-Nachweis werten.
6. Bei Rollback zuerst neue Prioritäten auf Normal setzen bzw. den Prioritätsdienst stoppen; alte Backend-/Frontend-Images wiederherstellen. Die zwei neuen Tabellen dürfen bestehen bleiben. Ein Image-Rollback allein nimmt bereits installierte Routerregeln nicht zurück.

Am 27. November wurde hier **kein Cloud-Rollout** durchgeführt: kein Kubernetes-Kontext auf diesem Mac. Das gehostete Frontend bleibt bis zum Rollout unverändert.

## Installation auf weiteren Routern / Rückbau

Installation: `scripts/router-priority-deploy.sh root@<router-ip>` (Go >= 1.27.2, bestehende Nethera-MQTT-Konfiguration und SSH-Zugang). Das Skript ersetzt ausschließlich die neue Prioritätskomponente.

Rückbau im Router-Terminal:

```sh
/etc/init.d/nethera-priority stop
/etc/init.d/nethera-priority disable
/usr/bin/nethera-priority --priority-remove
rm /usr/bin/nethera-priority /etc/init.d/nethera-priority /lib/upgrade/keep.d/nethera-priority
# Nur falls auch gespeicherte Prioritätswünsche verworfen werden sollen:
rm -f /etc/nethera-priority.json
```

Andere Dienste und Pakete bleiben erhalten. Die gesicherte Ausgangskonfiguration liegt auf dem Test-Cudy unter `/root/nethera-priority-before/` (privat, nicht committen). Der neue Dienst erfordert keinen Neustart des bisherigen Agenten oder Routers.

## Prüfung am Testgerät

Siehe [Prüfprotokoll](../openspec/changes/device-priority-control/verification.md): echte Paketzuordnung in beiden Richtungen, Normal-Rücknahme, Dienststart mit gespeichertem Zustand, Stop-Cleanup und unveränderte Prüfsummen der bestehenden Konfiguration. Die ursprünglichen temporären SSH-Schlüssel wurden entfernt; für die wiederaufgenommene Diagnose besteht aktuell erneut ein temporärer Zugang bis zur abschließenden Geräteprüfung. Der Cudy ist über MQTT angebunden; die neue Bandbreitenoberfläche benötigt noch den passenden Cloud-Rollout. Die Internetwirkung unter Sättigung und der komplette Cloud-Bedienweg sind noch nicht abgenommen.

## Integrierter Stand mit Zeitplänen und Live-Sperren

Der gemeinsame Stand enthält die Historie von `feat/router-time-schedules` bis `52c9989` plus die Priorisierung aus `f83ad40`. Nicht den normalen Hauptordner direkt als Cloud-Backend bauen: Der bewährte Release-Generator erhält die gemeinsame Router-Nutzung und bytegleiche Anmeldung. Er übernimmt jetzt auch die Prioritätsklassen, Migration und Integrationstests und wendet zusätzlich `priority-cloud.patch` an. Der bisherige Zeitplan-Publisher bleibt separat; die MQTT-Telemetrie verarbeitet sowohl `time` als auch `priority`.

Bei Website- und anderen Schutzformularen gibt es Rückmeldungen direkt am Formular: Speichern läuft, erfolgreich gespeichert oder nicht vollständig gespeichert. „Erfolgreich gespeichert“ bestätigt die Speicherung; „Am Router bestätigt“ ist ein eigener Zustand. Eine Website nur für Kinder: Gruppe „Kinder“ erstellen, Geräte zuordnen, unter Websites sperren „Eine Gruppe“ und „Kinder“ auswählen. Es wird eine Domain gesperrt, nicht nur der Pfad eines einzelnen Links. Automatische Kategorienfilter sind noch nicht implementiert und im Live-Modus deaktiviert.

Der gemeldete TikTok-Zugriff auf der bestehenden Cloud wurde hier nicht an Router/Handy reproduziert. Domain-Speicherung, Gruppen-Zuordnung und API→MQTT-Bestätigung sind isoliert getestet. Ob TikTok auf einem konkreten Gerät vollständig gesperrt ist, muss nach dem Rollout mit dessen tatsächlicher Verbindung und frischen Anfragen geprüft werden; gespeicherte Regeln allein sind dafür kein Beleg.


## Update 27.11.: kontrollierte Bandbreite

Die erste begrenzte HTB-Version wurde nach weiteren Tests durch `priority-cake-20261127-v4` ersetzt. CAKE priorisiert die beiden Gerätemodi und isoliert Hosts innerhalb einer Prioritätsstufe; eine höhere Anzahl gleichzeitiger Verbindungen soll keinen zusätzlichen Geräteanteil verschaffen. Die früheren HTB-Anteile 2/3 zu 1/3 gelten in dieser Version nicht mehr.

Im Frontend unter Schutz → Priorisierung lassen sich die globalen Download-/Upload-Limits konfigurieren. Dafür müssen Backend und Frontend gemeinsam aus dem kompatiblen Release aktualisiert und die neue Migration `20261127_priority_bandwidth.sql` nach `20261127_device_priority.sql` angewendet werden. Ohne neue Cloud-Version verwendet der Router seine lokale Bandbreitenkonfiguration. Auf Nutzerwunsch ist die 20-Mbit/s-Diagnosegrenze aufgehoben: aktuell 1000 Mbit/s Download (Maximum des bestätigten 1-Gbit/s-WAN-Ports) und unverändert 10 Mbit/s Upload; diese Werte sind keine Messung des Anschlusses. Beim Netzwerkwechsel müssen beide Grenzen neu gewählt werden, typischerweise knapp unter der stabil verfügbaren Anschlussgeschwindigkeit.

„Am Router bestätigt“ erfordert in der neuen Backend-Version passende aktive Bandbreitenklassen und aktuelle Bestätigung derselben Konfiguration. Ein höherer Speedtestwert für jedes bevorzugte Gerät ist dadurch nicht garantiert. Messungen und verbleibende Grenzen stehen im [Prüfprotokoll](../openspec/changes/device-priority-control/bandwidth-verification.md).

Automatisierte direkte Internettests mit Produktions-Geräteerkennung zeigten zuletzt 8,17 gegenüber 1,88 Mbit/s; ein anderer längerer Lauf 4,22 gegenüber 2,54 Mbit/s. Der echte Handy-/Laptop-Vergleich bleibt davon getrennt und noch offen. Der reproduzierbare Prüfer `router/tests/priority-wan-check.py` startet zwei identische direkte Downloads am Mac und stuft nur eine dieser Testverbindungen vorübergehend als normal ein. Die bevorzugte Verbindung verwendet unverändert die Produktionsregeln. Ein Watchdog und `finally` stellen den ursprünglichen Zustand wieder her. Beispiel: `python3 router/tests/priority-wan-check.py --client-ip <Mac-IPv4> --ssh-key <temporärer-Schlüssel>`.

Nach Aufhebung der Diagnosegrenze erreichte ein lokaler 100-MB-Download etwa 198 Mbit/s. Zwei lokale Testverbindungen erreichten bevorzugt etwa 375 und normal 173 Mbit/s; das ist kein Handy-/Internetvergleich. Ein Internetdownloadtest lag aktuell nur bei etwa 18–20 Mbit/s, während der öffentliche Vergleichsserver HTTP 429 lieferte. Ein zuverlässiger Prioritätsvorteil am tatsächlichen Internetengpass ist bei Freigabe bis zum Portmaximum deshalb nicht bestätigt. Für zuverlässiges Internet-QoS empfiehlt OpenWrt eine Begrenzung knapp unter der real verfügbaren Anschlussrate, statt pauschal 20 Mbit/s.


## Update 28.11.: automatische Downloadregelung

Auf dem Test-Cudy läuft jetzt `priority-adaptive-20261128-v2` mit dem isolierten Controller `nethera-autorate`. Verwendet wird das mitgelieferte stabile cake-autorate v3.2.1, Herkunft und lokale Anpassungen siehe `router/vendor/cake-autorate/ORIGIN.md`. Der Prioritätsagent startet den Controller nur bei mindestens einem bevorzugten Gerät. Die bekannten Modi Normal/Bevorzugt bleiben unverändert. Es gibt keine feste 20-Mbit/s-Grenze: Der Download wird innerhalb der konfigurierten Grenzen an Last und Antwortzeiten angepasst. Ein Teil der Kapazität kann für kurze Warteschlangen zurückgehalten werden; maximale Speedtestwerte und starke Priorisierung bei wechselnder Kapazität sind nicht gleichzeitig garantiert.

Die optionale lokale Datei `/etc/nethera-priority-adaptive.json` auf dem Router enthält derzeit:

```json
{"enabled":true,"minDownloadKbit":1000,"baseDownloadKbit":35000,"reflectors":["1.1.1.1","9.9.9.9","8.8.8.8"]}
```

Dazu bleibt `/etc/nethera-priority-bandwidth.json` bei enabled=true, downloadKbit=1000000, uploadKbit=10000. 35 Mbit/s ist der Start-/Ruhewert, keine feste Obergrenze; 1000 Mbit/s ist das physische Portmaximum, keine Anschlussmessung. Upload bleibt vorerst fest bei 10 Mbit/s. Das Installationsskript liefert Controller und Abhängigkeiten mit, aktiviert die optionale Automatik auf anderen Routern aber erst, wenn die lokale Konfigurationsdatei bewusst angelegt wurde. Den Controller nicht zusätzlich als eigenständigen Bootdienst aktivieren: Der Prioritätsagent erzeugt zuerst dessen Laufzeitkonfiguration.

**Explizit im Frontend gespeicherte Bandbreitenwerte haben Vorrang und beenden die lokale Automatik.** Die neue Statusanzeige nennt bei frischer Routerbestätigung die aktuelle automatische Download-Regelrate. Diese Anzeige braucht ein Frontend-Update; die Routerregelung selbst braucht kein neues Cloud-Deployment. Für die Automatik ist keine zusätzliche Datenbankmigration nötig. Ein Rückweg von bereits gespeicherten manuellen Cloud-Grenzen zur lokalen Vorgabe ist noch nicht als Frontend-Schaltfläche umgesetzt.

Die kontrollierten Wiederholungen mit vier direkten TCP-Verbindungen je Gruppe ergaben bevorzugt/normal 12,15/7,61 und 14,15/6,43 Mbit/s. Es wurden zeitweise gefüllte Warteschlangen und wechselnde Regelraten beobachtet. Ein einzelnes TCP-Paar war dagegen 7,36/8,57 Mbit/s; die Bevorzugung ist deshalb kein allgemeines Versprechen für jeden Speedtest. Diese Prüfungen liefen auf einem Mac mit temporärer Normal-Einstufung nur der Testverbindungen. Der echte gleichzeitige Handy-/Laptop-Vergleich und das Tauschen der Priorität bleiben als Abnahme offen.

Rückkehr zu festen lokalen Grenzen: in der adaptiven Datei enabled=false setzen und `/etc/init.d/nethera-priority restart` ausführen. Die festen Werte stammen dann aus der Bandbreitendatei, sofern keine expliziten Backend-Werte vorliegen. Vollständiger Rückbau: zuerst Prioritätsdienst stoppen; anschließend dürfen die eigenen Controllerdateien unter `/usr/lib/nethera-priority/cake-autorate`, die eigene Init-Datei und die optionale adaptive Konfiguration entfernt werden. Keine bestehenden Netzwerk-/WLAN-/Firewall-/DNS-/Zeitplandateien ändern. Runtime und begrenzte Logs liegen im RAM unter `/var/run`, nicht im Flash.


## Kapazität vor niedriger Startgrenze (28.11., Nachbesserung)

Der Test-Cudy verwendet jetzt zusätzlich `"capacityFirst":true` in `/etc/nethera-priority-adaptive.json` und die Version `priority-capacity-20261128-v2`. Damit gilt der oben genannte 35-Mbit/s-Startwert für diesen Router nicht mehr: Start und Erholung zielen auf die konfigurierte Download-Obergrenze, derzeit das 1-Gbit/s-Portmaximum. Eine Obergrenze ist weiterhin keine gemessene Anschlussgeschwindigkeit. Die Automatik reduziert bei aktiver Last und Verzögerungen und gibt Kapazität bei klarer Verbindung schneller wieder frei. Download-Verzögerungsschwellen sind in diesem Profil 10/30 ms OWD statt 30/60 ms (bei fping werden Hin-/Rücklaufzeiten halbiert). Hohe Pingzeiten bei einer Richtungsrate unter 1 Mbit/s lösen für diese Richtung allein keine Reduktion mehr aus. Das verhindert das beobachtete langsame Wiederanlaufen aus einer sehr niedrigen Rate nach Leerlaufspitzen.

Normale Geräte bleiben im gleichen gemeinsam genutzten Downloadbudget und dürfen freie Kapazität ausnutzen, auch wenn ein anderes Gerät bevorzugt eingestellt, aber gerade inaktiv ist. Die CAKE-Zuordnung/Fairness wurde nicht geändert; es gibt keine neue feste pro-Gerät-Grenze. Unter Konkurrenz bleibt eine normale Gruppe sendefähig. Mehr Kapazitätsfreigabe kann kurzzeitig mehr Latenz und Überschwingen bedeuten; weder exakt 100 % der ISP-Kapazität noch ein festes Verhältnis bei jedem Speedtest werden zugesagt. Upload bleibt in diesem Follow-up unverändert bei 10 Mbit/s.

Tests der realen Bash-Entscheidungslogik: `python3 router/tests/adaptive-policy-test.py` mit Bash >=4; auf macOS mit alter System-Bash z.B. `NETHERA_TEST_BASH='ssh root@router /bin/bash' python3 router/tests/adaptive-policy-test.py`. Diese Tests ändern keine Routereinstellungen. Sie prüfen Leerlauf-Verzögerung, aktive Überlastung, Kapazitätserholung und Grenzen bis 1000 Mbit/s. Sie ersetzen keinen realen Test an einem 300-Mbit/s-Internetanschluss. Hardwareergebnisse stehen im Prüfprotokoll. Keine Backendänderung, Migration oder erneutes Cloud-Hosting für dieses Router-Update erforderlich.


Die neue Kapazitätsfreigabe ist umgesetzt, die allgemeine Prioritätswirkung bleibt offen: Zwei gültige Vier-gegen-vier-Vergleiche ergaben 15,68/7,57 und 10,46/13,04 Mbit/s (bevorzugt/normal). Ein durchgehend ausgelasteter 300-Mbit/s-Anschluss wurde damit nicht nachgewiesen. Deshalb weder „vollständig ausgenutzte Kapazität“ noch „bevorzugtes Gerät immer schneller“ als bereits verifiziert darstellen. Die normale Gruppe blieb in beiden Vergleichen nutzbar. Für eine belastbare Abnahme müssen tatsächliche Anschlussauslastung und gleichzeitige physische Geräte gemessen werden.


## Getestete TCP-Variante nach Netzwerklabor (28./29.11.)

Die bisherige reine ICMP-Regelung wurde im isolierten Linux-Netz nachgestellt. Bei einem simulierten Anbieter mit schneller ICMP-Queue und ausgelasteter TCP-Queue blieb die Bevorzugung aus. Das ist eine reproduzierte Fehlermöglichkeit, kein Nachweis der tatsächlichen Anbieter-Konfiguration zu Hause.

Der Cudy verwendet jetzt in der eigenen adaptiven Datei zusätzlich `"probeTransport":"tcp"`. Die vorhandene Prioritätsdatei, Gerätewünsche und globalen Grenzen bleiben erhalten. Der neue Modus misst Verbindungszeiten zu Port 443 der bisherigen drei Reflektoren, bindet ausschließlich das WAN und sendet keine Anwendungsdaten oder Zugangsdaten. ICMP bleibt für bestehende andere Installationen der Standard, bis die lokale Datei bewusst umgestellt wird. Der alte Agent, Netzwerk/WLAN/Firewall, DNS und Zeitpläne werden nicht geändert.

Die Regelung nähert sich einer stark überschätzten Startgrenze bei nachgewiesener aktiver Überlast schneller anhand der gelieferten Datenrate. Normale Schwankungen unter der eigenen Begrenzung lösen keine erneute grobe Kapazitätserkennung aus. Nach einer klaren, ausgelasteten Phase werden Kapazitätsanstiege schneller geprüft. Eine erkannte Anschlussänderung braucht weiterhin eine Einschwingzeit; die angezeigte Regelrate ist keine Messung des Tarifmaximums. TCP-Handshakes können bei einzelnen Anbietern ebenfalls anders als Daten behandelt werden. Es gibt daher keine universelle Garantie für jede Verbindung.

Reproduzierbare Tests und sämtliche Gegenbeispiele: [Netzwerklabor](../router/tests/netlab/README.md). Im längeren 300-Mbit/s-Demo-Test lagen bevorzugt/normal bei 197,36/86,79 Mbit/s; nach dem Tausch 191,68/93,78 Mbit/s. Die Summen entsprechen etwa 99 % des Vergleichs ohne Regelung. Das sind simulierte Linux-Geräte, keine neuen Handy-/Mac-Messungen. Die echte Abnahme bleibt offen.

Auf dem Cudy wurden TCP-Erreichbarkeit aller drei Reflektoren, frische Controllerbestätigung, manueller Vorrang der festen Grenzen, Abschalten bei Normal und unveränderte Prüfsummen der bisherigen Konfiguration/Agenten/DNS-/Zeitplan-Dateien geprüft. Die gespeicherten Gerätewünsche sind unverändert: aktuell alle Normal, deshalb keine eigenen Warteschlangen und keine laufenden Messhelfer. Die neue Variante startet bei der nächsten Bevorzugung. Dafür ist kein neues LeoCloud-Hosting nötig; der zusätzliche Telemetriehinweis probeTransport ist additiv. Upload bleibt vorerst unverändert bei 10 Mbit/s.

Rückkehr zur vorigen Komponente ist über die ausschließlich hierfür angelegte temporäre Rücknahme `/tmp/nethera-tested-tcp-recover.sh` möglich, solange deren RAM-Sicherung besteht; eine private zusätzliche Sicherung liegt auf dem Entwicklungsmac. Keine bisherigen Netzwerkdateien zurückspielen oder den Router zurücksetzen. Für eine Rückkehr zu ICMP im neuen Stand reicht `"probeTransport":"icmp"` in der eigenen adaptiven Datei und ein Neustart nur von nethera-priority. Die neuen Helfer verwenden dasselbe Programm wie der Worker; Diagnosewerkzeuge dürfen deshalb nicht mehr pauschal pidof nethera-priority zum Anhalten verwenden. Der aktualisierte WAN-Prüfer liest ausschließlich den Worker-PID aus procd, ohne dessen Konfigurationsumgebung auszugeben.

## Aktiven Internetzugang automatisch erkennen (30.11.2026)

Die Version `priority-uplink-20261130-v1` beseitigt den Fehler `WAN is not ready`
bei einem aktiven WLAN-Internetanschluss und inaktivem Kabel-WAN. Die geroutete
Priorisierung verwendet die Standardroute des Kernels und prüft deren L3-Gerät
gegen die aktuell aktiven netifd-Schnittstellen. Sie setzt weder `wan` noch
`wwan` als Schnittstellennamen voraus: Ethernet/DHCP, WLAN-STA, PPPoE und
Mobilfunk werden gleich behandelt. IPv6-only wird verwendet, wenn keine
IPv4-Standardroute vorhanden ist. Ein späterer Anschlusswechsel wird beim
regulären Abgleich erkannt; der vorhandene Controller-Neustart und die
Bereinigung ausschließlich eigener alter Warteschlangen bleiben erhalten.

Bei mehreren Standardrouten entscheidet die niedrigste Metrik. Gleichrangige
oder Multipath-Verbindungen werden ausdrücklich als nicht unterstützt gemeldet,
statt eine vollständige Priorisierung aller Internetwege vorzutäuschen. LAN,
Loopback, inaktive oder ungültige Schnittstellen werden nicht als Uplink verwendet.
Der eigene Bridge-Pfad bleibt unverändert.

Automatisierte Tests decken die genannten Anschlussarten, Metriken, gleichrangige
Routen, IPv6-only und einen Wechsel des aktiven Geräts ab. Auf dem Cudy wurde
der tatsächliche WLAN-Uplink erkannt; CAKE auf Uplink und LAN sowie die
Geräteklassifizierung waren aktiv. Im bestehenden LeoCloud-Dashboard erschien
anschließend wieder „Am Router bestätigt“. Ein vergleichender Speedtest war
nicht Teil dieser Fehlerkorrektur. Bestehende System-/Netzwerk-/WLAN-/Firewall-/
DHCP-/MQTT-Dateien und Agent-, Settings- und DNS-Guard-Binaries blieben laut
SHA-256-Vergleich unverändert. Nur die Priority-Binary wurde separat ersetzt.
Kein Cloud-Deployment oder Datenbankschritt ist für diese Routerkorrektur nötig.

## Automatik für beide Richtungen (lokaler Stand 30.11.2026)

Neue, noch nicht konfigurierte Router verwenden im neuen Backend automatisch
Download- und Uploadregelung. Vorhandene ausdrücklich gespeicherte manuelle oder
ausgeschaltete Einstellungen bleiben erhalten. Im Dashboard lässt sich
„Bandbreite automatisch anpassen“ auswählen; feste Werte liegen unter
„Erweiterte Einstellungen“. Der Filter „Online“ startet in Topologie,
Priorisierung und gemeinsamen Geräteauswahlen aktiviert. „Alle Geräte“ zeigt
auch nicht verbundene Geräte.

Die Automatik verwendet Auslastung, ausgelieferte Datenrate und Antwortzeiten
mit dem vorhandenen eigenen cake-autorate-Controller. Es wird kein großer
Speedtest gestartet und keine exakte ISP-Geschwindigkeit erfunden. Beide
Richtungen starten mit einer technischen Sicherheitsobergrenze von 1 Gbit/s
(die bisherige Implementierungs-/Cudy-Portgrenze) und passen ihre Regelrate
unter Nutzung an. Das frühere feste Uploadlimit von 10 Mbit/s gilt im
expliziten Automatikmodus nicht mehr. Normale Geräte bleiben weiterhin nutzbar.
Die aktuellen Regelraten sind keine gemessene Anschlussgeschwindigkeit.

Bestätigung benötigt aktuelle übereinstimmende MQTT-Version, aktiven Shaper,
Automatik-Unterstützung und adaptive Queue-Readbacks beider Richtungen. Ein
alter, nur im Download adaptiver Router bestätigt den neuen Modus nicht.
Das Frontend verweigert die Auswahl bei fehlender Backend-/Routerunterstützung.
Alte lokale Download-Automatikdateien werden nicht ungefragt umgeschrieben.

Rollout nach der lokalen Vorschau:
1. Aktuelle Priority-Binary samt eigenem Controller installieren; bestehende
   manuelle Einstellungen bleiben dabei erhalten. Das Installationsskript
   ersetzt die Binary atomar und überschreibt keine anderen Hardlinks.
2. Datenbank sichern und nach den bisherigen Migrationen
   `Backend/Nethera/migrations/20261130_priority_automatic.sql` anwenden.
   Sie ergänzt nur die Modusspalte und erhält vorhandene manuelle Grenzen.
3. Kompatiblen Backend-/Frontend-Release mit `prepare-time-release.mjs` erzeugen
   und gemäß LeoCloud-Anleitung ausrollen. Erst dann Automatik auswählen und
   auf die tatsächliche Routerbestätigung achten.

Lokale Vorschau: `docker compose -p nethera-auto-preview up -d --no-build` nach
gebauten Images. Adresse `http://localhost:5500/index.html?entry=website&demo=1`,
lokales Konto `demo` / `nethera-demo`. Die separaten Volumes enthalten nur lokale
Entwicklungsdaten; Cloud-Konten und Regeln sind davon getrennt. In der deutlich
markierten Demovorschau sind die neuen Bedienelemente sichtbar, übertragen aber
keine Einstellungen an den echten Router. Die Demo ersetzt keinen physischen
Durchsatztest. Anhalten: `docker compose -p nethera-auto-preview stop`.

Geprüft: Go-Tests, reale Bash-Regellogik für Download und Upload ohne Netzwerk,
PostgreSQL-Migration inklusive Erhalt manueller Einstellungen, authentifizierter
REST-/MQTT-Rundlauf, Bestätigungsprüfung beider Richtungen, Browserübergänge
manuell/automatisch/alter Router, Demo ohne Schreibzugriff, aktive Online-Filter,
Topologie in beiden Layouts und kompatibler Cloud-Release. Die bidirektionale
Version ist für diese Vorschau noch nicht auf dem physischen Router installiert
und wurde noch nicht auf LeoCloud ausgerollt.

Die Geräteauswahl verwendet zwei gegenseitig ausschließende Buttons „Alle
Geräte“ / „Online“. Online ist anfangs hervorgehoben. Bei vorhandenem globalem
Filter entfällt das zusätzliche Filterpaar neben der Suche. Bestätigte aktuelle
Download-/Upload-Regelraten füllen die erweiterten Eingabefelder vor. Beim
Wechsel zu manuell bleiben sie erhalten; erst Speichern setzt feste Grenzen.
Ohne frische bestätigte Automatikwerte werden keine technischen Maximalwerte
als vermeintliche Erkennung angezeigt.

Die Hauptnavigation merkt den Bereich in einem validierten `screen`-URL-Parameter;
Schutz merkt zusätzlich seinen Unterbereich über `tab`. Neuladen bleibt damit
auf derselben Seite, auch ohne dauerhaften Browserspeicher. Die bestehende
Anmeldung wird nicht ersetzt. In der lokalen Demo sind die vorgefüllten 60/7
Mbit/s ausdrücklich Beispieldaten, keine Live-Erkennung des Routers.
