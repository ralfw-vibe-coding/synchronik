# Synchronik – Hinweise für die Arbeit am Code

Synchronik ist eine Dateiablage auf Git-Basis (wie Dropbox, aber mit Versionsgeschichte, Meilensteinen und Zweigen). Kern ist das CLI `synk` in Go.

## Quellen der Wahrheit

- `docs/spezifikation.md` – Anforderungen (F…, N…), MVP-Umfang, Abnahmeszenarien (A…)
- `docs/architektur.md` – Leitlinien (L…), Sicherheitsinvarianten (I1–I7), Git-Konfiguration, Paketstruktur
- `docs/ki-arbeit.md` – Arbeitsweise von KI-Agenten mit Synchronik-Repos

Entscheidungen, die sich beim Programmieren ergeben, in diese Dokumente nachtragen.

## Regeln

- **Sicherheitsinvarianten I1–I7 (architektur.md) sind unverletzlich.** Kein Force-Push, nie ungesicherte lokale Änderungen überschreiben, im Zweifel anhalten und melden.
- **Logik und Operationen trennen (L7/L8):** Entscheidungen als reine Funktionen in `internal/plan` u. ä., Ein-/Ausgabe in dünnen Adaptern (`internal/git`, `internal/fsx`, …).
- **Echtes Git als Prozess (L2):** alle Git-Aufrufe nur über `internal/git`. Keine Git-Bibliotheken.
- **`CGO_ENABLED=0`:** keine cgo-Abhängigkeiten, damit Cross-Compiling für macOS und Windows funktioniert.
- **Abhängigkeiten minimal:** Standardbibliothek bevorzugen, jede weitere Abhängigkeit begründen.
- **Sprache:** Code, Bezeichner, Kommentare, CLI-Ausgaben und Commit-Nachrichten auf Englisch. Dokumentation in `docs/` auf Deutsch.

## Tests

- `go test ./...`
- Unit-Tests für reine Logik. Szenario-Tests mit echtem Git: `internal/testenv` erzeugt ein lokales Bare-Repo als „Server“ und Klone als Nutzer A, B, … in temporären Ordnern, isoliert von der globalen Git-Konfiguration.
- Abnahmeszenarien aus der Spezifikation werden als Tests mit Namen `TestA<nr>_…` umgesetzt.
