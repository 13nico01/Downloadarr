# Lokaler Transcoder-Prototyp

Ein manueller CLI-Prototyp, kein Dienst und keine Jellyfin-/Infuse-Integration. FFmpeg mit `libx264` und AAC muss über `PATH` verfügbar sein. Go 1.22 oder neuer wird zum Bauen benötigt.

```sh
# Beispiel: aus dem Projektwurzelverzeichnis
git status --short
cd transcoder
go build -o /pfad/zu/downloadarr-transcoder .
/pfad/zu/downloadarr-transcoder -input /pfad/zur/quelle.mkv -output /pfad/zur/neuen-datei.mp4
```

Der Aufruf verarbeitet die **gesamte Quelldatei**. Vorher verfügbaren Speicherplatz, RAM, Hostlast und Auswirkungen auf andere Dienste prüfen. Für ein erstes Mobilprofil sind insbesondere Sprachauswahl und Untertitel noch zu ergänzen.

Der Standard-Encoder ist CPU/libx264 (CRF 23, Preset medium). Alternativ kann eine unterstützte Intel-VAAPI-GPU explizit gewählt werden:

```sh
/pfad/zu/downloadarr-transcoder -encoder vaapi -device /dev/dri/renderD128 -input /pfad/zur/quelle.mkv -output /pfad/zur/neuen-datei.mp4
```

VAAPI verwendet `h264_vaapi`, Low-Power-Modus und 1600 kbit/s Video als vorläufigen Testwert; der Render-Device-Zugriff, passende VAAPI-Treiber und die Low-Power-Unterstützung sind erforderlich. Das wurde auf einer Intel HD 530 erprobt, nicht allgemein auf allen Intel-GPUs. Bei Fehlern gibt es **keinen automatischen CPU-Fallback**. Hardware-Decoding ist nicht implementiert. Die erste Audiospur wird, falls vorhanden, als AAC mit 128 kbit/s kodiert. Es gibt keine automatische Sprachauswahl und **keine Untertitelauswahl**: Untertitel und Daten werden nicht übernommen. Keine Skalierung, Zielgrößengarantie oder Fortschrittsanzeige; weder CRF noch der VAAPI-Testwert garantieren eine kleinere Datei oder ein bestimmtes Qualitätsniveau. Video ist zwingend, Audio optional. Das Profil ist nicht als mobiles Projektziel oder Gerätetauglichkeit validiert. Decoder- und Filter-Threads sowie CPU-Videoencoder-Threads sind auf jeweils einen begrenzt; dies ist keine allgemeine Ressourcenobergrenze.

Original wird nur gelesen. Eine bereits vorhandene Ausgabe, auch ein symbolischer Link, wird nicht überschrieben. FFmpeg schreibt zunächst eine private temporäre Datei im Zielverzeichnis; nach Erfolg wird sie durch einen atomaren Hardlink ohne Ersetzen veröffentlicht. Das Ziel-Dateisystem muss Hardlinks unterstützen. Bei Fehlern und üblichen Abbruchsignalen wird die temporäre Datei entfernt; bei SIGKILL, Absturz oder Stromausfall kann sie als `.downloadarr-*.mp4` verbleiben. Das Zielverzeichnis muss vertrauenswürdig sein und darf während der Ausführung nicht manipuliert werden. Ausreichend Platz für die vollständige Ausgabe bereithalten. Nicht als abgesicherte Mehrbenutzer- oder Produktionslösung einsetzen.

Tests (erzeugen nur kurze synthetische Fixtures; FFmpeg und ffprobe erforderlich):

```sh
go test -p 1 -v ./...
go vet -p 1 ./...
```
