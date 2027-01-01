# Lokaler Auftragsdienst – Prototyp

Ein manueller, einzelner serieller Worker mit HTTP-API und eingebetteter Oberfläche. **Kein Produktivdienst**, keine Jellyfin-/Infuse-Anbindung, keine Authentifizierung, kein TLS, keine Persistenz, Wiederaufnahme oder Fortschrittsanzeige. Zustand und Fehler verschwinden beim Neustart; bereits fertige Dateien bleiben erhalten. Bei abruptem Abbruch können temporäre Transcoder-Dateien zurückbleiben. Ein einzelner Worker begrenzt nur diesen Prozess auf einen gleichzeitigen Job, nicht andere Worker oder Jellyfin/GPU-Prozesse. Die Warteschlange fasst 32 wartende Aufträge; abgeschlossene Aufträge bleiben bis zum Neustart im Speicher.

## Start

Go 1.22+, FFmpeg, ffprobe und ein separat gebauter Transcoder sind erforderlich. Nur explizit vertrauenswürdige Verzeichnisse verwenden; der ausführende Nutzer benötigt Lese- bzw. Schreibrechte. Beide Verzeichnisse müssen bereits existieren. Aus dem Repository-Wurzelverzeichnis:

```sh
(cd transcoder && go build -o /absoluter/pfad/downloadarr-transcoder .)
(cd worker && go build -o /absoluter/pfad/downloadarr-worker .)
/absoluter/pfad/downloadarr-worker -input-root /absoluter/pfad/input -output-root /absoluter/pfad/output -transcoder /absoluter/pfad/downloadarr-transcoder
```

Dann genau die vom Programm angegebene Loopback-URL im Browser öffnen (Standard `http://127.0.0.1:8080`). `-listen` akzeptiert ausschließlich eine numerische Loopback-IP und Port; `:0` wählt einen freien Port. Kein Reverse Proxy und keine Weiterleitung nach außen. Der Standard ist CPU; experimentell `-encoder vaapi -decoder vaapi` wählen (Transcoder-Voraussetzungen beachten). Das Mobilprofil bleibt aktiv, einschließlich dessen Untertitel-Auswahl und -Grenzen; siehe `transcoder/README.md`.

Die Oberfläche erwartet relative Pfade, z. B. Input `film.mkv` und Output `film.mp4`. Unterverzeichnisse müssen existieren. Ausgabe wird nie bewusst überschrieben. Laufende und wartende Aufträge für denselben Ausgabepfad werden abgewiesen. Fehler nach Abschluss sind in der API sichtbar; diagnostische Transcoder-Ausgaben werden nicht gespeichert, um keine Pfade oder Geheimnisse zu protokollieren.

## API

- `GET /api/jobs`: Liste; `GET /api/jobs/<id>`: einzelner Status (`queued`, `running`, `completed`, `failed`) und ggf. Fehler.
- `POST /api/jobs`: JSON `{"input":"film.mkv","output":"film.mp4"}`; Erfolg 202. Browser-Anfragen benötigen exakt passende `Origin` und `Content-Type: application/json`, z. B. mit curl zusätzlich `-H 'Origin: http://127.0.0.1:8080' -H 'Content-Type: application/json'`.
- Host muss bei allen Anfragen exakt der gebundenen Adresse einschließlich Port entsprechen; fremde und fehlende Origins bei schreibenden Requests werden abgelehnt. DNS-Namen wie `localhost` sind nicht als alternative Host-Header zulässig. Keine CORS-Freigabe.

## systemd-Beispiel

`downloadarr-worker.service.example` dokumentiert eine persönliche Testinstallation mit dediziertem Benutzer, GPU-Gruppe und lokalen Eingabe-/Ausgabeverzeichnissen. Vor Nutzung müssen Benutzer, Gruppen, Binary-Pfade und private Verzeichnisrechte auf dem jeweiligen System eingerichtet und geprüft werden. Der Dienst lauscht ausschließlich auf Loopback und ist **nicht direkt aus dem LAN erreichbar**. Er besitzt weder Authentifizierung noch persistente Jobs; der Autostart macht ihn nicht produktionsreif. Ein Neustart verliert alle Aufträge und kann laufende Konvertierungen abbrechen.

## Sicherheitsgrenzen

Dies schützt gegen versehentliche Pfadüberschreitung und gewöhnliche Cross-Site-/DNS-Rebinding-Anfragen, **nicht gegen lokale Angreifer oder gleichzeitige Dateisystemmanipulation**. Nur vollständig vertrauenswürdige, während der Verarbeitung unveränderliche Verzeichnisbäume nutzen; insbesondere dürfen keine anderen Nutzer darin Dateien, Verzeichnisse, Hardlinks oder Mounts austauschen. Pfadbestandteile mit Symlinks werden zurückgewiesen, aber die Prüfung ist nicht atomar mit dem Dateizugriff. Roots werden beim Start kanonisiert; symbolische Links innerhalb davon sind verboten. Hardlinks und Mounts werden nicht erkannt. Das Transcoder-Binary und PATH für FFmpeg/ffprobe müssen ebenfalls vertrauenswürdig sein. Es gibt keine Sandbox, Ressourcenquoten, Job-Timeouts, Rechteverwaltung oder sichere Bereinigung bei SIGKILL. Nur lokal und mit unprivilegiertem Betriebssystemkonto einsetzen. Vorsicht: Quelldateien und Ausgabe können bei überlappenden Roots denselben Dateibaum teilen; Ausgabeziel darf nicht existieren.

## Tests

`cd worker && go test -race -v ./... && go vet ./...`. Integrationstest baut den echten Transcoder, erzeugt synthetisches Video, nutzt einen realen Loopback-HTTP-Server und dekodiert die Ausgabe mit FFmpeg; CPU statt GPU. Keine Hardware- oder Geräteabnahme.
