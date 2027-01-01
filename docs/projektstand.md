# Downloadarr – Projektstand und Übergabe

## Für einen neuen Chat

1. `README.md`, `docs/projektplan.md`, diesen Projektstand und `docs/infuse-geraetetest.md` lesen.
2. Mit `git status --short --branch` prüfen, welche Arbeiten lokal vorhanden sind. Uncommittete Änderungen nicht überschreiben oder als veröffentlicht behandeln.
3. Ergebnisse in diesem Dokument und bei Geräteversuchen im Gerätetest ergänzen. Keine Zugangsdaten, Tokens, privaten Medienkennungen oder Log-Rohdaten ins Repository aufnehmen.

## Ziel und aktueller Status

Gewünscht ist ein kleinerer Infuse-Offlinedownload über Jellyfin, mit einem Tipp auch bei leerem Cache, ohne Originaldateien zu verändern. Go, FFmpeg, SQLite, React/Tailwind und Compose sind der vorgeschlagene Stack, kein bereits fertiges System. Die Kriterien und Profilvorgaben stehen im Projektplan.

**Status: Ein manueller Go-Transcoder-Prototyp ist vorhanden und mit synthetischen Dateien getestet; ein Produktivdienst und eine UI existieren noch nicht.** Der vorhandene Python-Proxy ist ein Experiment. Die zentrale Infuse-Integration ist noch keine bewiesene Lösung. Das Projektziel darf nicht als erreicht ausgegeben werden.

## Erster Transcoder-Prototyp und echter Medienausschnitt

`transcoder/` enthält einen manuellen Go-CLI-Prototyp mit FFmpeg (CPU H.264/AAC), Überschreibschutz und Integrationstests; Verwendung und wesentliche Grenzen stehen in `transcoder/README.md`. Er wählt derzeit die erste Audiospur, übernimmt keine Untertitel und ist **noch nicht das mobile Zielprofil**. Vier Go-Tests und `go vet` wurden ausgeführt und bestanden. Go war hier nicht vorinstalliert; eine temporäre Toolchain und ein Binary im Scratch sind nicht dauerhaft verfügbar.

Unabhängig vom Go-Tool wurde ein 30-Sekunden-Ausschnitt einer tatsächlichen Folge aus der Mediathek mit FFmpeg in H.264/AAC auf 854×480 umgewandelt; die Ausgabe ist 4.226.181 Bytes groß und wurde vollständig dekodiert. Das Original wurde nur gelesen; eine vollständige temporäre Quellkopie und der Clip liegen im profilspezifischen Scratch und können automatisch bereinigt werden. Audio englisch, keine Untertitel, Bildqualität nicht auf dem iPad abgenommen.

Ein anschließender Versuch, einen 34,2-Sekunden-Ausschnitt derselben Quelle mit dem Go-CLI-Prototyp zu kodieren, lief in ein Timeout nach 180 Sekunden und wurde beendet; kein erfolgreicher Output. Der Proxmox-Host hatte danach Load Average 24,08/20,88/11,89 bei 4 logischen CPUs und stark genutztem Swap. Ein ursächlicher Zusammenhang ist nicht belegt. Keine vollständige Folge mit dem Go-Prototyp kodiert; vor weiteren größeren Encodes Hostlast, RAM, Swap und Auswirkungen auf produktive Dienste erneut prüfen.

## Gesicherte Erkenntnisse

- Im getesteten Infuse 8.5.13 kennzeichnet `Infuse-Download` den Download; die Wiedergabe nutzt `Infuse-Direct`. Beide verwendeten denselben `/Videos/<item>/stream`-Pfad. Dies ist eine Beobachtung, keine garantierte Sicherheits- oder Kompatibilitätseigenschaft.
- Eine vorbereitete Ersatzdatei, auch fragmentiertes MP4, wurde mit bekannter Dateilänge und HTTP 206 heruntergeladen und offline abgespielt. Das gilt auch bei sofort beginnender, über 32,45 Sekunden gedrosselter Übertragung.
- 30 Sekunden Verzögerung vor der Antwort führten zu einem Downloadfehler. Ein weiterer Versuch mit unbekannter Länge, HTTP chunked und 200 statt 206 schlug ebenfalls fehl. Ein späterer Test mit derselben Datei, HTTP 200 und bekannter Länge war laut Nico bei Download und Wiedergabe erfolgreich. Ein Offline-Test dieses Einzelversuchs wurde nicht ausdrücklich bestätigt. HTTP 200 allein erklärt den Fehler somit nicht; die Ursache ist nicht nachgewiesen.
- Die detaillierten Versuche und ihre Grenzen stehen in `docs/infuse-geraetetest.md`.

## Offene Architekturfragen / nächste sinnvolle Arbeit

1. Das reale Encoding fortsetzen: den Timeout des Go-Prototyps und die hohe Hostlast untersuchen, bevor längere Jobs gestartet werden. Ein mobiles Profil sowie englische Ton- und Untertitelwahl implementieren und am Gerät prüfen; Originale nur lesen.
2. Die Protokollfrage später kontrolliert weiter untersuchen: HTTP 200 mit bekannter Länge war am Gerät erfolgreich; derselbe Clip mit HTTP 200 und chunked ohne Längenangabe schlug auch bei praktisch ungedrosselter Übertragung fehl. Ohne Chunked und ohne Längenangabe meldete Infuse ebenfalls einen Fehler; die Ursache ist nicht nachgewiesen.
3. Range-Fortsetzung, Abbruch, gleichzeitige Downloads, Rechteprüfung auch bei Cache-Treffern und reguläre Wiedergabe gesondert testen. User-Agent ist kein Autorisierungsnachweis.
4. Erst mit ausreichend abgesicherter Integrationsstrategie Dienst, Cache und UI entlang des Projektplans entwickeln. FFmpeg-Profil und Untertitel separat am Gerät prüfen; Originale nur lesen.

## Lokales Experiment und Betriebssicherheit

- `experiments/infuse-proxy/proxy.py` und `test_proxy.py`: temporärer Testproxy und HTTP-Integrationstests. Aus dem Repository-Wurzelverzeichnis: `python3 -m unittest discover -s experiments/infuse-proxy -p 'test_*.py' -v`.
- Proxy ohne TLS, WebSockets oder produktionsreife Rechteprüfung; unverschlüsselte Anmeldung und Übertragung sind auf dem Netzwerkweg lesbar. Nicht öffentlich bereitstellen. Für Tests nur nach bewusster Risikoabwägung kurzzeitig einsetzen; Logs privat halten. Ersetzt beim konfigurierten Pfad sowohl Wiedergabe als auch Downloads.
- Der Proxy wurde nach dem fehlgeschlagenen Close-Delimited-Gerätetest gestoppt; Port 8097 lauschte bei der Prüfung nicht. Vor Zugriff aktuellen Zustand erneut prüfen.
- Synthetische Clips und rohe Testlogs lagen im profilspezifischen Scratch-Verzeichnis und können automatisch bereinigt worden sein; nicht als dauerhafte Projektdaten voraussetzen. Keine Zugangsdaten und Tokens abfragen oder protokollieren.
- Persönliches Setup: bevorzugtes Ziel ist laut Plan eine eigene Compose-Installation in der bestehenden *arr-VM, nicht der hier laufende Testproxy. Adressen und Zustand vor jedem Zugriff prüfen. Bisher erfolgte kein Deployment und keine Änderung der *arr- oder Jellyfin-Konfiguration.
