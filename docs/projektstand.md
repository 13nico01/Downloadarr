# Downloadarr – Projektstand und Übergabe

## Für einen neuen Chat

1. `README.md`, `docs/projektplan.md`, diesen Projektstand und `docs/infuse-geraetetest.md` lesen.
2. Mit `git status --short --branch` prüfen, welche Arbeiten lokal vorhanden sind. Uncommittete Änderungen nicht überschreiben oder als veröffentlicht behandeln.
3. Ergebnisse in diesem Dokument und bei Geräteversuchen im Gerätetest ergänzen. Keine Zugangsdaten, Tokens, privaten Medienkennungen oder Log-Rohdaten ins Repository aufnehmen.

## Ziel und aktueller Status

Gewünscht ist ein kleinerer Infuse-Offlinedownload über Jellyfin, mit einem Tipp auch bei leerem Cache, ohne Originaldateien zu verändern. Go, FFmpeg, SQLite, React/Tailwind und Compose sind der vorgeschlagene Stack, kein bereits fertiges System. Die Kriterien und Profilvorgaben stehen im Projektplan.

**Status: Manuelle Go-Prototypen für Transcoder und lokalen Auftragsdienst sind vorhanden; ein Produktivdienst existiert noch nicht.** Der Python-Proxy ist ein Experiment. Der Auftragsdienst startet Transcoder-Aufträge seriell und bietet eine einfache lokale Oberfläche; er ist nicht mit Jellyfin/Infuse integriert. Die zentrale Infuse-Integration ist noch keine bewiesene Lösung. Das Projektziel darf nicht als erreicht ausgegeben werden.

## Erster Transcoder-Prototyp und echter Medienausschnitt

`transcoder/` enthält einen manuellen Go-CLI-Prototyp mit FFmpeg (CPU oder Intel-VAAPI H.264/AAC), Überschreibschutz und Integrationstests; Verwendung und wesentliche Grenzen stehen in `transcoder/README.md`. Das experimentelle Profil `-profile mobile` wählt englischen Hauptton und explizit als Forced markierte englische Untertitel; bei fehlendem englischen Hauptton wählt es ersatzweise Default-/ersten geeigneten Ton und eine nicht als Forced markierte englische Untertitelspur. Originalton bzw. vollständige Untertitel sind anhand von Metadaten nicht sicher bestimmbar. Die Geräteabnahme steht aus.

Unabhängig vom Go-Tool wurde ein 30-Sekunden-Ausschnitt einer tatsächlichen Folge aus der Mediathek mit FFmpeg in H.264/AAC auf 854×480 umgewandelt; die Ausgabe ist 4.226.181 Bytes groß und wurde vollständig dekodiert. Das Original wurde nur gelesen; eine vollständige temporäre Quellkopie und der Clip liegen im profilspezifischen Scratch und können automatisch bereinigt werden. Audio englisch, keine Untertitel, Bildqualität nicht auf dem iPad abgenommen.

Der frühere Versuch im ursprünglichen Entwicklungscontainer lief in ein Timeout. Auf der inzwischen eingerichteten separaten Entwicklungsumgebung wurde derselbe echte Ausschnitt mit dem Go-CLI erfolgreich verarbeitet: Quelle 13.859.175 Bytes, Ausgabe 4.466.632 Bytes, Laufzeit 53 Sekunden, Ausgabe 34,08 Sekunden, H.264 1080p und AAC. Die Ausgabe wurde mit FFmpeg vollständig dekodiert. Das ist ein kurzer Ausschnitt, keine ganze Folge und noch keine Qualitäts- oder Untertitelabnahme. Quell- und Testdateien sind keine Repository-Dateien.

Die Entwicklungsumgebung hat geteilten Zugriff auf die Intel-iGPU. Der Go-Prototyp unterstützt optional H.264-VAAPI-Encoding und kodierte den realen 34,2-Sekunden-Ausschnitt in 9 Sekunden: 13.859.175 Bytes Quelle, 6.985.676 Bytes Ausgabe. Ausgabe mit FFmpeg vollständig dekodiert, Quell-Checksumme blieb unverändert. Jellyfin blieb aktiv; gleichzeitige hohe Last und Qualität auf dem iPad wurden nicht geprüft. Die Werte sind ein technischer Versuch, keine Profilabnahme oder Garantie für andere Inhalte.

Die optionale direkte VAAPI-Dekodierung wurde mit demselben H.264-1080p-Ausschnitt am echten Gerät getestet: Tool-Ausgabe 34,2 Sekunden, 6.985.430 Bytes, 9 Sekunden Laufzeit, vollständig dekodiert. FFmpeg-Diagnose bestätigte VAAPI-Frames am Decoder und Encoder. Daraus folgt kein allgemeiner Geschwindigkeitsvorteil oder eine Zusage für andere Formate, 10-Bit oder HDR; Messungen bei gleichzeitiger Nutzung sind nicht direkt vergleichbar. Die erste vollständige Folge wurde zuvor mit CPU-Dekodierung verarbeitet.

Ein Vergleich auf demselben 124,2-Sekunden-Ausschnitt mit identischem VAAPI-Encoder und Ein-Kern-CPU-Limit ergab 33,781 Sekunden mit CPU-Decode und 12,148 Sekunden mit VAAPI-Decode, rund 2,78× schneller. Beide Dateien wurden vollständig dekodiert, Jellyfin war danach aktiv; das ist eine einzelne Messung und kein Lasttest. Ein anschließender vollständiger Lauf derselben Folge mit VAAPI-Dekodierung und -Encoding dauerte 221 Sekunden (gegenüber 629 Sekunden mit CPU-Dekodierung); die 496.447.007 Bytes große Ausgabe enthält 55.363 Videoframes und englisches AAC, wurde vollständig dekodiert und die Quell-Checksumme blieb unverändert. Keine Forced-Untertitel waren gekennzeichnet. Die vorbereitete Kopie wurde auf dem iPad per Infuse über den temporären Testproxy heruntergeladen; Nutzer bestätigt die Wiedergabe im Flugmodus. Die vollständige Sichtprüfung bis zum Ende und ein Qualitätsurteil wurden nicht ausdrücklich bestätigt.

Ein erster vollständiger Testlauf mit VAAPI-Encoding, CPU-Decoding und Mobilprofil ergab nach 629 Sekunden eine 495.004.701 Bytes große MP4-Datei (H.264 1080p und englisches AAC). Die Quelle war 1.260.109.256 Bytes groß; die Ausgabe dauert 2.306,816 Sekunden. Das Quell-Container-Metadatum meldet irreführend 3.271,75 Sekunden: Die tatsächlichen letzten Video- bzw. Audio-Pakete liegen bei 2.306,75 bzw. 2.306,784 Sekunden, und die Videopaketanzahl beträgt 55.363 – identisch zur ausgegebenen Bildanzahl. Keine englische Forced-Spur wurde erkannt, daher keine Untertitel in der Ausgabe. Die vollständige technische Dekodierprüfung wurde erfolgreich abgeschlossen; iPad-Test und Qualitätsabnahme stehen aus.

## Gesicherte Erkenntnisse

- Im getesteten Infuse 8.5.13 kennzeichnet `Infuse-Download` den Download; die Wiedergabe nutzt `Infuse-Direct`. Beide verwendeten denselben `/Videos/<item>/stream`-Pfad. Dies ist eine Beobachtung, keine garantierte Sicherheits- oder Kompatibilitätseigenschaft.
- Eine vorbereitete Ersatzdatei, auch fragmentiertes MP4, wurde mit bekannter Dateilänge und HTTP 206 heruntergeladen und offline abgespielt. Das gilt auch bei sofort beginnender, über 32,45 Sekunden gedrosselter Übertragung.
- 30 Sekunden Verzögerung vor der Antwort führten zu einem Downloadfehler. Ein weiterer Versuch mit unbekannter Länge, HTTP chunked und 200 statt 206 schlug ebenfalls fehl. Ein späterer Test mit derselben Datei, HTTP 200 und bekannter Länge war laut Nico bei Download und Wiedergabe erfolgreich. Ein Offline-Test dieses Einzelversuchs wurde nicht ausdrücklich bestätigt. HTTP 200 allein erklärt den Fehler somit nicht; die Ursache ist nicht nachgewiesen.
- Die detaillierten Versuche und ihre Grenzen stehen in `docs/infuse-geraetetest.md`.

## Offene Architekturfragen / nächste sinnvolle Arbeit

1. Sichtbaren Produktkern vorantreiben: `worker/` enthält einen lokalen Prototyp mit serieller Auftragsverwaltung, Status-API und einfacher Oberfläche. Aufträge sind flüchtig, der Dienst hat keine Authentifizierung und lauscht nur auf Loopback. Nicht als Produktivsystem betreiben. Ein echter 34-Sekunden-Medienausschnitt wurde im Entwicklungscontainer unter einem unprivilegierten Benutzer über HTTP als GPU-Auftrag eingereiht und mit Status `completed` beendet; die MP4-Ausgabe (6.985.430 Bytes) wurde vollständig dekodiert. Fremder Origin wurde mit 403 abgewiesen, Jellyfin blieb aktiv. Auf ausdrücklichen Nutzerwunsch läuft der Worker nun dauerhaft als systemd-Testdienst mit Autostart und erneut verifiziertem GPU-Auftrag. Er ist nicht aus dem VLAN direkt erreichbar; Authentifizierung, Persistenz und sichere Netzfreigabe fehlen. Untertitelthemen sind vorerst nachrangig; der automatische Infuse-Erstdownload bleibt offen.
2. Die Protokollfrage später kontrolliert weiter untersuchen: HTTP 200 mit bekannter Länge war am Gerät erfolgreich; derselbe Clip mit HTTP 200 und chunked ohne Längenangabe schlug auch bei praktisch ungedrosselter Übertragung fehl. Ohne Chunked und ohne Längenangabe meldete Infuse ebenfalls einen Fehler; die Ursache ist nicht nachgewiesen.
3. Range-Fortsetzung, Abbruch, gleichzeitige Downloads, Rechteprüfung auch bei Cache-Treffern und reguläre Wiedergabe gesondert testen. User-Agent ist kein Autorisierungsnachweis.
4. UI und Dienst dürfen zunächst als lokale, abgesicherte Prototypen entstehen. Die Freigabe als fertiger automatischer Downloadweg erfordert weiterhin eine nachgewiesene Integrationsstrategie. FFmpeg-Profil und Untertitel später separat am Gerät prüfen; Originale nur lesen.

## Lokales Experiment und Betriebssicherheit

- `experiments/infuse-proxy/proxy.py` und `test_proxy.py`: temporärer Testproxy und HTTP-Integrationstests. Aus dem Repository-Wurzelverzeichnis: `python3 -m unittest discover -s experiments/infuse-proxy -p 'test_*.py' -v`.
- Proxy ohne TLS, WebSockets oder produktionsreife Rechteprüfung; unverschlüsselte Anmeldung und Übertragung sind auf dem Netzwerkweg lesbar. Nicht öffentlich bereitstellen. Für Tests nur nach bewusster Risikoabwägung kurzzeitig einsetzen; Logs privat halten. Ersetzt beim konfigurierten Pfad sowohl Wiedergabe als auch Downloads.
- Der Proxy wurde nach dem fehlgeschlagenen Close-Delimited-Gerätetest gestoppt; Port 8097 lauschte bei der Prüfung nicht. Vor Zugriff aktuellen Zustand erneut prüfen.
- Synthetische Clips und rohe Testlogs lagen im profilspezifischen Scratch-Verzeichnis und können automatisch bereinigt worden sein; nicht als dauerhafte Projektdaten voraussetzen. Keine Zugangsdaten und Tokens abfragen oder protokollieren.
- Persönliches Setup: dedizierte, unprivilegierte Debian-LXC-Entwicklungsumgebung mit installiertem Git, Go und FFmpeg; das Repository liegt dort unter `/opt/Downloadarr`. Verwaltung erfolgt über Proxmox. Die Mediathek ist im Entwicklungscontainer als **read-only** Bind-Mount sichtbar; eine vorhandene Quelldatei wurde als Worker-Benutzer lesend geprüft. Der bestehende Worker verwendet weiterhin sein separates Test-Eingabeverzeichnis; die automatische Zuordnung und Jobauslösung sind noch nicht angeschlossen. An den Konfigurationen von *arr und Jellyfin wurden keine Änderungen vorgenommen.
