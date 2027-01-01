# Lokaler Transcoder-Prototyp

Ein manueller CLI-Prototyp, kein Dienst und keine Jellyfin-/Infuse-Integration. FFmpeg mit `libx264` und AAC muss über `PATH` verfügbar sein. Go 1.22 oder neuer wird zum Bauen benötigt.

```sh
cd /root/Projects/Downloadarr/transcoder
go build -o /pfad/zu/downloadarr-transcoder .
/pfad/zu/downloadarr-transcoder -input /pfad/zur/quelle.mkv -output /pfad/zur/neuen-datei.mp4
```

Für die bereitgestellte Quelle nach erneuter Ressourcenprüfung beispielsweise:

```sh
/root/.hermes/profiles/homelab/cache/scratch/downloadarr-transcoder \
  -input /root/.hermes/profiles/homelab/cache/scratch/downloadarr-real-source.mkv \
  -output /root/.hermes/profiles/homelab/cache/scratch/downloadarr-real-output.mp4
```

Der Beispielaufruf verarbeitet den **gesamten Film** und wurde nicht ausgeführt. Vorher verfügbaren Speicherplatz, RAM und Last prüfen. Binärdatei und Quelldatei im Scratch können automatisch bereinigt werden.

Die erste Videospur wird mit CPU/libx264 (CRF 23, Preset medium), die erste Audiospur, falls vorhanden, als AAC mit 128 kbit/s kodiert. Es gibt keine automatische Sprachauswahl und **keine Untertitelauswahl**: Untertitel und Daten werden nicht übernommen. Keine Skalierung, Hardwarebeschleunigung, Zielgrößengarantie oder Fortschrittsanzeige; CRF garantiert weder eine kleinere Datei noch ein bestimmtes Qualitätsniveau. Video ist zwingend, Audio optional. Das Profil ist nicht als mobiles Projektziel oder Gerätetauglichkeit validiert. Decoder-, Filter- und Videoencoder-Threads sind auf jeweils einen begrenzt; dies ist keine allgemeine Ressourcenobergrenze.

Original wird nur gelesen. Eine bereits vorhandene Ausgabe, auch ein symbolischer Link, wird nicht überschrieben. FFmpeg schreibt zunächst eine private temporäre Datei im Zielverzeichnis; nach Erfolg wird sie durch einen atomaren Hardlink ohne Ersetzen veröffentlicht. Das Ziel-Dateisystem muss Hardlinks unterstützen. Bei Fehlern und üblichen Abbruchsignalen wird die temporäre Datei entfernt; bei SIGKILL, Absturz oder Stromausfall kann sie als `.downloadarr-*.mp4` verbleiben. Das Zielverzeichnis muss vertrauenswürdig sein und darf während der Ausführung nicht manipuliert werden. Ausreichend Platz für die vollständige Ausgabe bereithalten. Nicht als abgesicherte Mehrbenutzer- oder Produktionslösung einsetzen.

Tests (erzeugen nur kurze synthetische Fixtures; FFmpeg und ffprobe erforderlich):

```sh
go test -p 1 -v ./...
go vet -p 1 ./...
```
