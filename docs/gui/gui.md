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
| 4 | Übersicht | Startseite: alle Ordner auf einen Blick (Zustand, nicht Gesendetes), Handlungen für alle Ordner („Jetzt senden“, „Alle pausieren“). Konflikte und Probleme nur als Zählerzeile („2 Konflikte · 3 offene Benachrichtigungen“) mit Verweis auf die Benachrichtigungen; Einzelheiten stehen dort und auf der Ordnerseite. Ausnahme: abgelaufene Anmeldung (betrifft alle Ordner) | `status`, `notifications` |
| 5 | Aktivität | Wer hat was wann geändert; Filter Ordner/Person, Suche nach Datei und Person | `synk log --json` (umgesetzt) |
| 6 | Verlauf | senkrechte Zeitleiste (Neuestes oben) mit Hauptstand, Zweigen als Spuren daneben, Kapiteln als Klammern, Tags | **neu**, F25/F35/F36 |
| 7 | Versionen | Ordner wählen, Datei suchen; gelöschte Dateien ausblenden (Standard, wie im Finder), mit den anderen zeigen oder nur sie zeigen (Auswahl bleibt gespeichert); Dateien als Verzeichnisbaum (wie Time Machine, Standard) oder als flache Liste mit Pfad relativ zur Ordnerwurzel (immer mit `./` am Anfang); hinter jedem Dateinamen die Zahl der Versionen in Klammern, umschaltbar, die Wahl bleibt gespeichert; beim Suchen klappt der Baum die Treffer auf. Die Dateien nutzen die ganze Breite; ein Klick auf eine Datei schiebt ihre Versionsliste als Schublade von rechts darüber (schließen mit Esc, x oder erneutem Klick auf die Datei; ein Klick auf eine andere Datei wechselt). Versionsliste je Datei: „Öffnen“ (schreibgeschützte Kopie zum Ansehen), „Wiederherstellen“ (neuer Commit, die bisherige Version bleibt). Später: Zeitregler für den ganzen Ordner | `synk versions`, `synk restore` (umgesetzt, architektur.md 6.10) |
| 8 | Einstellungen | Kein Eintrag in der Seitenleiste, sondern wie üblich: Zahnrad unten neben dem Konto, im macOS-Menü „Synchronik > Einstellungen …“ (⌘,) und im Menü des Menüleisten-Symbols (unter Windows das einzige Menü). Abmelden nur hier. Inhalt pro Ordner (oder alle): Wartezeit, Abrufintervall, Löschschwelle, Benachrichtigungen über Änderungen anderer; für die App: Sprache; Konto | `synk settings` (umgesetzt); Sprache in `gui.json` |
| 9 | Benachrichtigungen | Liste neuer Probleme und (wenn gewünscht) Änderungen anderer; auflösen oder ignorieren (einzeln oder alle); aufgelöste verschwinden überall; Badge am Dock-Symbol mit der Zahl der offenen | `synk notifications` (umgesetzt) |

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

**Sprache der App** (umgesetzt): Deutsch oder Englisch, nur für die GUI (synk selbst bleibt englisch). Gespeichert in `gui.json` im Profilordner von synk (`<$SYNK_HOME bzw. Benutzer-Konfiguration/synchronik>/profiles/<profil>/gui.json`), also je Profil. Ohne Wahl entscheidet die Sprache des Rechners: Deutsch, wenn die erste bevorzugte Sprache Deutsch ist (macOS `AppleLanguages`, Windows `GetUserDefaultUILanguage`, sonst `LANG`), sonst Englisch. Nach einer Änderung laden alle Fenster neu, das Menü des Menüleisten-Symbols wechselt sofort. Die Oberfläche hat beide Texte direkt im Code (`L(de, en)`), feste Texte im HTML über ein Wörterbuch.
Das macOS-Menü (Synchronik, Bearbeiten, Fenster) bringt Wails nur englisch mit. Die App beschriftet die Einträge für Deutsch selbst um (`gui/menu.go`, Wortlaut wie in macOS).

**Mit dem Rechner starten** (umgesetzt, MVP 8): Schalter in den Einstellungen unter „App“. macOS: ein LaunchAgent `~/Library/LaunchAgents/<bundle-id>.plist`, der beim Anmelden `open -a <App> --args --autostart` ausführt. So gilt die `LSEnvironment` der App wie beim Doppelklick, und es braucht weder Admin-Rechte noch eine signierte App (anders als `SMAppService`). Windows: Wert unter `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`. Mit `--autostart` gestartet, bleibt das Hauptfenster zu. **Standard: aus** (Entscheidung 2026-12-27). Die App schaltet ihn nie von selbst ein, nur der Nutzer. Läuft die App nicht aus einem installierten Bundle (Entwicklung) oder ist `SYNK_NO_AUTOSTART` gesetzt (die Test-Apps aus `sandbox/make_test_apps.sh`), ist der Schalter gesperrt: Test-Apps starten nie beim Anmelden. macOS meldet einen neuen Eintrag mit „Hintergrundobjekt hinzugefügt“ und listet ihn unter Systemeinstellungen → Allgemein → Anmeldeobjekte, wo man ihn auch abschalten kann.

**Ablageort für neue Ordner** (umgesetzt): Einstellung „App“ und Auswahl beim Einrichten. Gespeichert in `gui.json` (`folder`). Vorrang: gewählter Ort, dann `SYNCHRONIK_FOLDER` (Test-Apps), dann `~/Synchronik`. Bereits eingerichtete Ordner bleiben, wo sie sind.

**Version** (umgesetzt): Einstellungen → App zeigt, aus welchem Commit die App gebaut ist (`git describe --tags --always --dirty`, „-dirty“ bei nicht committeten Änderungen) und wann. `build_mac.sh` setzt beides per `-ldflags`; die Version steht auch in „Über Synchronik“ (`CFBundleVersion`).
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
2. **Konflikt lösen in der GUI:** entschieden und umgesetzt. In den Benachrichtigungen und auf der Ordnerseite hat jeder Konflikt zwei Icons (Lucide): „Auflösen“ (Schraubenschlüssel) und „Ignorieren“ (durchgestrichenes Auge). Auflösen öffnet einen Dialog (schließen mit „x“): links „Gültige Version“, rechts „Konfliktversion“, je mit „Öffnen“, „Im Finder zeigen“ und „Behalten“ in einer Reihe, darunter „Beide behalten“ (die Konfliktversion heißt dann „… (version …)“). Bei „geändert gegen gelöscht“: „Datei behalten“ oder „Doch löschen“. Nach der Wahl schließt der Dialog sofort. Details: architektur.md 6.6 und 6.9.
3. **Was zeigt das Symbol in der Menüleiste?** Nur Zustand, oder auch eine Zahl (z. B. offene Konflikte)?
4. **Benachrichtigungen:** entschieden und umgesetzt. Konflikte und Probleme immer. Änderungen anderer pro Ordner einstellbar: nie, oder welche Arten (neu, geändert, gelöscht). Anzeige als Liste und als Badge am Dock-Symbol (Zahl der offenen), kein Toast. Auflösen oder ignorieren, einzeln oder alle. Ignorierte bleiben sichtbar, aufgelöste verschwinden. Details: architektur.md 6.9.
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
