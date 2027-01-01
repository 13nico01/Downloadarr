# Downloadarr – Projektplan

> Aktueller Stand und Übergabe: [projektstand.md](projektstand.md). Die Ergebnisse der ersten Gerätetests stehen in [infuse-geraetetest.md](infuse-geraetetest.md). Die Abnahme des Erstdownloads bei leerem Cache ist weiterhin offen.

Wer einen Film oder eine Folge in Infuse auf dem iPad oder iPhone für unterwegs lädt, soll eine kleinere Datei in guter Qualität erhalten. Der erste Maßstab ist die eigene Mediathek. Später sollen andere ihren Server mit Docker Compose ebenso einfach anschließen können.

## Gewünschter Funktionsumfang

- Infuse ist bereits mit dem persönlichen Jellyfin-Server verbunden. Diese Verbindung ist der Ausgangspunkt für die erste Version.
- Ein Tipp auf „Laden“ in Infuse muss auch bei leerem Cache genügen. Downloadarr stößt die Umwandlung an und die kleinere Datei landet ohne weiteren Eingriff vollständig auf dem Gerät. Reguläre Wiedergabe soll wie bisher funktionieren.
- Die erste Version erhält ein mobiles Standardprofil. Später sollen Nutzer Qualitätsprofile im Webinterface einfach anpassen können.
- Die Umwandlung soll Hardwarebeschleunigung von Intel, AMD und NVIDIA unterstützen. Welche Hardware zuerst erprobt wird, hängt vom persönlichen Setup ab.
- Downloadarr verwaltet die erzeugten Kopien in einem Cache und räumt ihn automatisch auf. Die Originaldateien bleiben unverändert.
- Ein übersichtliches Webinterface zeigt laufende Aufträge und Live-Statistiken.
- Die Installation soll mit Docker Compose gelingen und ohne Änderungen am bestehenden *arr-Stack auskommen. Für die Veröffentlichung ist die MIT-Lizenz vorgesehen.

## Mobiles Standardprofil

**Priorisierung:** Der Nutzer möchte derzeit sichtbaren Fortschritt beim vollständigen Downloadablauf; Untertitel haben vorerst niedrige Priorität und blockieren die Entwicklung nicht. Die folgenden Untertitelwünsche bleiben als spätere Anforderungen dokumentiert und sind nicht als bereits abgenommen zu verstehen.

| Tonspuren der Quelle | Ton und Untertitel im Download |
| --- | --- |
| Englische Haupttonspur vorhanden | Englischer Ton mit vorhandenen englischen Forced-Untertiteln für fremdsprachige Dialoge und eingeblendete Texte. |
| Englische Haupttonspur fehlt | Originalton mit vollständigen englischen Untertiteln, sofern vorhanden. Fehlen diese, bleibt der Originalton erhalten. |

Zur Abnahme beide Fälle im Flugmodus abspielen. Beim englischen Ton muss die Übersetzung an einer bekannten Stelle automatisch erscheinen und beim anschließenden englischen Dialog wieder verschwinden. Bei einem fremdsprachigen Film mit englischer Untertitelspur müssen auch gewöhnliche Dialoge übersetzt erscheinen.

Ein zweistündiger Film soll ungefähr 2 GB belegen, zehn Folgen à 45 Minuten zusammen ungefähr 8 GB. Die Größen sind Richtwerte. Zur Abnahme gehört die Sichtprüfung typischer Szenen auf dem iPad.

Als Startwert für den Test bietet sich 1 GB pro Stunde einschließlich Ton an. Das entspricht rechnerisch rund 2,2 Mbit/s insgesamt, also 2 GB für den Beispielfilm und 7,5 GB für die zehn Folgen. Welche Auflösung bei diesem Budget gut aussieht, wird mit Material aus der eigenen Mediathek geprüft.

## Installation im persönlichen Setup

Für die Entwicklung wurde inzwischen ein eigener unprivilegierter LXC-Container eingerichtet. Die Intel-iGPU ist als geteilter Render-Device-Zugang verfügbar; der Go-Prototyp unterstützt optional experimentelles H.264-VAAPI-Encoding. Die endgültige Installation und Ressourcenaufteilung werden nach Tests festgelegt. An einem typischen vollständigen Titel sind Dauer, Original- und Downloadgröße noch zu messen.

## Vorgeschlagener Softwarestack

Go für den Dienst und die Jellyfin-Anbindung, FFmpeg für die Umwandlung, SQLite für Profile und Aufträge sowie React und Tailwind für die Oberfläche. Ob ein Reverse Proxy den Download transparent übernehmen kann, hängt davon ab, welche Anfragen Infuse tatsächlich sendet.

## Erster vorgeschlagener Meilenstein

Für Jellyfin-Verbindungen dokumentiert Firecore ab Infuse 7.7 den Verbindungstyp `Infuse-Download` für Offline-Downloads. Das liefert ein Signal für die Erkennung. Offen bleibt, welche Anfrage die eigentlichen Dateidaten abruft und wie Infuse reagiert, während FFmpeg die Kopie noch erstellt. [Firecore-Dokumentation zu Verbindungstypen](https://support.firecore.com/hc/en-us/articles/21072505575319-Connection-Info-for-Emby-Jellyfin-and-Plex)

Auf demselben Gerät denselben Titel einmal abspielen und einmal über Infuse laden. Anfragen und Antworten am Server vergleichen. Danach mit einer vorbereiteten kleinen Testkopie prüfen, ob Infuse den Download annimmt, nach einer Unterbrechung fortsetzt und im Flugmodus vollständig abspielt. So lässt sich der Übertragungsweg prüfen, bevor Encoder und Webinterface entstehen.

Für die Abnahme den Cache leeren und den Versuch mit einem typischen Titel wiederholen. Die Umwandlung beginnt erst beim Tippen. Der Versuch ist bestanden, wenn sich die kleinere Datei danach ohne zweiten Tipp vollständig im Flugmodus abspielen lässt. Zu prüfen sind zwei Varianten: Infuse wartet auf die fertige Datei oder empfängt die ersten Daten bereits während der Umwandlung.

Die Wartezeit lässt sich unabhängig von der Encoderleistung testen, indem die Auslieferung der fertigen Testdatei gezielt verzögert wird. Falls Infuse zu früh abbricht, bietet sich fragmentiertes MP4 für den Versuch mit laufender Übertragung an. FFmpeg unterstützt diese Ausgabe. Ob Infuse sie bei unbekannter Gesamtgröße als Offline-Datei annimmt, ist offen. [FFmpeg-Dokumentation zur Fragmentierung](https://ffmpeg.org/ffmpeg-formats.html#Fragmentation)

## Vorgeschlagene Umsetzung in Etappen

1. **Infuse und Jellyfin am Gerät prüfen.** Die oben beschriebenen Versuche klären, wie die erste Kopie nach einem Tipp vollständig auf das iPad gelangt. Gelingt das mit keiner der beiden Übertragungsvarianten, muss die Integration neu bewertet werden, bevor die Oberfläche gebaut wird.
2. **Das persönliche Profil mit FFmpeg erproben.** Einen typischen Film und eine Folge in der VM per CPU umwandeln. Bild, englischen Hauptton und Forced-Untertitel auf dem Gerät prüfen, Dateigröße und Dauer festhalten.
3. **Den vollständigen Downloadweg in Go bauen.** Eine berechtigte Anfrage dem richtigen Jellyfin-Titel zuordnen und für den Titel und das gewählte Profil genau einen Auftrag starten. Auch bei vorhandener Kopie die Zugriffs- und Downloadrechte prüfen. Zwei gleichzeitige Abrufe sowie einen abgebrochenen Auftrag testen.
4. **Cache und Betrieb ergänzen.** Aufträge und Profile in SQLite speichern, nur vollständige Dateien zur Wiederverwendung freigeben und laufende Transfers bei der Bereinigung schützen. Einen Neustart während der Umwandlung und einen fast vollen Cache testen.
5. **Webinterface und erste Veröffentlichung vorbereiten.** In React und Tailwind Fortschritt, Fehler, Cachebelegung und eingesparten Speicher anzeigen. Eine frische Compose-Installation anhand der öffentlichen Anleitung durchspielen, einschließlich der Einrichtung in Infuse. Das erste Release mit MIT-Lizenz und dokumentierten Testversionen veröffentlichen.
6. **Nach dem persönlichen Einsatz erweitern.** Einstellbare Qualitätsprofile und Hardware-Encoding für Intel, AMD und NVIDIA ergänzen. Für jeden unterstützten Encoder denselben Beispielclip auf Bildqualität, Größe und Dauer prüfen.

## Im Gerätetest zu klären

- Trägt die Dateianfrage im persönlichen Setup das dokumentierte Downloadmerkmal? Wie lange wartet Infuse bei einer noch fehlenden Kopie?
- Kann Infuse die erzeugte Kopie nach einem einzigen Tipp vollständig speichern und nach einer unterbrochenen Übertragung selbstständig fortfahren?
