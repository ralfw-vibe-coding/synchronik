# Synchronik – Installation

Stand: 2026-12-24

## 1. Zwei Wege

| Weg | Für wen | Stand |
|---|---|---|
| **A. Selbst bauen** aus dem Quellcode, per Skript oder mit einem KI-Assistenten | alle, jetzt | verfügbar |
| **B. Fertiges, signiertes Programm** herunterladen (später mit Installer und GUI) | Laien, Firmen-IT | später |

Für den MVP ist **Weg A** der Standard.

### Warum selbst bauen Zertifikatsprobleme vermeidet

Programme aus dem Internet bekommen von macOS (Quarantäne-Markierung) bzw. Windows („Mark of the Web“) einen Vermerk. Ist das Programm nicht signiert, blockieren Gatekeeper bzw. SmartScreen den Start oder warnen. Ein **auf dem eigenen Rechner gebautes** Programm hat diesen Vermerk nicht und startet ohne Warnung. Signaturzertifikate (Apple Developer ID, Windows Code Signing) braucht es erst für Weg B.

Einschränkungen:
- Manche Virenscanner (vor allem unter Windows) stufen unbekannte, frisch gebaute Programme gelegentlich als verdächtig ein. Dann hilft eine Ausnahme für den Installationsordner.
- In verwalteten Firmenumgebungen kann die IT das Ausführen selbst gebauter Programme verbieten. Dann ist Weg B nötig.
- Die spätere GUI wird zum Bauen mehr Werkzeug brauchen als das CLI. Für sie wird Weg B der Normalfall.

## 2. Was ein Rechner braucht

| Werkzeug | Wofür | Mindestversion | macOS | Windows |
|---|---|---|---|---|
| **Git** | Kern von Synchronik, zur Laufzeit | 2.38 | Xcode Command Line Tools (`xcode-select --install`) oder Homebrew | Git for Windows |
| **Git LFS** | große und binäre Dateien, zur Laufzeit | 3.x | installiert das Skript (`--install-prereqs`) | in Git for Windows enthalten |
| **Go** | nur zum Bauen | 1.27 | installiert das Skript (`--install-prereqs`) | installiert das Skript (`-InstallPrereqs`) |

Alles wird **ohne Admin-Rechte** im Benutzerverzeichnis installiert:

| | macOS / Linux | Windows |
|---|---|---|
| synk | `~/.local/bin/synk` | `%LOCALAPPDATA%\Programs\synk\bin\synk.exe` |
| Go (falls installiert) | `~/.local/go` | `%LOCALAPPDATA%\Programs\synk\go` |
| Git LFS (falls installiert) | `~/.local/bin/git-lfs` | – (kommt mit Git for Windows) |

Der Ort lässt sich mit der Umgebungsvariable `SYNK_PREFIX` ändern.

Die Skripte laden Go und Git LFS nur von den offiziellen Quellen (go.dev bzw. GitHub-Releases von git-lfs) und prüfen die Prüfsummen vor der Installation.

## 3. Installation auf dem Mac

1. **Git** prüfen: `git version`. Fehlt Git oder ist es älter als 2.38: `xcode-select --install` ausführen (öffnet einen Installationsdialog) oder Git über Homebrew installieren.
2. **Repository holen:**
   ```
   git clone https://github.com/ralfw-vibe-coding/synchronik.git
   cd synchronik
   ```
3. **Bauen und installieren:**
   ```
   scripts/install.sh --install-prereqs
   ```
   Das Skript prüft Git, installiert fehlendes Git LFS und Go, baut synk und ruft am Ende `synk version` auf.
4. Liegt `~/.local/bin` noch nicht im Suchpfad, nennt das Skript die Zeile, die in `~/.zshrc` gehört.

Linux funktioniert genauso (Git über den Paketmanager installieren).

## 4. Installation unter Windows

1. **Git for Windows** installieren, falls nicht vorhanden. Es enthält Git LFS. Ohne Admin-Rechte z. B.:
   ```
   winget install --id Git.Git -e --scope user
   ```
   oder den Installer von git-scm.com mit „Nur für mich installieren“.
2. **Repository holen** (in PowerShell):
   ```
   git clone https://github.com/ralfw-vibe-coding/synchronik.git
   cd synchronik
   ```
3. **Bauen und installieren:**
   ```
   powershell -ExecutionPolicy Bypass -File scripts\install.ps1 -InstallPrereqs
   ```
   Das Skript prüft Git und Git LFS, installiert fehlendes Go, baut synk, ruft `synk version` auf und trägt den Installationsordner in den Benutzer-Suchpfad ein. Danach ein neues Terminal öffnen.

> Hinweis: `install.ps1` ist geschrieben, aber noch nicht auf einem Windows-Rechner getestet (folgt mit dem Windows-Schritt des MVP).

## 5. Installation mit einem KI-Assistenten

Der einfachste Weg für alle, die einen KI-Assistenten mit Terminalzugriff nutzen (z. B. Claude Code):

> *„Klone https://github.com/ralfw-vibe-coding/synchronik und baue und installiere synk lokal.“*

Der Assistent findet im README den Verweis auf die Skripte und diese Anleitung und führt sie aus. Rückfragen kommen nur, wenn etwas fehlt, das das Skript nicht selbst installieren kann (Git).

**Hinweise für KI-Assistenten** (stehen auch im README):
- Auf macOS/Linux `scripts/install.sh --install-prereqs` ausführen, unter Windows `scripts\install.ps1 -InstallPrereqs`.
- Fehlt Git oder ist es zu alt, den Nutzer bitten, es zu installieren (siehe Abschnitt 3 bzw. 4), nicht selbst Admin-Installationen versuchen.
- Erfolg prüfen mit `synk version`: Ausgabe muss `git … (ok)` enthalten.
- Bei einem Hinweis zum Suchpfad die genannte Zeile dem Nutzer vorschlagen, nicht ungefragt Shell-Profile ändern.

## 6. Prüfen

```
synk version
```

Erwartete Ausgabe (Versionsnummern variieren):

```
synk v0.1.0
git 2.47.1 (ok)
```

## 7. Aktualisieren

Im Repository-Ordner:

```
git pull
scripts/install.sh            # bzw. scripts\install.ps1
```

Go und Git LFS sind dann schon vorhanden, das Skript baut nur synk neu.

## 8. Entfernen

- synk: die Datei `synk` bzw. `synk.exe` im Installationsordner löschen.
- Go und Git LFS, falls vom Skript installiert: die Ordner bzw. Dateien aus Abschnitt 2 löschen.
- Synchronisierte Ordner bleiben unangetastet, sie sind gewöhnliche Git-Repositories.
