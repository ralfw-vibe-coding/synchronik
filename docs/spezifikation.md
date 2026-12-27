# Synchronik – Spezifikation

Stand: 2026-12-24

## 1. Ziel

**Synchronik** (Kommandozeile: `synk`) – der Name verbindet *syn* (zusammen, teilen) und *Chronik* (Versionsgeschichte) – macht Git-Repositories für Laien so benutzbar wie Dropbox: Repo wählen, Ordner festlegen, fertig. Danach arbeiten die Nutzer ganz normal mit Dateien. Commit, Push und Pull laufen unsichtbar im Hintergrund.

Damit kann eine Organisation ihre Dateiablage statt mit SharePoint, Dropbox oder Google Drive mit Git-Repos auf einem GitLab-Server realisieren.

**Kernargument: keine Kosten pro Nutzer.** Die Lösung muss auch bei steigender Mitarbeiterzahl billig bleiben.

**Synchronik ist Open Source**, kein kommerzielles Produkt. Lizenz noch offen. Der Name enthält bewusst nicht „Git“, denn die [Git-Markenrichtlinie](https://git-scm.com/about/trademark) verbietet „Git“ als Wortbestandteil. Zulässig ist der Untertitel „… for Git“.

## 2. Organisationsmodell

- Die Organisation legt fest, welche Repos sie braucht, zum Beispiel ein persönliches Repo pro Mitarbeiter sowie Repos für Teams, Abteilungen (Buchhaltung, Geschäftsführung) und Projekte.
- **Zugriffsrechte gibt es nur auf Repo-Ebene**, lesend oder schreibend. Ein Mitarbeiter kann mehreren Repos zugeordnet sein.
- GitLab-Gruppen und -Untergruppen bilden die Struktur der Organisation ab. Rechte werden über Gruppen vererbt.

### 2.1 Einrichtung ohne Access-Tokens

Laien legen nie ein Access-Token an. Der Ablauf:

1. **Admin:** legt in GitLab sein Konto an, dann eine Gruppe für die Organisation, darin die Team-Repos, und lädt die Nutzer in die Repos (oder Gruppen) ein: Rolle Reporter zum Lesen, Developer zum Schreiben. Das geschieht im GitLab-Web, ohne synk.
   - Einmalig: eine OAuth-Anwendung „Synchronik“ in der Gruppe der Organisation (gitlab.com) bzw. für die ganze Instanz (eigener Server). Nicht vertraulich, Scopes `read_api`, `read_repository`, `write_repository`, Option „Device authorization grant“ eingeschaltet (sie ist bei neuen Anwendungen aus). Die Application ID gibt der Admin an die Nutzer weiter. synk enthält keine ID, weil jede Organisation ihre eigene Anwendung nutzt.
2. **Nutzer:** legt bei der Einladung sein GitLab-Konto an, vielleicht auch ein persönliches Repo.
3. **Nutzer in der Synchronik-App:** „Anmelden bei GitLab“. Der Browser öffnet sich mit eingetragenem Code, der Nutzer bestätigt „Synchronik erlauben“. Adresse der Instanz und Application ID kommen vom Admin, später per Einladungslink oder Einrichtungsdatei, damit niemand sie abtippen muss. Im MVP: `synk login --client-id <id> [<adresse>]`.
4. Die App zeigt die Repos, in denen er Mitglied ist, mit seiner Rolle. Er wählt eines und einen Ordner. Die URL muss er nicht kennen.
5. Danach meldet er sich nie wieder an: synk erneuert die Anmeldung selbst, bis er sie in GitLab widerruft oder sich abmeldet.

Persönliche Access-Tokens (`synk login --token`) bleiben für Tests und Profis.
  - Rolle *Reporter* = lesen
  - Rolle *Developer* = schreiben
  - Rolle *Maintainer/Owner* = verwalten, Sonderrechte (z. B. DSGVO-Löschung)

## 3. Plattform und Rahmenbedingungen

- **Server im Betrieb:** GitLab Community Edition (CE), kostenlos. Betrieb selbst oder bei einem Hoster zum Festpreis pro Server. Kostenpflichtige Editionen (Premium/Ultimate, Abrechnung pro Nutzer) sind ausgeschlossen. Mindestversion **GitLab 17.9**.
- **gitlab.com** ist für MVP, Entwicklung und kleine Piloten zulässig. Für den Betrieb in Organisationen taugt es nicht: Im Free-Tarif gilt ein Limit von 5 Nutzern pro Namespace, darüber wird pro Nutzer bezahlt. Der Client behandelt gitlab.com wie jede andere Instanz (nur andere URL).
- **Der Client setzt nur Funktionen voraus, die im Free-Tarif bzw. in der CE enthalten sind** (Prüfung siehe 3.1).

### 3.1 Prüfung: Hat die CE alles, was gebraucht wird?

Stand der Prüfung: 2026-12-23, anhand der GitLab-Dokumentation.

| Benötigt | Wofür | Im Free-Tarif / CE | Anmerkung |
|---|---|---|---|
| Gruppen, Untergruppen, Rollen (Reporter/Developer) | Organisation, Lese-/Schreibrechte | ja | Kernfunktion |
| OAuth-Anwendungen + Device Authorization Grant | Anmeldung (F1) | ja | ab 17.1 dokumentiert. Zur Sicherheit Mindestversion 17.9 |
| Git LFS | große Dateien (F10) | ja | |
| Partieller Clone (`--filter=blob:none`) | wenig lokale Historie (N2) | ja | seit Jahren standardmäßig aktiv. Im Abnahmetest A14 bestätigen |
| Geschützte Zweige, Force-Push verbieten | Sicherheit (I1) | ja | |
| API: Projekte, eigene Zugriffsrechte, Nutzerdaten | `add`, Nur-Lese-Erkennung (F14) | ja | |
| „Remove blobs“ (Repository-Wartung) | DSGVO-Löschung (F21) | ja (Seite gilt für alle Tarife) | ab 17.9 allgemein verfügbar. Rolle Owner nötig. Vor F21 nochmals prüfen |
| LFS-Dateisperren (exklusiv, per Kommandozeile/API) | Datei-Sperren (F22) | ja | |
| Webhooks | Echtzeit (F23) | ja | |
| *Nicht benötigt:* Push-Regeln, Sperren per Weboberfläche | – | nein (Premium) | übernimmt der Client |

**Ergebnis: Alles, was gebraucht wird, ist im Free-Tarif enthalten.**

**Zu prüfen bei der Wahl des Servers:** GitLab gibt es als echte **Community Edition (MIT-Lizenz)** und als Enterprise Edition ohne Lizenz („Free“). Die Lizenzbedingungen von GitLab nennen ein Limit von 5 Nutzern für Free-Instanzen. Ob das auch für selbst betriebene Server gilt, ist nicht eindeutig. Die echte CE ist davon sicher nicht betroffen. Deshalb **bei Hostern ausdrücklich CE verlangen.**
- **Client-Betriebssysteme:** macOS und Windows.
- **Aufbau:** Sync-Engine als Kommandozeilenprogramm `synk` (Go, Projektname Synchronik) und eine spätere GUI darüber (Symbol in Menüleiste bzw. Infobereich der Taskleiste). Details: [architektur.md](architektur.md).

## 4. Funktionale Anforderungen (Gesamtbild)

Die Spalte **MVP** zeigt, was in die erste Version gehört (siehe Abschnitt 6).

| Nr. | Anforderung | MVP |
|---|---|---|
| F1 | **Konten:** Anmeldung bei GitLab im Client per Device-Flow. Der Client sieht nie ein Passwort. Zugangsdaten liegen im Schlüsselbund (Mac) bzw. in der Anmeldeinformationsverwaltung (Windows). | ja (ein Konto, eine GitLab-Instanz). Zuerst Anmeldung per Access-Token (`synk login`), Device-Flow folgt |
| F2 | **Mehrere Konten/Instanzen** gleichzeitig | später |
| F3 | **Repos hinzufügen** per URL oder Projektname („gruppe/projekt“) | ja |
| F4 | **Repos auswählen** aus den Repos, in denen der Nutzer Mitglied ist, mit Rolle (später als Gruppenbaum) | ja: `synk repos [--json]` als Grundlage. Auswahl in der GUI später |
| F5 | **Ablageort:** pro Repo frei wählbarer lokaler Ordner | ja |
| F6 | **Teilmengen:** nur ausgewählte Unterordner synchronisieren (Sparse Checkout) | später |
| F7 | **Automatik pro Repo:** Commit nach einer Karenzzeit (Standard 2 Min. nach der letzten Änderung), Abrufintervall für den Abgleich mit dem Server (Standard 1 Min.), Pause-Schalter | ja |
| F8 | **Konflikte:** Der Client überschreibt nie und schiebt nie per Force. Ein Merge wird nur übernommen, wenn er glatt läuft. Sonst entsteht eine **Konfliktkopie** (für Text- und Binärdateien gleich), und der Nutzer bekommt einen Hinweis. Die Fassung, die zuerst auf dem Server war, behält den Namen. Namensschema der Kopie: `abc (conflict 2026-12-24 21-20-32 bernd).docx`, siehe architektur.md 6.4. | ja |
| F9 | **Ausschlüsse:** Systemdateien (`.DS_Store`, `Thumbs.db`, `desktop.ini`), temporäre und Sperrdateien (`~$*`, `~WRL*.tmp`, `.~lock.*#`, `*.tmp`) werden automatisch ignoriert. | ja |
| F10 | **Binärdateien und große Dateien:** Alles, was keine Textdatei ist, läuft über Git LFS. Textdateien bleiben normal in Git, damit sie zusammengeführt werden können. Regeln siehe architektur.md, Abschnitt 6.1. **Höchstgröße pro Repo** (Standard 100 MB, einstellbar in `.synchronik.json`, z. B. 25 MB gegen versehentlich abgelegte Videos): Größere Dateien werden nicht committet, bleiben lokal liegen und werden gemeldet. Ändert jemand die Grenze, erfahren es alle. Schutz gegen Irrtum, nicht gegen Absicht: Wer Git direkt benutzt, kommt vorbei. | ja |
| F11 | **Dateinamen:** Der Client prüft vor dem Commit gegen die strengsten Regeln von Mac und Windows (verbotene Zeichen, reservierte Namen, Groß/Klein-Kollisionen, Pfadlänge > 240). Ungültige Dateien werden nicht committet, sondern gemeldet, nie still umbenannt. Ungültige Namen, die vom Server kommen, werden übersprungen und gemeldet. | ja |
| F12 | **Offene Dateien:** Dateien, die gerade geschrieben werden oder geöffnet sind, werden nicht angefasst. Eingehende Änderungen an geöffneten Dateien werden zurückgestellt, bis die Datei geschlossen ist. Programme ohne erkennbare Sperre: Speichert jemand auf einem Stand, der älter ist als die zuletzt angekommene Fassung, wird das erkannt (macOS) und zusammengeführt (Text) oder zur Konfliktkopie. Erkennung siehe architektur.md, Abschnitt 6.3. | ja (Speichern auf altem Stand: macOS) |
| F13 | **Massenlöschung:** Ab einer Schwelle (Standard 50 Dateien, pro Ordner einstellbar) werden Löschungen zurückgehalten, Änderungen und neue Dateien gehen trotzdem durch. Der Nutzer bestätigt die Löschungen oder nimmt sie zurück. Verschiebungen zählen nicht als Löschung. Ist der ganze Repo-Ordner verschwunden, pausiert der Sync. | ja |
| F14 | **Nur-Lese-Repos:** Es werden nur Änderungen vom Server geholt. Lokale Änderungen werden nicht committet, sondern gemeldet. | ja |
| F15 | **Lokaler Schreibschutz** für Nur-Lese-Repos (Dateien schreibgeschützt setzen) | später |
| F16 | **Status:** synchron, läuft, wartet (Karenzzeit, geöffnete Datei), Konflikt, Problem, offline, pausiert. Abfragbar als Text und JSON. | ja |
| F17 | **Symbol** in Menüleiste/Taskleiste, Benachrichtigungen bei Problemen und bei jeder neuen Konfliktkopie, mit Erklärung (F34). Wer auf altem Stand gespeichert hat, muss sofort erfahren, dass seine Änderungen jetzt in einer Kopie stehen, und warum | später (GUI) |
| F18 | **Tags:** Ein Stand bekommt einen Namen, wenn etwas abgeschlossen ist („Angebot verschickt“). Bewusst kein „Meilenstein“: Es gibt keinen Plan, auf den man zuläuft, nur eine Erinnerung im Nachhinein. Technisch ein Git-Tag. In der deutschen GUI ggf. „Markierung“ oder „Lesezeichen“ | später |
| F19 | **Zeitleiste** mit Tags, Kapiteln und automatischen Sicherungspunkten, einzelne Dateien auf früheren Stand zurückholen | Dateien zurückholen: umgesetzt (`synk versions`, `synk restore`, GUI „Versionen“, auch gelöschte Dateien). Zeitleiste, Tags, Kapitel: später |
| F20 | **Umgeschriebene Historie erkennen** (z. B. nach DSGVO-Löschung): Der Client erkennt das, sichert lokale Änderungen, übernimmt den neuen Stand und spielt die Änderungen wieder ein. | MVP: erkennen und anhalten, mit Hinweis. Automatisch übernehmen: später |
| F21 | **DSGVO-Löschung** aus der Historie: Sonderfall für Maintainer/Owner über die GitLab-Funktionen zur Repository-Bereinigung, nicht über den normalen Client | später |
| F22 | **Datei-Sperren** über LFS („Ich bearbeite das gerade“) | später, optional |
| F23 | **Echtzeit-Benachrichtigung** über Webhooks und einen kleinen Vermittlungsdienst neben dem GitLab-Server | später, optional |
| F24 | **Profile:** Auf einem Rechner können mehrere voneinander getrennte synk-Profile laufen, jedes mit eigenem Konto, eigener Konfiguration und eigenen Repos. Dasselbe Repo darf mehrfach geklont sein (z. B. `/repos/a-klon1` für Peter, `/repos/a-klon2` für Paul). Zweck: Testen und Vorführen mehrerer Nutzer auf einem Rechner. | ja |
| F25 | **Zweige:** Ein Nutzer legt einen Zweig an (z. B. „Preise 2027“), arbeitet darin gesichert und synchronisiert, ohne dass andere es sehen. Er kann andere einladen, Änderungen aus dem Hauptstand übernehmen, den Zweig am Ende übernehmen (zusammenführen) oder verwerfen. Synchronisiert wird jeweils der Zweig, der im Ordner gerade aktiv ist. | später. Der Sync-Kern wird aber von Anfang an zweigfähig gebaut (keine fest verdrahtete Annahme „nur Standardzweig“) |
| F26 | **Freigaben:** Statt einen Zweig direkt zu übernehmen, stellt der Nutzer eine Freigabe-Anfrage (GitLab Merge Request). Andere prüfen, kommentieren und geben frei. | später |
| F27 | **Notiz zu einem Stand:** Der Nutzer sichert den aktuellen Stand sofort, mit eigener Beschreibung („Kundenwünsche vom Telefonat eingearbeitet“). Liegt zwischen automatischer Sicherung und Tag. | später |
| F28 | **Andere Git-Werkzeuge im selben Repo:** KI-Agenten (z. B. Claude Code), Obsidian Git oder Entwickler dürfen im selben Ordner mit Git arbeiten, also eigene Commits mit eigenen Nachrichten machen. Synchronik trägt das mit: Fremde Commits werden unverändert synchronisiert, laufende fremde Git-Vorgänge werden abgewartet, fremde Sperren nie entfernt. Regeln siehe architektur.md, L9. Empfohlene Arbeitsweise für KI: [ki-arbeit.md](ki-arbeit.md). | ja (Grundregeln). Steht der Ordner nicht auf dem Standardzweig, pausiert der Sync im MVP mit Hinweis |
| F29 | **Smartphones** (iOS, Android) | später |
| F30 | **Änderungen in Office-Dateien sichtbar machen:** Unterschiede zwischen zwei Fassungen von Word- und Excel-Dateien anzeigen (über Umwandlung in Text bzw. Tabellen) | später, optional |
| F31 | **Vollständige Historie lokal (Option pro Repo):** statt partiellem Clone alle Fassungen der Nicht-LFS-Dateien lokal. Sinnvoll für Ablagen, in denen KI viel mit der Geschichte arbeitet (`git log -S`, `git log -p`), damit nicht jede Abfrage Downloads auslöst. Standard bleibt der partielle Clone. | ja (`synk add --full-history`) |
| F32 | **synk für Linux ohne Oberfläche:** für Server und VMs, in denen Agenten dauerhaft arbeiten | später |
| F33 | **Zweige aus Worktrees automatisch sichern:** synk erkennt Worktrees des Repos und pusht deren Zweige, damit Arbeit von KI-Agenten nicht nur lokal liegt | später, optional |
| F34 | **Konflikte erklären:** Zu jeder Konfliktkopie hält synk fest, wodurch sie entstanden ist (z. B. „gleichzeitig geändert“, „auf altem Stand gespeichert, die neuere Fassung kam um 10:42 von Anna“, „geändert, während die Datei geöffnet war“) und gibt einen Tipp, wie man das künftig vermeidet. Die Erklärung steht in der Meldung, in `synk conflicts` und in der Historie, damit alle Beteiligten sie sehen. Grundsatz: lieber transparent als still. | ja |
| F35 | **Kapitel:** Wer weiß, dass er etwas beginnt, aber keinen eigenen Zweig dafür braucht, öffnet ein Kapitel („Preisliste 2027 überarbeiten“) und schließt es, wenn er fertig ist. Alle eigenen Änderungen dazwischen gehören zum Kapitel. Kapitel sind **persönlich**: Anna kann eins offen haben, während Bernd ein anderes oder keins offen hat. Annas Commits gehören zu Annas Kapitel. Pro Person und Zweig ist höchstens ein Kapitel offen. Wer ein zweites öffnen will, wird erinnert, dass noch eins offen ist, und bekommt den Hinweis auf Zweige oder Worktrees. Ein Kapitel gibt es auf dem Hauptstand wie in einem Zweig. Technisch ein Tag-Paar (Beginn, Ende) plus die Autorin der Commits dazwischen. Commits anderer im selben Zeitraum gehören nicht dazu. Die Zeitleiste zeigt Kapitel als Klammer. Begriff bewusst nicht „Issue“, das kollidiert mit Kanban und GitHub/GitLab-Issues. | später |
| F36 | **Worktrees für alle:** Ein Worktree ist ein Zweig mit eigenem Ordner. Statt im Ordner „Buchhaltung“ auf einen Zweig „Monatsabschluss“ umzuschalten, entsteht daneben ein Ordner „Buchhaltung - Monatsabschluss“, in dem man arbeitet. Der Hauptordner bleibt unverändert und wird weiter synchronisiert. Das ist leicht zu verstehen, wenn man es gut erklärt. synk legt Worktrees mit einem Befehl an, synchronisiert ihren Zweig wie jeden anderen Ordner und hilft beim Übernehmen und Aufräumen (vgl. F25, F26, F33). | später |

## 5. Nicht-funktionale Anforderungen

| Nr. | Anforderung |
|---|---|
| N1 | **Kein Datenverlust.** Keine Operation darf eine lokale Änderung oder eine Fassung auf dem Server vernichten (Invarianten siehe architektur.md). |
| N2 | **Lokal liegt nicht die ganze Historie:** partieller Clone (`--filter=blob:none`) und LFS. Lokal liegt etwa der aktuelle Stand. Alte LFS-Versionen werden regelmäßig aufgeräumt (`git lfs prune`). Die volle Historie liegt auf dem Server. Alte Versionen werden bei Bedarf nachgeladen. |
| N3 | **Byte-identische Dateien** auf Mac und Windows: keine Umwandlung von Zeilenenden, Unicode-Normalisierung (NFC) für Dateinamen. |
| N4 | **Robust gegen Abbrüche:** Absturz, Ausschalten, Netzverlust. Der nächste Durchlauf setzt sauber fort. |
| N5 | **Geringe Last:** Abfrage beim Server ohne Datentransfer (`ls-remote`). Holen nur bei Änderung. |
| N6 | **Sprache:** Das CLI hat eine **englische Schnittstelle** (Befehle, Optionen, Textausgabe). Die GUI bietet **Deutsch und Englisch**, umschaltbar. Dafür liefert `status --json` Meldungen als **Codes mit Parametern** (z. B. `invalid_filename`, `{path, reason}`), die die GUI übersetzt. Namen, die das CLI selbst erzeugt (z. B. Konfliktkopien), sind sprachunabhängig. |
| N7 | **Verteilung:** Im MVP wird synk **auf dem Zielrechner aus dem Quellcode gebaut**, per Skript (`scripts/install.sh`, `scripts/install.ps1`) oder durch einen KI-Assistenten. Ohne Admin-Rechte, ohne Signaturzertifikat (lokal gebaute Programme lösen keine Gatekeeper- oder SmartScreen-Warnung aus). Das gilt für Entwicklung, Profis und Pilotkunden mit Unterstützung. **Laien** bauen die App mit einem Befehl selbst (`scripts/install.sh --install-prereqs --app`, oder ein KI-Assistent tut es) oder bekommen sie fertig gebaut weitergegeben (einmal „Trotzdem öffnen“). Eine Notarisierung mit bezahltem Apple-Konto gibt es nicht (Entscheidung 2026-12-27: Open Source). Wer selbst aus dem Open-Source-Repo baut, braucht Go (für die GUI auf dem Mac zusätzlich die Xcode-Kommandozeilenwerkzeuge). Diese Abhängigkeiten sind dokumentiert und lassen sich per Skript oder von einem KI-Assistenten wie Claude Code auflösen. Details: [installation.md](installation.md). |

## 6. MVP

**Ziel:** Ein Mitarbeiter kann ein oder mehrere Repos einer GitLab-Instanz per Kommandozeile einrichten. Danach synchronisieren sie dauerhaft und sicher, auf Mac und Windows, ohne dass er sich darum kümmert. Zwei Mitarbeiter können am selben Repo arbeiten, ohne dass Daten verloren gehen.

### Umfang

1. **Anmelden:** `synk login [<gitlab-url>]` per Device-Flow im Browser (OAuth-Anwendung auf der Instanz registriert, siehe 2.1). Funktioniert mit gitlab.com und selbst betriebenen Instanzen. Anmeldung im Schlüsselbund des Systems, sie erneuert sich selbst. Git erhält die Zugangsdaten über `synk` als Credential-Helper. Zum Testen gibt es zusätzlich das persönliche Access-Token (`--token`). `synk repos` listet die Repos des Kontos.
2. **Einrichten:** `synk add <gruppe/projekt | repo-url> <folder> [--full-history]` mit partiellem Clone (bzw. vollständiger Historie, F31), Git-Konfiguration nach architektur.md, LFS-Regeln (`.gitattributes`) anlegen, falls noch nicht vorhanden, Zugriffsrecht (lesen/schreiben) über die API ermitteln.
3. **Synchronisieren:** `synk sync` führt einen Durchlauf aus, `synk watch` läuft dauerhaft (Abrufintervall und Ende der Karenzzeit). Umfang: F7–F14, F20 (erkennen und anhalten).
4. **Steuern:** `synk status [--json]`, `synk pause|resume`, `synk remove <repo>` (nur abmelden, lokale Dateien bleiben).
   **Jetzt senden:** `synk pending [--json]` zeigt, was noch nicht auf dem Server ist. `synk push [<ordner oder datei>...]` sendet sofort, ohne Karenzzeit. In der GUI: Liste „wartet auf Versand“, „Jetzt senden“ für einzelne Dateien oder alle.
5. **Löschungen:** `synk deletions [--confirm | --revert]` zum Anzeigen, Bestätigen und Zurücknehmen.
6. **Konflikte:** `synk conflicts` listet offene Konfliktkopien. Erledigt ist ein Konflikt, sobald der Nutzer die Kopie löscht.
7. **Nur der Standardzweig** des Repos wird synchronisiert.
8. **Autostart:** übernimmt die GUI-App (Anmeldeobjekt unter macOS, Autostart unter Windows). Das CLI ist für Entwicklung und Profis gedacht und bekommt keinen eigenen Autostart. Wer `synk watch` ohne GUI dauerhaft betreiben will, richtet das selbst ein (launchd, Aufgabenplanung, systemd).
9. **Profile (F24):** `--profile <name>` an jedem Befehl (bzw. Umgebungsvariable `SYNK_PROFILE`). Ohne Angabe gilt das Profil `default`.

### Nicht im MVP

GUI und Symbol (F4, F17), mehrere Konten (F2), Teilmengen (F6), Schreibschutz (F15), Tags, Kapitel, Worktrees und Zeitleiste (F18, F19, F35, F36), automatische Übernahme umgeschriebener Historie (F20), DSGVO-Werkzeug (F21), Datei-Sperren (F22), Webhooks (F23), Zweige (F25), Freigaben (F26), Notizen (F27), Smartphones (F29), Office-Vergleich (F30), Linux (F32), Worktree-Sicherung (F33).

### Abnahmeszenarien

Alle Szenarien laufen automatisiert, die meisten gegen lokale Test-Repos, einige gegen eine echte GitLab-CE-Instanz.

| # | Szenario | Erwartung |
|---|---|---|
| A1 | Nutzer A legt eine Datei an | nach Karenzzeit und Abrufintervall bei Nutzer B vorhanden |
| A2 | A und B ändern verschiedene Dateien gleichzeitig | beide Änderungen bei beiden, keine Konfliktkopie |
| A3 | A und B ändern verschiedene Stellen derselben Textdatei | sauber zusammengeführt |
| A4 | A und B ändern dieselbe Stelle bzw. dieselbe Binärdatei | eine Fassung im Original, die andere als Konfliktkopie, Hinweis im Status |
| A5 | A löscht 80 Dateien und ändert 2 | die 2 Änderungen kommen bei B an, die Löschungen nicht. Nach Bestätigung auch die Löschungen |
| A6 | A verschiebt einen Ordner mit 80 Dateien | wird synchronisiert, ohne Rückfrage |
| A7 | Datei `Angebot: Müller.docx` auf dem Mac | nicht committet, Hinweis im Status |
| A8 | Karenzzeit läuft, Datei wird noch geschrieben | kein Commit eines halben Stands |
| A9 | Eingehende Änderung an einer Datei, die bei B in Office geöffnet ist | erst nach dem Schließen übernommen. Hat B gespeichert: Konfliktkopie |
| A10 | Netz weg, A arbeitet weiter, Netz wieder da | alles wird nachgeholt |
| A11 | Prozess wird mitten im Durchlauf beendet | nächster Durchlauf setzt sauber fort, nichts geht verloren |
| A12 | Nur-Lese-Repo, Nutzer ändert lokal | nichts wird gepusht, Hinweis im Status |
| A13 | Historie auf dem Server umgeschrieben | Sync hält an, Hinweis, keine lokalen Daten verloren |
| A14 | 20-MB-PDF in 10 Versionen | Datei über LFS, lokal liegt nur eine Fassung (nach dem Aufräumen). Ein neuer Klon lädt alte Fassungen erst bei Bedarf |
| A15 | Dateiname mit Umlaut, angelegt auf dem Mac | auf Windows identisch, keine Doppelung |
| A16 | A, B und C ändern dieselbe Datei gleichzeitig | Original = Fassung, die zuerst ankam. Zwei Kopien mit den Namen der anderen beiden |
| A17 | A ändert eine Datei, B löscht sie | Datei bleibt mit As Änderung erhalten. Wer zusammenführt, entscheidet: behalten oder doch löschen |
| A18 | A legt `Angebot.docx` an, B gleichzeitig `angebot.docx` | eine Datei unter dem Originalnamen, die andere als Kopie |
| A19 | Profile `peter` und `paul` auf einem Rechner, dasselbe Repo in zwei Ordnern | beide synchronisieren unabhängig. Commits tragen den jeweils richtigen Autor. Konflikte zwischen beiden verhalten sich wie zwischen zwei Rechnern |
| A20 | Ein Agent macht im Ordner einen eigenen Commit mit eigener Nachricht | der Commit kommt unverändert beim Server und bei B an, synk erzeugt keinen zusätzlichen Commit für dieselben Änderungen |
| A21 | Während eines Durchlaufs läuft ein fremder Git-Vorgang (`index.lock` vorhanden, Rebase oder Merge im Gange) | synk wartet und versucht es im nächsten Durchlauf, fremde Sperre bleibt unangetastet |
| A22 | Im Ordner wird auf einen anderen Zweig gewechselt | Sync pausiert mit Hinweis (MVP), keine Commits, nichts geht verloren |
| A23 | A und ein Agent bearbeiten gleichzeitig verschiedene Stellen derselben Markdown-Notiz | sauber zusammengeführt, keine Konfliktkopie |
| A24 | Ein Agent arbeitet in einem Worktree außerhalb des Ordners und führt seinen Zweig danach im Hauptordner zusammen | synk synchronisiert währenddessen ungestört. Das Zusammenführen kommt als normaler Commit bei allen an |
| A25 | Im synchronisierten Ordner liegt ein Unterordner mit eigenem `.git` (z. B. versehentlich angelegter Worktree) | wird nicht gesichert, Hinweis im Status |
| A26 | Neuer Nutzer: Einladung angenommen, `synk login`, im Browser bestätigt, `synk repos`, `synk add gruppe/projekt <ordner>` | ohne Access-Token eingerichtet, Rolle richtig erkannt. Nach Ablauf des Access-Tokens (2 Stunden) synchronisiert synk weiter, ohne Nachfrage |

## 7. Offene Fragen

- Welche Office-Programme auf dem Mac legen verlässlich Sperrdateien an? Das lässt sich nur durch Ausprobieren klären (siehe architektur.md, 6.3).

Erledigt: Befehlsnamen (englisch), Namensschema der Konfliktkopien (architektur.md 6.4), Commit-Nachrichten (architektur.md 6.2), LFS-Regeln (architektur.md 6.1), Prüfung der CE (3.1).
