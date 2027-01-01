# Downloadarr

Downloadarr soll kleinere Offline-Kopien für Infuse mit Jellyfin ermöglichen. Der aktuelle Schwerpunkt ist die technische Machbarkeit des ersten Downloads bei leerem Cache; der produktive Dienst ist noch nicht implementiert.

## Einstieg und aktueller Stand

- [Projektplan und Abnahmekriterien](docs/projektplan.md)
- [Aktueller Projektstand und Übergabe für neue Chats](docs/projektstand.md)
- [Ergebnisse der Infuse-Gerätetests](docs/infuse-geraetetest.md)
- [Anleitung für den Testproxy](experiments/infuse-proxy/README.md)
- [Manueller Transcoder-Prototyp](transcoder/README.md)
- [Lokaler Auftragsdienst-Prototyp](worker/README.md)
- [Experiment: Jellyfin-Anfragen erkennen](experiments/jellyfin-gateway/README.md)
- [Experiment: Live-fMP4 mit festem Umfang](experiments/live-stream/README.md)
- [Experiment: begrenzter Jellyfin-Kaltstart](experiments/cold-download/README.md)

Der Testproxy ist ein temporäres Diagnosewerkzeug, keine fertige Installation oder produktionsreife Sicherheitskomponente.
