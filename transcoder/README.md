# Lokaler Transcoder-Prototyp

Ein manueller CLI-Prototyp, kein Dienst und keine Jellyfin-/Infuse-Integration. FFmpeg mit `libx264` und AAC muss über `PATH` verfügbar sein. Go 1.22 oder neuer wird zum Bauen benötigt.

```sh
# Beispiel: aus dem Projektwurzelverzeichnis
git status --short
cd transcoder
go build -o /pfad/zu/downloadarr-transcoder .
/pfad/zu/downloadarr-transcoder -input /pfad/zur/quelle.mkv -output /pfad/zur/neuen-datei.mp4
```

Der Aufruf verarbeitet die **gesamte Quelldatei**. Vorher verfügbaren Speicherplatz, RAM, Hostlast und Auswirkungen auf andere Dienste prüfen.

## Experimentelles Mobilprofil

Mit `-profile mobile` aktiviert; ohne diese Option bleibt das bisherige Verhalten (`legacy`) unverändert. `ffprobe` muss ebenfalls im PATH sein. Beispiel:

```sh
/pfad/zu/downloadarr-transcoder -profile mobile -input /pfad/zur/quelle.mkv -output /pfad/zur/neuen-datei.mp4
```

Es wählt anhand der Sprachmetadaten (`eng`/`en`) eine englische Haupttonspur, bevorzugt Default und ohne als Kommentar/Bildbeschreibung gekennzeichnete Spuren. Ansonsten wird die Default- bzw. erste nicht als Zusatzton erkennbare Spur verwendet. Ob diese tatsächlich Originalton ist, lässt sich nicht zuverlässig feststellen. Fehlende oder falsche Sprachmetadaten verhindern die korrekte Auswahl. Bei englischem Ton wird nur eine englische, ausdrücklich mit Forced-Disposition markierte Untertitelspur übernommen. Ohne englischen Hauptton wird eine nicht als Forced markierte englische Spur gewählt; deren Vollständigkeit ist nicht verifizierbar. Fehlende Spuren werden gemeldet, nicht erraten. Untertitel werden als `mov_text` mit Default-Disposition ausgegeben, Forced zusätzlich mit Forced-Disposition; Player können diese Kennzeichnungen unterschiedlich behandeln. Mehrere Kandidaten: Default vor erster passender Spur.

Bei einer ausgewählten nicht unterstützten Untertitelkodierung (insbesondere Bilduntertitel) bricht das Programm ausdrücklich ohne Ausgabe ab; OCR gibt es nicht. Bei ASS/SSA können Gestaltung und Positionierung verloren gehen, worauf hingewiesen wird. Weitere Video-, Audio-, Untertitel- und Datenströme werden nicht übernommen; die Quelle bleibt erhalten. Das Profil ist weder auf einem iPad noch für Offline-Wiedergabe abgenommen und garantiert keine Zielgröße.

Der Standard-Encoder ist CPU/libx264 (CRF 23, Preset medium). Alternativ kann eine unterstützte Intel-VAAPI-GPU explizit gewählt werden:

```sh
/pfad/zu/downloadarr-transcoder -encoder vaapi -device /dev/dri/renderD128 -input /pfad/zur/quelle.mkv -output /pfad/zur/neuen-datei.mp4
```

VAAPI verwendet `h264_vaapi`, Low-Power-Modus und 1600 kbit/s Video als vorläufigen Testwert; der Render-Device-Zugriff, passende VAAPI-Treiber und die Low-Power-Unterstützung sind erforderlich. Der bisherige VAAPI-Encoderpfad dekodiert auf der CPU und lädt Frames mit `format=nv12,hwupload` hoch; er wurde auf einer Intel HD 530 erprobt, nicht allgemein auf allen Intel-GPUs. Bei Fehlern gibt es **keinen automatischen CPU-Fallback**.

### Experimentelles VAAPI-Hardware-Decoding

```sh
/pfad/zu/downloadarr-transcoder -encoder vaapi -decoder vaapi -device /dev/dri/renderD128 -input /pfad/zur/quelle.mkv -output /pfad/zur/neuen-datei.mp4
```

`-decoder` akzeptiert `cpu` (Standard) oder `vaapi`; `vaapi` erfordert `-encoder vaapi`. FFmpeg, VAAPI-Treiber, Zugriffsrechte und Gerät müssen Hardware-Decoding des konkreten Quell-Codecs, Profils und Pixelformats sowie H.264-Low-Power-Encoding unterstützen. Der experimentelle Pfad fordert VAAPI-Hardwareframes an und gibt diese ohne `hwdownload`/`hwupload` direkt an den Encoder weiter; `format=vaapi` verhindert die automatische Übergabe von Softwareframes. FFmpeg-Fehler werden ausgegeben und brechen ohne automatischen erneuten Versuch oder CPU-Fallback ab. Der direkte Pfad ist noch nicht auf einer GPU geprüft; Fähigkeiten mit `vainfo --display drm --device /dev/dri/renderD128` und anschließend mit einem kurzen, entbehrlichen Testclip auf dem tatsächlichen System prüfen. Die lokale HD 530 meldete H.264 High und HEVC Main als `VAEntrypointVLD`; daraus folgt keine Unterstützung für beliebige Profile oder 10-Bit.

Das VAAPI-Hardwareformat ist nicht gleichbedeutend mit NV12: Das zugrunde liegende Oberflächenformat hängt von Quelle, Treiber und Hardware ab; Encoder-Kompatibilität ist nicht garantiert. Es gibt keine explizite Bit-Tiefen-Konvertierung, Farbmanagement- oder HDR-zu-SDR-Tonemapping-Pipeline. Für 10-Bit/HDR daher weder Erfolg noch korrekte Farben, Metadaten oder verlustfreie Erhaltung annehmen; nicht für HDR-Material verwenden, wenn das Ergebnis nicht separat geprüft werden kann. Audio wird weiterhin auf der CPU verarbeitet.

GPU, Speicherbandbreite, CPU und RAM werden mit anderen Diensten wie Jellyfin geteilt; ein paralleler Decode/Encode kann diese beeinträchtigen und es gibt keine Reservierung oder Lastbegrenzung. Keine Hardwareversuche während eines wichtigen laufenden Jobs starten.

Ton wird, falls vorhanden, als AAC mit 128 kbit/s kodiert. Im Legacy-Profil wird die erste Audiospur gewählt; Untertitel und Daten werden nicht übernommen. Keine Skalierung, Zielgrößengarantie oder Fortschrittsanzeige; weder CRF noch der VAAPI-Testwert garantieren eine kleinere Datei oder ein bestimmtes Qualitätsniveau. Video ist zwingend, Audio optional. Decoder- und Filter-Threads sowie CPU-Videoencoder-Threads sind auf jeweils einen begrenzt; dies ist keine allgemeine Ressourcenobergrenze.

Original wird nur gelesen. Eine bereits vorhandene Ausgabe, auch ein symbolischer Link, wird nicht überschrieben. FFmpeg schreibt zunächst eine private temporäre Datei im Zielverzeichnis; nach Erfolg wird sie durch einen atomaren Hardlink ohne Ersetzen veröffentlicht. Das Ziel-Dateisystem muss Hardlinks unterstützen. Bei Fehlern und üblichen Abbruchsignalen wird die temporäre Datei entfernt; bei SIGKILL, Absturz oder Stromausfall kann sie als `.downloadarr-*.mp4` verbleiben. Das Zielverzeichnis muss vertrauenswürdig sein und darf während der Ausführung nicht manipuliert werden. Ausreichend Platz für die vollständige Ausgabe bereithalten. Nicht als abgesicherte Mehrbenutzer- oder Produktionslösung einsetzen.

Tests (erzeugen nur kurze synthetische Fixtures; FFmpeg und ffprobe erforderlich):

```sh
go test -p 1 -v ./...
go vet -p 1 ./...
```
