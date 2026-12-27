# Synchronik – Installation und Einrichtung

Stand: 2026-12-27

Diese Anleitung führt vom leeren GitLab bis zum ersten synchronen Ordner. Sie hat zwei Teile:

| Teil | Wer | Wie oft | Dauer |
|---|---|---|---|
| **A. GitLab einrichten** | eine Person, die GitLab verwaltet („Admin“) | einmal pro Organisation | ca. 15 Minuten |
| **B. Synchronik auf einen Rechner bringen** | jede Person | einmal pro Rechner | ca. 10 Minuten |

Danach meldet sich jede Person in der App an, wählt ihre Ordner, fertig.

Synchronik ist Open Source und wird **nicht** über einen App Store oder mit bezahltem Apple-Entwicklerkonto verteilt. Das Programm wird aus dem Quellcode gebaut: am besten auf dem eigenen Rechner (dann gibt es keine Warnung beim Start), oder einmal von jemandem, der es an andere weitergibt (dann muss man beim ersten Start einmal „Trotzdem öffnen“ bestätigen). Beides ist unten Schritt für Schritt beschrieben.

---

## Teil A: GitLab einrichten (Admin, einmalig)

Ein Synchronik-**Ordner** ist in GitLab ein **Projekt** (Repository). Mehrere Ordner einer Organisation liegen in einer **Gruppe**. Wer welchen Ordner sehen oder bearbeiten darf, regelt die **Rolle** in GitLab.

### A1. GitLab wählen

- **gitlab.com:** sofort nutzbar, kostenlos für bis zu 5 Personen pro Gruppe. Gut zum Ausprobieren und für kleine Teams. Ab der 6. Person kostet gitlab.com pro Person, dann lohnt sich ein eigener Server.
- **Eigener GitLab-Server** (GitLab Community Edition, kostenlos): beliebig viele Personen, Kosten nur für den Server. Mindestversion **GitLab 17.9** (Anmeldung per Gerätecode).

Die Schritte sind auf beiden gleich, nur die Adresse unterscheidet sich (`https://gitlab.com` bzw. die eigene).

### A2. Gruppe anlegen

1. In GitLab oben links **„+“ → „Neue Gruppe“ → „Gruppe erstellen“**.
2. Name, z. B. „Beispiel GmbH“. Sichtbarkeit: **Privat**.

### A3. Schreibrecht auf den Hauptzweig für alle Bearbeitenden

GitLab schützt den Hauptzweig eines Projekts so, dass standardmäßig nur **Maintainer** dorthin schreiben dürfen. Synchronik-Nutzer haben die Rolle **Developer**, sie brauchen das Schreibrecht. Einmal für die ganze Gruppe einstellen, dann gilt es für alle neuen Projekte:

1. Gruppe öffnen → **Einstellungen → Repository → „Standard-Branch“ bzw. „Default branch protection“**.
2. Einstellen: **„Developer und Maintainer dürfen pushen“**, **Force-Push nicht erlaubt**. (In der englischen Oberfläche „Partially protected“ bzw. *Allowed to push: Developers + Maintainers*, *Allowed to force push: off*.)
3. Speichern.

Für ein Projekt, das schon vorher existierte: im Projekt **Einstellungen → Repository → Geschützte Branches**, beim Zweig `main` „Erlaubt zu pushen und zu mergen“ auf **Developer + Maintainer**, „Force-Push erlauben“ **aus**.

Fehlt diese Einstellung, meldet Synchronik bei Bearbeitenden „Senden abgelehnt“ (`push_denied`).

### A4. Ordner (Projekte) anlegen

1. In der Gruppe **„Neues Projekt“ → „Leeres Projekt erstellen“**.
2. Name = Name des Ordners, z. B. „Angebote“ oder „Buchhaltung“. Sichtbarkeit **Privat**. Das Häkchen „Repository mit README initialisieren“ ist egal.
3. Für jeden weiteren Ordner wiederholen.

Synchronik richtet beim ersten Einrichten selbst ein, was es braucht (Regeln für große Dateien, `.gitattributes`). Git LFS ist auf gitlab.com und in GitLab CE standardmäßig an.

### A5. Personen einladen

1. Gruppe (für alle Ordner) oder einzelnes Projekt öffnen → **„Verwalten“ → „Mitglieder“ → „Mitglieder einladen“**.
2. Rolle wählen:

| Rolle | In Synchronik |
|---|---|
| **Reporter** | **nur lesen**: Dateien kommen an, eigene Änderungen werden nicht gesendet |
| **Developer** | **bearbeiten**: lesen und schreiben (der Normalfall) |
| **Maintainer / Owner** | bearbeiten und verwalten |

Wer noch kein GitLab-Konto hat, bekommt per Mail eine Einladung und legt eines an.

### A6. Anmeldung für Synchronik erlauben (OAuth-Anwendung)

Damit sich niemand mit Passwörtern oder Zugangstoken herumschlagen muss, meldet Synchronik sich im Browser bei GitLab an (wie „Mit Google anmelden“). Dafür braucht GitLab einmal eine **Anwendung „Synchronik“**. Jede Organisation legt ihre eigene an; im Quellcode von Synchronik steht bewusst keine.

1. Wo:
   - **gitlab.com:** in der Gruppe **Einstellungen → Anwendungen**.
   - **Eigener Server:** **Admin-Bereich → Anwendungen** (gilt dann für alle Gruppen).
2. **„Neue Anwendung hinzufügen“**:
   - **Name:** `Synchronik`
   - **Redirect-URI:** `http://localhost/` (Pflichtfeld, wird für die Anmeldung per Gerätecode nicht benutzt)
   - **Vertraulich:** **aus** (Haken entfernen). Synchronik ist ein Programm auf dem Rechner und kann kein Geheimnis verwahren.
   - **Device authorization grant / Gerätecode:** **an**. Diese Option ist bei neuen Anwendungen aus; ohne sie antwortet GitLab bei der Anmeldung mit „access_denied“.
   - **Scopes:** `read_api`, `read_repository`, `write_repository`
3. Speichern. GitLab zeigt eine **Application ID** (lange Zeichenfolge) und ein Secret. Synchronik braucht **nur die Application ID**; das Secret nicht weitergeben und nirgends eintragen.

### A7. An alle weitergeben

Jede Person braucht zwei Angaben, z. B. per Mail:

- **GitLab-Adresse:** `https://gitlab.com` bzw. die des eigenen Servers
- **Application ID** aus A6 (ist kein Geheimnis; sie sagt nur, welche Anwendung um Erlaubnis fragt)

und den Hinweis auf Teil B. (Später soll ein Einladungslink beides in die App bringen.)

---

## Teil B: Synchronik auf einen Rechner bringen (jede Person)

### B1. Welcher Weg?

| Weg | Wann | Warnung beim ersten Start? |
|---|---|---|
| **B2. Selbst bauen (Mac)** | Standard. Geht ohne Vorkenntnisse in 3 Befehlen, oder ein KI-Assistent erledigt es (B4) | nein |
| **B3. Fertige App bekommen (Mac)** | wenn jemand (IT, Kollegin) die App gebaut hat und weitergibt | einmal „Trotzdem öffnen“ |
| **B5. Windows** | bisher nur das Kommandozeilenprogramm `synk`; die App für Windows folgt | – |

**Warum selbst bauen keine Warnung auslöst:** macOS markiert Programme, die aus dem Internet, per Mail oder AirDrop kommen („Quarantäne“), und lässt sie nur starten, wenn sie von einem bei Apple bezahlten Entwicklerkonto signiert und geprüft sind. Ein **auf dem eigenen Rechner gebautes** Programm hat diese Markierung nicht und startet ohne Rückfrage. Das ist kein Trick, sondern genau der Weg, den macOS für selbst gebaute Software vorsieht.

### B2. Selbst bauen (Mac)

Alles landet im eigenen Benutzerordner, **Admin-Rechte sind nicht nötig**.

1. Das Programm **Terminal** öffnen (Finder → Programme → Dienstprogramme → Terminal, oder ⌘-Leertaste und „Terminal“ tippen).
2. Einmalig die **Entwicklerwerkzeuge von Apple** installieren (enthalten Git und den Compiler):
   ```
   xcode-select --install
   ```
   Es öffnet sich ein Fenster → „Installieren“ → warten (einige Minuten). Meldet der Befehl, die Werkzeuge seien schon installiert: weiter.
3. Synchronik holen und bauen:
   ```
   git clone https://github.com/ralfw-vibe-coding/synchronik.git ~/synchronik
   ~/synchronik/scripts/install.sh --install-prereqs --app
   ```
   Das Skript lädt fehlende Werkzeuge (Go, Git LFS) von den offiziellen Quellen, prüft deren Prüfsummen, baut alles und legt **Synchronik** unter **Programme im Benutzerordner** (`~/Applications`) ab. Das dauert beim ersten Mal ein paar Minuten.
4. Synchronik starten: im Finder **Gehe zu → Benutzerordner → Programme → Synchronik** (oder ⌘-Leertaste, „Synchronik“). Am besten ins Dock ziehen.

Weiter mit **B6. Erster Start**.

### B3. Fertige App bekommen (Mac)

**Wer weitergibt** (baut wie in B2, dann):
```
cd ~/Applications
ditto -c -k --keepParent Synchronik.app ~/Desktop/Synchronik.zip
```
`Synchronik.zip` per Mail, Netzlaufwerk oder Stick weitergeben. Die App enthält alles außer Git; sie läuft auf Macs mit derselben Prozessorart wie der, auf dem sie gebaut wurde (Apple-Chip oder Intel). Alle Macs seit Ende 2020 haben einen Apple-Chip.

**Wer bekommt:**
1. `Synchronik.zip` doppelklicken, **Synchronik** in den Ordner **Programme** ziehen (nicht aus „Downloads“ heraus starten).
2. Synchronik doppelklicken. macOS meldet, dass es die App nicht überprüfen kann → **„Fertig“** bzw. **„Abbrechen“** klicken (nicht „In den Papierkorb“).
3. **Systemeinstellungen → Datenschutz & Sicherheit**, ganz nach unten scrollen: dort steht „Synchronik wurde blockiert …“ → **„Trotzdem öffnen“** → mit Passwort oder Touch ID bestätigen.
4. Ab jetzt startet Synchronik normal. Das ist **einmal pro neuer Version** nötig.
5. Fehlt Git auf dem Rechner, bietet macOS beim ersten Anmelden in Synchronik an, die Entwicklerwerkzeuge zu installieren → „Installieren“.

Für Kundige statt 2 und 3 im Terminal: `xattr -dr com.apple.quarantine /Applications/Synchronik.app`

### B4. Mit einem KI-Assistenten

Wer einen KI-Assistenten mit Terminalzugriff nutzt (z. B. Claude Code), kann ihm B2 überlassen:

> *„Klone https://github.com/ralfw-vibe-coding/synchronik nach ~/synchronik und installiere synk und die Synchronik-App mit scripts/install.sh --install-prereqs --app.“*

Hinweise für den Assistenten stehen im README: Fehlen die Apple-Entwicklerwerkzeuge, bittet er darum, `xcode-select --install` auszuführen, statt selbst Admin-Installationen zu versuchen. Shell-Profile ändert er nicht ungefragt.

### B5. Windows

Die App gibt es für Windows noch nicht (folgt). Das Kommandozeilenprogramm `synk` lässt sich schon bauen:

1. **Git for Windows** installieren (enthält Git LFS), ohne Admin-Rechte z. B. in PowerShell:
   ```
   winget install --id Git.Git -e --scope user
   ```
2. In PowerShell:
   ```
   git clone https://github.com/ralfw-vibe-coding/synchronik.git $HOME\synchronik
   powershell -ExecutionPolicy Bypass -File $HOME\synchronik\scripts\install.ps1 -InstallPrereqs
   ```
3. Neues Terminal öffnen, weiter mit **B7** (Kommandozeile).

> `install.ps1` ist noch nicht auf einem Windows-Rechner getestet.

### B6. Erster Start (App)

1. **Anmelden:** GitLab-Adresse und Application ID aus A7 eintragen → „Anmelden“. Der Browser öffnet GitLab mit einem eingetragenen Code → **„Erlauben“** klicken. Synchronik sieht nie ein Passwort; die Anmeldung liegt im Schlüsselbund und erneuert sich selbst.
2. **Ordner wählen:** Synchronik zeigt alle GitLab-Projekte, in denen man Mitglied ist, mit „Bearbeiten“ oder „Nur lesen“. Ankreuzen, Ablageort prüfen (Standard: `Synchronik` im Benutzerordner) → **„Einrichten“**.
3. Fertig. Die Ordner erscheinen im Finder unter dem Ablageort und synchronisieren ab jetzt von selbst. Synchronik zeigt sich im Dock und in der Menüleiste. Damit es nach einem Neustart von selbst weiterläuft: Einstellungen → „Mit dem Rechner starten“ einschalten (standardmäßig aus).

**Mehrere Personen an einem Rechner zum Testen:** Beim Anmelden für jede weitere Person ein **privates Browserfenster** nehmen. Sonst ist der Browser noch als die vorige Person bei GitLab angemeldet und erlaubt den Zugriff in deren Namen.

### B7. Kommandozeile (für Profis und KI-Agenten)

```
synk login --client-id <Application ID> https://gitlab.com
synk repos                                  # Projekte, in denen ich Mitglied bin
synk add beispiel-gmbh/angebote ~/Synchronik/Angebote
synk watch                                  # synchronisiert dauerhaft
```

`synk help` zeigt alle Befehle (Status, Senden, Konflikte, Versionen, Einstellungen …). Wie KI-Agenten mit Synchronik-Ordnern arbeiten: [ki-arbeit.md](ki-arbeit.md).

---

## Teil C: Pflege

### C1. Aktualisieren

```
cd ~/synchronik
git pull
scripts/install.sh --app
```
Läuft Synchronik gerade, beendet das Skript es und startet die neue Version.

### C2. Prüfen

```
synk version
```
muss `git … (ok)` zeigen. Liegt `~/.local/bin` noch nicht im Suchpfad des Terminals, nennt das Installationsskript die Zeile für `~/.zshrc`. Für die App ist das nicht nötig.

### C3. Entfernen

- App: `~/Applications/Synchronik.app` in den Papierkorb. Den Autostart vorher in den Einstellungen ausschalten (oder `~/Library/LaunchAgents/org.synchronik.app.plist` löschen).
- Kommandozeile: `~/.local/bin/synk`. Go (`~/.local/go`) und Git LFS (`~/.local/bin/git-lfs`), falls vom Skript installiert.
- Die synchronisierten Ordner bleiben unangetastet. Es sind gewöhnliche Git-Repositories; alles liegt außerdem auf GitLab.

### C4. Wenn etwas nicht klappt

| Meldung | Ursache | Abhilfe |
|---|---|---|
| „Synchronik kann nicht geöffnet werden“ / „nicht überprüft“ | App wurde weitergegeben (Quarantäne) | B3, Schritt 3 |
| Anmeldung: „access_denied“ | Option „Device authorization grant“ der Anwendung aus | A6: einschalten |
| Anmeldung: „invalid_client“ | Anwendung ist „vertraulich“ oder ID falsch | A6: „Vertraulich“ aus, ID prüfen |
| „Senden abgelehnt“ (`push_denied`) | Hauptzweig nur für Maintainer beschreibbar, oder Rolle Reporter | A3 bzw. A5 |
| „git-lfs fehlt“ | Git LFS nicht installiert | Selbst gebaut: `scripts/install.sh --install-prereqs --app` erneut. Weitergegebene App: neu bauen lassen (sie bringt Git LFS mit) |
| Skript: „needs the Xcode Command Line Tools“ | Apple-Entwicklerwerkzeuge fehlen | `xcode-select --install`, dann erneut |
| Skript: „git is too old“ | Git älter als 2.38 | Entwicklerwerkzeuge aktualisieren (Softwareupdate) oder Git über Homebrew |
| Virenscanner meldet die frisch gebaute App | unbekanntes, unsigniertes Programm | Ausnahme für `~/Applications/Synchronik.app` |

## Anhang: Was ein Rechner braucht

| Werkzeug | Wofür | Mindestversion | macOS | Windows |
|---|---|---|---|---|
| **Git** | Kern von Synchronik, zur Laufzeit | 2.38 | Apple-Entwicklerwerkzeuge (`xcode-select --install`) | Git for Windows |
| **Git LFS** | große und binäre Dateien, zur Laufzeit | 3.x | installiert das Skript; steckt außerdem in der App | in Git for Windows enthalten |
| **Go** | nur zum Bauen | 1.27 | installiert das Skript (`--install-prereqs`) | installiert das Skript (`-InstallPrereqs`) |
| **Apple-Entwicklerwerkzeuge** | nur zum Bauen der App (Compiler) | – | `xcode-select --install` | – |

Ohne Admin-Rechte, alles im Benutzerordner:

| | macOS / Linux | Windows |
|---|---|---|
| App | `~/Applications/Synchronik.app` | (folgt) |
| synk | `~/.local/bin/synk` | `%LOCALAPPDATA%\Programs\synk\bin\synk.exe` |
| Go (falls installiert) | `~/.local/go` | `%LOCALAPPDATA%\Programs\synk\go` |
| Git LFS (falls installiert) | `~/.local/bin/git-lfs` | – (kommt mit Git for Windows) |

Der Ort für synk lässt sich mit `SYNK_PREFIX` ändern. Die Skripte laden Go und Git LFS nur von den offiziellen Quellen (go.dev bzw. GitHub-Releases von git-lfs) und prüfen die Prüfsummen.
