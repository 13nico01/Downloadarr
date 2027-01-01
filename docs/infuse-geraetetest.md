# Infuse/Jellyfin – erster Gerätetest

## Aufbau

Infuse 8.5.13, persönliche Jellyfin-Verbindung über temporären HTTP-Testproxy. Die Originaldatei wurde nicht verändert. Zunächst dienten synthetische 30-Sekunden-Clips als Ersatzdateien; später wurde eine vollständig vorbereitete komprimierte Folge getestet. Der Proxy ist ein Diagnosewerkzeug, keine sichere Produktionskomponente.

## Beobachtungen

| Versuch | Ergebnis |
| --- | --- |
| Originalwiedergabe | `Infuse-Direct/8.5.13` und `/Videos/<item>/stream`; Range-Anfragen. |
| Originaldownload | `Infuse-Download/8.5.13`, gleicher Videopfad, `Range: bytes=0-`, Antwort 206. Download und Offline-Wiedergabe laut Gerätetest erfolgreich. |
| Fertige MP4-Ersatzdatei, bekannte Länge, 206 | Download erfolgreich, Offline-Wiedergabe des Testclips bestätigt. |
| Vollständig vorbereitete echte Folge, GPU-kodierte MP4, 496.447.007 Bytes | Proxy bestätigt `Infuse-Download`, `Range: bytes=0-`, Status 206 und Ersetzung; Transfer 17,084 Sekunden. Nutzer meldet Abschluss und Wiedergabe im Flugmodus. Nicht belegt ist, dass die gesamte Folge am Gerät bis zum Ende kontrolliert wurde; Original unverändert, Kopie ohne Untertitel. |
| 30 Sekunden Verzögerung vor Antwort | Downloadfehler; Proxy protokolliert BrokenPipeError. Exakter Timeout und Ursache nicht nachgewiesen. |
| Fragmentiertes MP4, unbekannte Länge, HTTP chunked, Antwort 200 auf Range-Anfrage, langsame Übertragung | Downloadfehler; Proxy protokolliert BrokenPipeError und ConnectionResetError. Mehrere Variablen gegenüber erfolgreichem Test geändert; Ursache offen. |
| Fragmentiertes MP4, bekannte Länge, 206 | Download und Offline-Wiedergabe bestätigt. |
| Fragmentiertes MP4, bekannte Länge, Range ignoriert und Antwort 200 | Download und Wiedergabe laut Gerätetest erfolgreich; Proxy bestätigt 200 und Ersatzdatei. Offline-Modus für diesen Einzelversuch nicht ausdrücklich bestätigt. |
| Fragmentiertes MP4, unbekannte Länge, HTTP chunked, 200, praktisch ungedrosselt | Downloadfehler laut Infuse; drei BrokenPipeError im Proxy. Kein erfolgreicher Abschluss protokolliert. Im Vergleich zum vorhergehenden 200-Test änderten sich Übertragungsframing und Längenangabe; eine einzelne Ursache ist nicht bewiesen. |
| Fragmentiertes MP4, unbekannte Länge, ohne chunked, Übertragungsende durch Verbindungsschluss | Infuse meldete laut Nutzer einen Fehler; das Proxyprotokoll wurde für diesen Versuch nicht ausgewertet. |
| Fragmentiertes MP4, bekannte Länge, 206, sofort beginnende gedrosselte Übertragung | Download und Wiedergabe laut Gerätetest erfolgreich; Proxy protokolliert 32,45 Sekunden Übertragungsdauer. |

## Schlussfolgerungen und Grenzen

Im beobachteten Setup unterscheidet der User-Agent den Download von der Wiedergabe; ob dies in allen Infuse-Versionen und Szenarien zutrifft, ist nicht geprüft. Fragmentiertes MP4 und ein langsamer kontinuierlicher Download sind bei bekannter Größe akzeptiert. Reines Warten auf die Antwort und die getestete Kombination aus unbekannter Größe, chunked und HTTP 200 scheiterten. Dies beweist nicht, welche einzelne Eigenschaft verantwortlich ist.

Der automatische Erstdownload während einer echten Umwandlung mit unbekannter Endgröße ist **nicht gelöst**. Insbesondere wäre es falsch, eine unbekannte finale Länge als bekannt auszugeben. Range-/Resume-Verhalten, Rechteprüfung, simultane Anfragen und eine echte FFmpeg-Live-Umwandlung sind weiterhin offen. Die ursprüngliche Mediathek und die Zugriffsrechte müssen geschützt bleiben.
