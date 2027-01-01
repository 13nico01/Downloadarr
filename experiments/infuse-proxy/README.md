# Erster Test: Infuse und Jellyfin

Ziel ist herauszufinden, welche Anfrage Infuse beim Herunterladen an Jellyfin sendet. Dein Jellyfin läuft unter `http://10.10.30.140:8096`. Deine Mediendateien werden bei diesem ersten Test nicht verändert.

## Was du brauchst

- Dein iPad oder iPhone mit Infuse im selben Netzwerk.
- Einen eingeschalteten Linux-Rechner, der Jellyfin unter dieser Adresse erreichen kann. Das kann die *arr-VM sein, wenn dieses Projekt dort liegt. Der Proxy läuft **auf diesem Rechner**, nicht auf dem iPad und nicht zwingend im Jellyfin-Container.
- Python 3 auf diesem Rechner. Im Terminal kannst du das mit `python3 --version` prüfen.
- Die IP-Adresse dieses Linux-Rechners. `hostname -I` zeigt seine Netzwerkadressen an; verwende die Adresse, unter der das iPad den Rechner erreichen kann. Sie ist nicht automatisch `10.10.30.140`.

## 1. Testproxy starten

Öffne auf dem Linux-Rechner ein Terminal im Projektordner `Downloadarr` und führe aus:

```sh
python3 experiments/infuse-proxy/proxy.py --upstream http://10.10.30.140:8096 --listen 0.0.0.0 --port 8097 > infuse-test.log
```

Lass dieses Terminal geöffnet. Der Proxy muss während des Tests laufen. Er leitet Anfragen an Jellyfin weiter und schreibt ausgewählte Informationen in `infuse-test.log`. Falls Port 8097 durch eine Firewall blockiert ist, muss er für das iPad erreichbar gemacht werden.

## 2. Infuse über den Proxy verbinden

Richte in Infuse **zusätzlich** eine Jellyfin-Verbindung ein. Verwende als Serveradresse die IP des Linux-Rechners mit Port `8097`, zum Beispiel `http://10.10.30.50:8097` – ersetze `10.10.30.50` durch die tatsächliche IP. Melde dich mit deinen üblichen Jellyfin-Zugangsdaten an. Lösche die bisherige Verbindung nicht.

Falls die Verbindung nicht klappt, prüfe zuerst, ob der Proxy noch läuft und ob das iPad den Linux-Rechner im Netzwerk erreichen kann. Auf dem Linux-Rechner kannst du `curl http://10.10.30.140:8096/health` und `curl http://127.0.0.1:8097/health` ausführen.

## 3. Einen Film abspielen und herunterladen

Wähle über die neue Verbindung einen Film aus deiner Mediathek. Spiele ihn kurz ab und stoppe die Wiedergabe. Lade anschließend denselben Film in Infuse herunter. Notiere dir, welcher Film es ist und ob beides funktioniert hat. Für diesen ersten Vergleich wird noch keine kleinere Datei erzeugt.

Öffne ein **zweites Terminal** im Projektordner und zeige das Protokoll an:

```sh
cat infuse-test.log
```

Sende mir das Protokoll oder die relevanten Zeilen zusammen mit dem Ergebnis. Prüfe es vorher auf persönliche Angaben: Es enthält keine Query-Parameter, Cookies oder Authorization-Header, aber Pfade und ausgewählte Header können Geräte- oder Titelkennungen enthalten. Teile keine Zugangsdaten oder Token. Aus dem Protokoll lässt sich der nächste Test gezielt vorbereiten; das Downloadmerkmal kann allerdings auch in nicht protokollierten Feldern stehen.

Zum Beenden drücke im ersten Terminal `Strg+C`. Anschließend kannst du wieder deine bisherige Jellyfin-Verbindung in Infuse verwenden.

## Nächster Versuch nach Auswertung

Wenn der Dateipfad identifiziert ist, kann eine vorbereitete kleine Kopie mit `--replace-path '/BEOBACHTETER/PFAD' --test-file /pfad/zur/testkopie.mp4` getestet werden. Der Proxy ersetzt nur Antworten mit Status 200 oder 206 auf genau diesem Pfad; das ist keine vollständige Rechteprüfung. Range-Anfragen werden bezogen auf die Testkopie beantwortet. Mit `--delay 30` kann ihre Auslieferung um 30 Sekunden verzögert werden. Mit `--paced-interval 0.4` wird eine bekannte Datei in 64-KiB-Schritten mit 0,4 Sekunden Pause übertragen; `--stream-interval 0.4` simuliert stattdessen eine unbekannte Gesamtlänge mittels HTTP chunked (ignoriert Range und antwortet mit 200). Beide Optionen simulieren keine echte Umwandlung. Der Download muss danach vollständig im Flugmodus abgespielt und nach einer Unterbrechung geprüft werden. `replaced: true` im Protokoll zeigt die Ersetzung an. Ergebnisse stehen in [Infuse-Gerätetest](../../docs/infuse-geraetetest.md).

Der Proxy ist ein temporäres Diagnosewerkzeug für ein vertrauenswürdiges Netzwerk. Er bietet keine TLS-Terminierung, keine WebSocket-Unterstützung und keine produktionsreife Rechteprüfung. Der abschließende Versuch mit leerem Cache und erst beim Tippen gestarteter Umwandlung bleibt offen.
