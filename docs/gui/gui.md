# Synchronik GUI – Entwurf zur Diskussion

Stand: 2026-12-27. Klickbarer Entwurf: [entwurf.html](entwurf.html) (im Browser öffnen).

## Grundidee

- Die App lebt in der **Menüleiste** (Mac) bzw. im **Infobereich der Taskleiste** (Windows). Das Symbol zeigt den Gesamtzustand. Das Hauptfenster öffnet man selten: zum Einrichten, Nachsehen und Wiederherstellen.
- Die GUI ruft nur `synk` auf und liest dessen JSON (architektur.md, Abschnitt 1). Sie kennt weder git noch die GitLab-API.
- Die App startet mit dem Rechner und startet `synk watch` pro Profil. Läuft sie nicht, synchronisiert nichts.
- Leitsatz: **Was mich braucht, steht oben, mit Erklärung und einer klaren Handlung.** Alles andere ist ruhig.

## Bildschirme

| # | Bildschirm | Zweck | synk-Grundlage |
|---|---|---|---|
| 1 | Menüleiste | Zustand je Ordner, letzte Änderungen, „Jetzt senden“, Pause, Konflikt öffnen | `status --json`, `pending --json` |
| 2 | Anmelden | GitLab-Adresse + App-ID (aus Einladungslink), Bestätigung im Browser mit Code | `login --json` |
| 3 | Ordner wählen | Repos, in denen ich Mitglied bin, mit Rolle; ankreuzen, Ablageort | `repos --json`, `add` |
| 4 | Übersicht | Konflikte, Probleme, zurückgehaltene Löschungen mit Handlung; Zustand je Ordner | `status`, `conflicts`, `deletions` |
| 5 | Aktivität | Wer hat was wann geändert; Filter Ordner/Person, Suche nach Datei und Person | `synk log --json` (umgesetzt) |
| 6 | Verlauf | senkrechte Zeitleiste (Neuestes oben) mit Hauptstand, Zweigen als Spuren daneben, Kapiteln als Klammern, Tags | **neu**, F25/F35/F36 |
| 7 | Dateien & Versionen | Zeitregler für den ganzen Ordner + Versionsliste je Datei, wiederherstellen | **neu:** `synk versions`, `synk restore` |
| 8 | Einstellungen | Allgemein, Konto, pro Ordner, Benachrichtigungen | `git config synk.*`, `.synchronik.json` |

## Einstellungen

Drei Ebenen. Was weiter unten steht, überschreibt das Darüber.

| Einstellung | Allgemein | pro Ordner | für alle im Repo (`.synchronik.json`) |
|---|---|---|---|
| Karenzzeit | ✓ | ✓ | |
| Abrufintervall | ✓ | ✓ | |
| Löschschwelle | ✓ | ✓ | |
| Pause (dauerhaft / für 1 Stunde / bis morgen) | ✓ | ✓ | |
| Maximale Dateigröße | | | ✓ (nur Maintainer) |
| Alte Fassungen lokal (partiell / vollständig, F31) | | ✓ | |
| Lokalen Speicher aufräumen (LFS) | ✓ | ✓ | |
| Zweig des Ordners | | ✓ | |
| Benachrichtigungen (Konflikt, Problem, Änderungen von anderen, gelöschte Dateien) | ✓ | ✓ | |
| Mit dem Rechner starten | ✓ | | |
| Sprache DE/EN | ✓ | | |
| Ablageort für neue Ordner (Standard `~/Synchronik`) | ✓ | | |
| Konto: angemeldet als, abmelden, Instanz, Profile | ✓ | | |
| Ausgeschlossene Dateien (zusätzlich) | | ✓ | später ✓ |
| Bandbreite begrenzen | später | | |
| Nur WLAN / nicht im Mobilfunk-Hotspot | später | | |

## Wiederherstellen: Baum oder Time Machine?

Beides, in einem Bildschirm:

- **Zeitregler** (wie Time Machine) über dem Ordner: Ich schiebe auf einen Zeitpunkt und sehe den Ordner, wie er damals war, **auch gelöschte Dateien**. Markierte Zeitpunkte: Tags, Kapitelenden, große Löschungen. Das ist der Weg für „gestern war der Ordner noch da“.
- **Versionsliste** für eine einzelne Datei (wie „Versionen durchsuchen“ in macOS): wer, wann, Vorschau, wiederherstellen. Das ist der häufigste Fall.
- Wiederherstellen **ersetzt** die aktuelle Fassung oder legt sie **als Kopie daneben**. Technisch immer eine neue Sicherung: Die Geschichte wird nie umgeschrieben (I1), andere bekommen die Wiederherstellung wie jede Änderung.
- Alte Fassungen großer Dateien (LFS) und alter Textdateien (partieller Clone) lädt synk erst beim Öffnen. Die GUI zeigt dabei einen Fortschritt.

## Zur Diskussion

1. **Reihenfolge.** Vorschlag für die erste GUI-Version: 1–4 und 8 (einrichten, sehen, Konflikte lösen, Einstellungen). Dann 7 (Wiederherstellen) und 5 (Aktivität). Zuletzt 6 (Verlauf), weil Zweige und Kapitel in synk selbst noch fehlen.
2. **Konflikt lösen in der GUI:** „Beide öffnen“, „Meine behalten“, „Andere behalten“. Behalten heißt: die andere Fassung wird zur Konfliktkopie gelöscht bzw. ersetzt das Original. Reicht das?
3. **Was zeigt das Symbol in der Menüleiste?** Nur Zustand, oder auch eine Zahl (z. B. offene Konflikte)?
4. **Benachrichtigungen:** Konflikte und Probleme immer. Änderungen anderer: nie, gesammelt (z. B. „Andrea hat 5 Dateien geändert“), oder pro Ordner wählbar?
5. **Einladungslink:** Der Admin verschickt einen Link `synchronik://setup?url=…&client_id=…`. Klick öffnet die App mit ausgefüllter Anmeldung. Alternativ eine kleine Datei zum Doppelklicken.
6. **Zweige für Laien:** Im Entwurf öffnet „Mitarbeiten“ einen Zweig als eigenen Ordner daneben (Worktree, F36). Damit muss niemand im Ordner „umschalten“. Ist das die einzige Art, oder auch Umschalten im Ordner?
7. **Profile in der GUI:** versteckt (Standardprofil) und nur unter „Mehrere Personen an diesem Rechner?“ sichtbar?
8. **Agenten in der Aktivität:** Commits von KI-Agenten erkennbar machen (Symbol, eigene Nachricht anzeigen)?
9. **Technik der GUI:** offen. Kandidaten:
   - Wails (Go + System-Webview): eine Sprache mit synk, HTML-Oberfläche wie im Entwurf, klein. Braucht für macOS cgo, das betrifft aber nur die GUI, nicht synk.
   - Tauri (Rust + Webview): ähnlich, andere Sprache.
   - Nativ (SwiftUI + WinUI): bestes Aussehen, aber zwei Oberflächen.
   - Electron: einfach, aber groß.

## Gestaltungsregeln (Prototyp)

- **Raster 12 × 12 px:** Größen, Abstände und Innenabstände sind Vielfache von 12 px (`--u`). Nur Fließtext nutzt halbe Schritte (Zeilenhöhe 18 px). Zeilen in Tabellen und Listen sind 36 px hoch, die Seitenleiste ist 216 px breit (168 px in schmalen Fenstern), Avatare 24 px.
- **Nur Mögliches ist bedienbar:** Was in einem Ordner gerade nicht geht, ist ausgegraut (mit Tooltip, warum): „Jetzt senden“ in Nur-Lese-Ordnern (`read_only` aus `synk status`) und ohne sendbare Dateien, „Jetzt abgleichen“ in pausierten Ordnern. Nur-Lese-Ordner tragen das Abzeichen „Nur lesen“. Ihre lokalen Änderungen meldet `synk pending` als `blocked` und zählen nirgends als „zu senden“.
- **Eine Größe für alle Bedienelemente:** Buttons, Auswahllisten und Eingabefelder sind 24 px hoch, Innenabstand 12 px, Radius 6 px. Es gibt keine kleinen oder großen Varianten, nur die Rollen normal, primär (eine pro Bereich) und Gefahr. Ein gesperrter primärer Button sieht neutral aus, nicht blass blau.
- **Dezente Felder:** Eingabefelder ohne Rand, mit leichter grauer Füllung; Auswahllisten flach mit dünnem Rand und eigenem Pfeil statt des System-Aussehens. Fokus: blauer Rand mit weichem Schein.
- **Prüfen ohne App:** `gui/dev/ui_shots.sh` zeigt die Seiten mit Beispieldaten im Browser (WebKit-naher Headless-Browser) und legt Bildschirmfotos in `/tmp/ui_*.png` ab. Die Seiten lassen sich über die Adresse öffnen (`#activity`, `#pick`, `#login`, `#folder=<pfad>`).
