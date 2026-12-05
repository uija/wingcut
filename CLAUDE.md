## Tasks (goject)

Planung und Aufgaben dieses Projekts liegen im Ticket-System goject, nicht in .md-Dateien.

- Server: http://192.168.178.59:6200 · Projekt-Key: `WC`
- Vor der ersten Nutzung in einer Session die API-Doku inkl. Arbeitsregeln lesen: `curl -s http://192.168.178.59:6200/api`
- Überblick: `curl -s 'http://192.168.178.59:6200/api/projects/WC/tasks?format=md'`

## Arbeitsregeln

- **Ein Thema pro Antwort**, kurz. Nicht viele Fakten oder Vorschläge auf einmal. Was der User nicht beantwortet hat, gilt nicht als abgenickt.
- **Ein Vorschlag ist keine Freigabe.** Architektur und Entscheidungen erst besprechen, dann umsetzen. Nichts überbauen, vorhandenen Code wiederverwenden.
- **Nur im Projektordner arbeiten.** Außerhalb davon nur lesen oder suchen, wenn der User es ausdrücklich erlaubt. Erlaubt ist bisher `~/projects/go/eqdps`; von dort stammen Form-Framework, Menü, Helfer und Stil.
- **goject immer frisch lesen:** vor jedem Arbeitsschritt die Übersicht (`assignee=all`) und den Task mit `format=md` abrufen. Nie mit einem alten Stand arbeiten. Der User meldet Probleme als Issues.
- **Offene Punkte trackst du selbst**, als Kommentar am Task, nicht der User.
- **Committen nach jedem fertigen Abschnitt** ohne Nachfrage. Die WC-Nummer gehört in die Message, und den Commit-Hash als Kommentar an den Task. Nie pushen, wenn nicht verlangt.
- **Native GUI (Gio), keine Web-UI.** Die Oberfläche ist Englisch und übersetzbar; Übersetzungen stehen in `internal/i18n/locales/de.json`.
- Vor dem Abschluss: `go vet ./... && go test ./...`. Zur Sichtprüfung erzeugt `RENDER_DIR=<dir> go test ./internal/view -run Render` PNGs.
