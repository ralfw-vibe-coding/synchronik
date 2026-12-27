# Synchronik – Architekturleitlinien

Stand: 2026-12-24. Anforderungen: [spezifikation.md](spezifikation.md).

## 1. Grundaufbau

```
┌───────────────────────┐
│ Synchronik GUI        │  Menüleiste/Taskleiste, Assistenten, Zeitleiste (später)
└──────────┬────────────┘
           │ ruft synk auf, liest JSON (status --json, pending --json, repos --json, …)
┌──────────▼────────────┐        ┌──────────────────────┐
│ synk (CLI, Go)        │───────►│ Schlüsselbund des OS │  Tokens, pro Profil
│ die gesamte Logik     │        └──────────────────────┘
└───┬──────────────┬────┘
    │ startet      │ HTTPS: GitLab-API
    │ Prozesse     │ (Anmeldung, Repo-Liste, Rollen)
┌───▼──────────┐   │
│ git, git-lfs │   │
└───┬──────────┘   │
    │ HTTPS: Daten; die Zugangsdaten holt git über „synk credential“
┌───▼──────────────▼────┐
│ GitLab (Server)       │
└───────────────────────┘
```

Die GUI kennt weder git noch die GitLab-API und sieht nie ein Token. Auch die Anmeldung steckt in synk: `synk login` startet die OAuth-Anmeldung und öffnet den Browser, die GUI zeigt nur an, dass im Browser bestätigt werden muss.

**L1 – Die Engine ist das Produkt.** Die gesamte Logik steckt im CLI `synk`. Die GUI zeigt nur an und löst Befehle aus. Alles, was die GUI kann, geht auch per Kommandozeile.

**L2 – Echtes Git als Prozess.** Git und Git LFS werden als externe Programme aufgerufen. Keine Git-Bibliothek (go-git, libgit2) für schreibende Operationen, weil partieller Clone, Sparse Checkout, LFS und `merge-tree` dort fehlen oder unvollständig sind. Mindestversion: **Git 2.38** (`merge-tree --write-tree`). Alle Git-Aufrufe laufen über ein einziges Paket (`internal/git`).

## 2. Der Sync-Durchlauf

**L3 – Ein Durchlauf ist die Einheit.** `synk sync` führt pro Repo genau einen Durchlauf aus und beendet sich. `synk watch` ist nur eine Schleife, die denselben Durchlauf auslöst, durch Dateiereignisse und das Abrufintervall.

**Umsetzung von `watch`** (MVP-Schritt 8):
- **Abrufintervall pro Repo:** alle `synk.interval` (Standard 1 Minute, mindestens 5 Sekunden). Eine Abfrage beim Server kostet nur ein `ls-remote` (N5).
- **Früher, wenn lokale Änderungen ruhig geworden sind:** Die Meldung `waiting_for_quiet_time` trägt den Zeitpunkt (`until`), ab dem die wartenden Änderungen committet werden dürfen. `watch` kommt genau dann wieder (`plan.NextPass`). Läuft gerade ein fremder Git-Vorgang (`busy`), versucht es `watch` nach 10 Sekunden erneut.
- **Noch keine Dateiüberwachung (Entscheidung):** Wegen der Karenzzeit muss eine lokale Änderung ohnehin mindestens 2 Minuten warten. Ein Durchlauf pro Minute reicht also: Eine Änderung geht 2 bis 3 Minuten nach dem letzten Speichern hinaus. `fsnotify` nutzt unter macOS kqueue und braucht einen offenen Dateihandle pro Datei, das passt nicht zu großen Ablagen. FSEvents bräuchte cgo. Später denkbar: Gits eingebauter Dateimonitor (`core.fsmonitor`, nutzt FSEvents bzw. ReadDirectoryChangesW) oder die Dateiüberwachung der GUI. Damit entfällt die Abhängigkeit `fsnotify` vorerst.
- **Ein `watch` pro Profil:** Sperre `watch/lock` im Profilordner. `synk status` zeigt daran, ob `watch` läuft. `watch` liest die Liste der Ordner höchstens alle 15 Sekunden neu, so wirken `add`, `remove` und `resume` ohne Neustart.
- **Beenden:** Strg-C oder SIGTERM. Ein laufender Durchlauf wird noch zu Ende geführt (N4).
- **Ausgabe:** eine Zeile pro Ordner, wenn sich dessen Ergebnis ändert (Status, Stand, Meldungen).

**Begriffe:** **Karenzzeit** (`synk.quietTime`, Standard 2 Minuten) ist die Wartezeit pro Datei ab ihrer letzten Änderung, bevor sie hinausgeht. Jede neue Änderung startet sie neu. Sie schützt vor halb geschriebenen Dateien und vor sehr vielen kleinen Commits. **Abrufintervall** (`synk.interval`, Standard 1 Minute) ist der Abstand, in dem synk beim Server nach Neuem fragt. So kommen Änderungen anderer an. Hinaus geht eine Änderung nach ihrer Karenzzeit, beim Empfänger kommt sie spätestens ein Abrufintervall später an. Das Abrufintervall wird erst mit Echtzeit-Benachrichtigung (F23) überflüssig.

**Jetzt senden** (MVP-Schritt 8b): `synk pending [--json]` zeigt, was noch nicht auf dem Server ist. `waiting` heißt „wartet auf die Karenzzeit“, mit Zeitpunkt. `ready` geht mit dem nächsten Durchlauf hinaus. `unpushed` ist committet, aber nicht gepusht, z. B. offline. `held` ist eine zurückgehaltene Löschung. `blocked` ist ein ungültiger Name oder eine zu große Datei. `synk push [<ordner oder datei>...]` führt einen Durchlauf aus, in dem die genannten Dateien und Ordner (ohne Angabe: alle) die Karenzzeit überspringen (`Engine.Push`). Geschützt bleibt, was gerade noch geschrieben wird, und zurückgehaltene Massenlöschungen brauchen weiter `synk deletions --confirm`. Die GUI zeigt daraus eine Liste „wartet auf Versand“ mit „Jetzt senden“ für einzelne Dateien oder alle.

**Aktivität:** `synk log [--json] [--limit <n>] [--since <datum>] [<ordner>...]` zeigt, wer wann welche Dateien geändert hat, neueste zuerst, über alle Ordner des Profils (Standard: die letzten 200 Einträge). Ein Eintrag pro Commit des Sync-Zweigs mit Autor, Zeit, Art (`Synk-Kind`, leer bei Commits anderer Werkzeuge, dann mit deren Betreffzeile), geänderten Dateien (`added`, `modified`, `deleted`, `renamed`; höchstens 200 pro Eintrag, `files_total` zählt alle) und `pushed` (false: liegt erst auf diesem Rechner).
- Gewöhnliche Merges fehlen, ihre Änderungen haben eigene Einträge. Merges mit Konfliktkopien (`Synk-Kind: conflict`) stehen drin. Die Reihenfolge ist die von `git log` (ein Merge vor seinen Eltern, auch in derselben Sekunde). Weil gewöhnliche Merges danach wegfallen, holt synk bei Bedarf mehr Commits, bis das Limit gefüllt ist.
- Umbenennungen erkennt synk nur bei unverändertem Inhalt (`-M100%`). Ähnliche Dateien zu finden bräuchte alte Dateiinhalte, die ein partieller Klon erst vom Server laden müsste. So geht die Aktivität auch offline.
- Das Zerlegen der `git log`-Ausgabe ist eine reine Funktion (`plan.ParseActivity`), Git ruft `Engine.Log` auf.
- Die GUI zeigt daraus die Seite „Aktivität“ (nach Tagen gruppiert, Filter nach Ordner und Person, Suche nach Datei und Person), die letzten Änderungen auf der Ordnerseite und die letzten drei Einträge im Menüleisten-Fenster. Sie lädt neu, wenn sich der Stand (`head`) eines Ordners ändert.

**Vorgemerkte Umbenennungen anderer Werkzeuge:** Hat ein Werkzeug eine Datei mit `git mv` umbenannt und die Umbenennung nur im Index vorgemerkt, steht der alte Name weder im Ordner noch im Index. `git add` mit diesem Namen schlägt fehl. synk merkt Dateien, die es nicht mehr gibt, deshalb mit `git rm --cached --ignore-unmatch` als gelöscht vor und nur vorhandene mit `git add`.

**L4 – Kein Gedächtnis im Arbeitsspeicher.** Ein Durchlauf leitet alles aus dem Zustand auf der Platte ab: Git-Repo, Arbeitsordner, Änderungszeiten der Dateien und eine kleine Statusdatei (`.git/synk/status.json`). Daraus folgt:
- Ein Abbruch an jeder Stelle ist harmlos. Der nächste Durchlauf erkennt und setzt fort.
- Die Karenzzeit braucht keinen Timer: Ein Commit erfolgt erst, wenn die jüngste Änderungszeit der geänderten Dateien älter ist als die Karenzzeit.

**L5 – Idempotent.** Zwei Durchläufe hintereinander ohne äußere Änderung bewirken beim zweiten nichts.

**L6 – Ein Durchlauf pro Repo gleichzeitig.** Gesichert über eine Sperrdatei (`.git/synk/lock`) mit Erkennung veralteter Sperren.

**L9 – Synk ist nicht allein im Repo.** KI-Agenten, Obsidian Git oder Entwickler dürfen im selben Ordner mit Git arbeiten. Daraus folgt:
- **Fremde Commits sind gültige Arbeit.** Lokale Commits, die nicht von synk stammen, werden unverändert gepusht und beim Zusammenführen wie eigene behandelt. synk schreibt nie fremde Commits um (kein Rebase, kein Squash).
- **Fremde Vorgänge abwarten.** Gibt es `.git/index.lock` oder läuft ein Merge, Rebase, Cherry-Pick oder Revert, beendet synk den Durchlauf ohne Änderung und versucht es später. Fremde Sperren werden nie gelöscht. Eine Ausnahme sind veraltete Sperren, die nachweislich keinem laufenden Prozess gehören. Sie werden nur gemeldet. Taucht `index.lock` erst **während** eines Durchlaufs auf (ein Editor oder Git-Programm fragt kurz den Status ab), wartet jeder Git-Aufruf bis zu 3 Sekunden darauf. Bleibt die Sperre, endet der Durchlauf wie oben mit `foreign_git_operation` (Status `busy`), nicht mit einem Fehler. synk selbst nimmt in lesenden Befehlen keine Sperre: `synk pending` ruft `git --no-optional-locks status` auf, weil die GUI es alle paar Sekunden abfragt, während `synk watch` arbeitet.
- **Zweig respektieren.** synk wechselt nie selbst den Zweig. Es synchronisiert den aktiven Zweig. Im MVP heißt das: Ist nicht der Standardzweig aktiv, pausiert der Sync mit Hinweis. Ab F25 wird jeder aktive Zweig synchronisiert, für den es einen Zweig auf dem Server gibt.
- **Worktrees** (`git worktree`) sind der empfohlene Weg für Agenten, parallel zu arbeiten (siehe [ki-arbeit.md](ki-arbeit.md)). Sie teilen sich das Git-Verzeichnis mit dem Ordner, haben aber eigenen Arbeitsordner, eigenen Index und eigenen Zweig. synk verwaltet sie nicht, ihre Zweige erreichen den Server über den Agenten selbst (später optional über F33). Fehlende Inhalte (partieller Clone, LFS) laden Worktrees bei Bedarf nach, über den Credential-Helper von synk.
- **Verschachtelte Repos und Worktrees werden nie gesichert.** Jeder Unterordner mit eigenem `.git` (Verzeichnis oder Datei) wird übersprungen und gemeldet. Worktrees gehören außerhalb des synchronisierten Ordners.
- **Karenzzeit gilt auch für fremde Änderungen:** Was ein Agent schreibt, aber nicht selbst committet, sichert synk nach der Karenzzeit wie Änderungen eines Menschen.
- **Erkennbar:** Commits von synk tragen den Trailer `Synk-Kind`. So unterscheiden Zeitleiste und Auswertungen zwischen automatischen Sicherungen und bewussten Commits.

**Ablauf:**
1. sperren
2. Vorbedingungen prüfen (Ordner da, nicht pausiert, kein unterbrochener Git-Vorgang)
3. lokale Änderungen ermitteln und filtern (Ausschlüsse, Karenzzeit, offene Dateien, Namen, Größe, Massenlöschung)
4. Änderungen committen. Löschungen in einem eigenen Commit, damit sie getrennt zurückgehalten werden können
5. Stand auf dem Server per `ls-remote` prüfen, nur bei Änderung `fetch`
6. probeweise zusammenführen (`merge-tree --write-tree`). Sauber: übernehmen. Konflikt: Konfliktkopien anlegen, dann übernehmen
7. Arbeitsordner aktualisieren, dabei offene Dateien zurückstellen
8. pushen. Bei Ablehnung zurück zu 5 (höchstens 3-mal)
9. Status schreiben, entsperren

**Umsetzungsdetails** (festgelegt in MVP-Schritt 3):
- **Sperre:** `.git/synk/lock` wird exklusiv angelegt und enthält PID, Rechnername und Zeit. Veraltet ist sie nur, wenn sie vom selben Rechner stammt und der Prozess nicht mehr läuft. Eine Sperre eines anderen Rechners (z. B. Ordner auf einem Netzlaufwerk) gilt nie als veraltet. Ist der Ordner gesperrt, endet der Durchlauf mit `busy`, ohne die Statusdatei zu überschreiben.
- **Statusdatei:** `.git/synk/status.json` mit Status, Zeit, Commit und Meldungen (stabile Codes plus Pfad und Detail). Sie wird atomar geschrieben (temporäre Datei, dann umbenennen).
- **Fetch in privaten Ref:** synk holt nach `refs/synk/incoming/<zweig>`, mit `--refmap=` (leer). Ohne die leere Refmap aktualisiert Git zusätzlich `refs/remotes/origin/<zweig>`. Damit wäre bei umgeschriebener Historie der zuletzt bekannte Stand überschrieben und der Halt nach I6 im nächsten Durchlauf verschwunden (gefunden durch TestA13). `refs/remotes/origin/<zweig>` rückt synk erst vor, nachdem geprüft ist, dass der neue Stand ein Nachfolger ist.
- **Zusammenführen** ohne Arbeitsordner über `merge-tree --write-tree`, dann `commit-tree` mit beiden Eltern und `merge --ff-only` darauf. Der Arbeitsordner wird nur per Fast-Forward aktualisiert. Git bricht dabei ab, statt nicht gesicherte Dateien zu überschreiben (I2).
- **Commits von synk** laufen mit `--no-verify`. Hooks anderer Werkzeuge im Repo sollen die automatische Sicherung nicht blockieren.
- **Zurückgehaltene Dateien** (Namensprobleme) werden nicht gestaged. Alles andere wird trotzdem synchronisiert. Der Durchlauf endet dann mit `problem` und nennt die Dateien.
- **Pausieren** über `synk.paused=true` in der lokalen Git-Konfiguration.
- **Ordner prüfen** (MVP-Schritt 5): Vor jedem Durchlauf muss der Ordner existieren und selbst die Wurzel seines Repos sein (`rev-parse --show-toplevel`). Fehlt der Ordner, pausiert der Sync (`folder_missing`, I5). Fehlt nur sein `.git`, würde Git sonst ein umgebendes Repo finden, und synk würde dort committen. Dann endet der Durchlauf mit `not_a_synk_folder`.
- **Löschungen** (MVP-Schritt 5, F13): Nach dem Stagen liefert `diff --cached -M`, was wirklich gelöscht ist (`D`). Verschiebungen erscheinen als `R` und zählen nicht (A6). Damit das klappt, müssen die neue Datei und die Löschung im selben Durchlauf gestagt werden. Die Karenzzeit prüft beide aber getrennt (Datei: eigene Änderungszeit, Löschung: Änderungszeit des Elternordners). Deshalb paart synk vor dem Stagen neue und gelöschte Dateien mit gleichem Inhalt (`plan.PairMoves`: Blob-ID aus dem Index gegen `hash-object` der neuen Datei, eins zu eins). Ist die neue Datei bereit, geht ihre Löschung mit. Wartet die neue Datei noch, wartet auch die Löschung (`plan.ApplyMoves`). So wird ein Verschieben ein einziger Commit mit Umbenennungen und nie erst „hinzugefügt“, später „gelöscht“. Echte Löschungen werden wieder aus dem Index genommen. Alle übrigen Änderungen gehen in den ersten Commit, die Löschungen in einen eigenen (`Synk-Kind: deletions`). Ab der Schwelle (`synk.deleteThreshold` in der lokalen Git-Konfiguration, Standard 50, `0` = nie zurückhalten) bleibt dieser zweite Commit aus. Status `problem`, Meldung `deletions_held` mit der Anzahl. Zurückgehaltene Löschungen brauchen kein Gedächtnis (L4): Es sind die Dateien, die im letzten Commit stehen, im Ordner aber fehlen (`ls-files --deleted`). `synk deletions --confirm` committet sie, `--revert` stellt sie aus dem letzten Commit wieder her. Dabei werden nur fehlende Dateien geschrieben (I2).

## 3. Sicherheitsinvarianten

Diese Regeln gelten ausnahmslos. Jede ist durch Tests abgesichert.

- **I1** Nie `push --force`, auch nicht `--force-with-lease`.
- **I2** Nie eine nicht committete lokale Änderung überschreiben. Erst committen, dann zusammenführen.
- **I3** Nie `reset --hard`, `checkout -f` oder `clean` auf Dateien, deren Inhalt nicht in einem Commit gesichert ist.
- **I4** Konflikte erzeugen immer eine Konfliktkopie. Keine Konfliktmarker in Nutzerdateien.
- **I5** Löschungen ab der Schwelle werden zurückgehalten. Ein verschwundener Repo-Ordner pausiert den Sync.
- **I6** Ist der Stand auf dem Server kein Nachfolger des lokal bekannten Stands (umgeschriebene Historie), hält der Sync an.
- **I7** Unklarer Zustand bedeutet anhalten und melden, nicht raten.

## 4. Logik und Operationen trennen

**L7 – Entscheidungen sind reine Funktionen.** Was committet, zurückgehalten, als Konflikt behandelt oder gemeldet wird, entscheiden Funktionen ohne Ein- und Ausgabe. Sie erhalten Daten (z. B. eine Liste geänderter Dateien mit Größe, Zeit und Name) und liefern Daten (einen Plan). Diese Funktionen sind der Großteil der Logik und werden mit schnellen Unit-Tests geprüft.

**L8 – Operationen sind dünn.** Git-Aufrufe, Dateisystem, Netz, Schlüsselbund und Uhr stecken in schmalen Adaptern ohne eigene Entscheidungen. Integrationsfunktionen verbinden beides: Daten holen → entscheiden → ausführen.

## 5. Paketstruktur (Vorschlag)

```
cmd/synk/          Einstieg, Befehle, Ausgabe (Text/JSON)
internal/engine/      Durchlauf: verbindet Entscheidung und Operationen
internal/plan/        reine Entscheidungslogik (Filter, Karenzzeit, Löschschwelle, Konfliktbehandlung)
internal/names/       Prüfung der Dateinamen (rein)
internal/git/         einziger Zugang zu git und git-lfs
internal/fsx/         Dateisystem, Überwachung, offene Dateien (plattformspezifisch: *_darwin.go, *_windows.go)
internal/gitlab/      API (Nutzer, Projekte, Zugriffsrechte) und OAuth (Device-Flow, Erneuern, Widerruf)
internal/auth/        Anmeldung eines Kontos: Ablage im Schlüsselbund, Erneuern vor Ablauf
internal/keychain/    Schlüsselbund (go-keyring); der Credential-Helper selbst ist `synk credential` in cmd/synk
internal/config/      Konfiguration
internal/state/       Statusdatei und Sperre
```

## 6. Git-Konfiguration pro Repo

Diese Einstellungen setzt `synk add` lokal im Repo und prüft sie bei jedem Durchlauf erneut:

| Einstellung | Wert | Zweck |
|---|---|---|
| `core.autocrlf` | `false` | Dateien byte-identisch |
| `core.precomposeunicode` | `true` | Umlaute auf dem Mac (NFC) |
| `core.longpaths` | `true` | lange Pfade unter Windows |
| `core.quotepath` | `false` | Umlaute in Git-Ausgaben lesbar |
| `core.ignorecase` | `true` | Groß/Klein wie im Dateisystem |
| `http.sslBackend` | `schannel` (nur Windows) | Firmenzertifikate aus dem Systemspeicher |
| `credential.helper` | zwei Einträge: leer, dann `!'<pfad zu synk>' --profile '<profil>' credential` (nur bei http(s)-Remotes) | Zugangsdaten aus dem Schlüsselbund. Der leere Eintrag schaltet Helfer aus System- und globaler Konfiguration ab (z. B. `osxkeychain`, Git Credential Manager), damit kein fremdes Konto benutzt wird und kein Dialog erscheint |
| `synk.readOnly` | `true` bei Rolle Reporter | Nur-Lese-Ordner (F14), von `add` über die API ermittelt |
| `user.name` / `user.email` | aus dem GitLab-Konto | Autor der Commits |
| `pull.*`, `rebase.*` | nicht genutzt | synk führt selbst zusammen |
| `fetch.prune` | `true` | aufräumen |
| `lfs.fetchrecentrefsdays`, `lfs.fetchrecentcommitsdays`, `lfs.pruneoffsetdays` | `0` | `git lfs prune` behält nur, was der aktuelle Stand braucht und was noch nicht gepusht ist (N2) |
| `lfs.locksverify` | `false` | keine Abfrage der Sperr-API, solange es keine Datei-Sperren gibt (F22) |
| `synk.lfsPruneInterval` | Standard `24h` | wie oft alte LFS-Fassungen lokal aufgeräumt werden |

### 6.0 Ausschlüsse

Die Ausschlussmuster (F9) schreibt synk als markierten Block in **`.git/info/exclude`** jedes Klons, nicht in eine gemeinsame `.gitignore`. Damit ignoriert Git selbst diese Dateien, auch für andere Git-Werkzeuge im selben Ordner (L9). Nutzer können den Block nicht versehentlich ändern, und das Repo enthält keine synk-spezifische Datei. Die Muster stehen in `internal/plan/excludes.go`.

### 6.1 LFS-Regeln

**Grundsatz: Alles ist binär und geht über LFS, außer bekannten Textformaten.** Eine Liste von Textformaten ist kurz und überschaubar. Eine Liste aller Binärformate wäre nie vollständig. Dateien ohne Endung und mit unbekannter Endung landen damit automatisch in LFS, auch `.JPG` oder exotische Formate.

`synk add` schreibt einen markierten Block in `.gitattributes`. Gibt es die Datei schon, wird der Block ergänzt bzw. aktualisiert, der Rest bleibt unangetastet:

```
# >>> synk (managed block, do not edit)
* filter=lfs diff=lfs merge=lfs -text
.gitattributes !filter !diff !merge
.gitignore     !filter !diff !merge
.lfsconfig     !filter !diff !merge
*.[tT][xX][tT] !filter !diff !merge
*.[mM][dD]     !filter !diff !merge
...
# <<< synk
```

- Spätere Zeilen überschreiben frühere: `!attr` setzt das Attribut zurück, Textdateien laufen also wieder normal über Git und können zusammengeführt werden.
- `-text` gilt für alle Dateien: keine Umwandlung von Zeilenenden.
- Die Muster werden **unabhängig von Groß/Klein** erzeugt (`*.[tT][xX][tT]`), weil `.gitattributes` Groß/Klein unterscheidet.

**Textformate (gehen nicht über LFS):**
`txt, md, markdown, csv, tsv, json, jsonl, yaml, yml, toml, ini, cfg, conf, xml, html, htm, css, js, mjs, ts, svg, sh, bash, zsh, bat, cmd, ps1, py, rb, sql, log, tex, bib, ics, vcf`

Bewusst **nicht** in der Liste, also LFS: `rtf` (sieht aus wie Text, Zusammenführen ergibt aber schnell kaputte Dokumente) und `eml` (enthält oft große, kodierte Anhänge).

Änderungen an der Liste gelten nur für künftige Commits. Bereits gespeicherte Versionen bleiben, wie sie sind.

*Später, optional:* Textdateien über einer Größe (etwa 10 MB, z. B. große CSV-Exporte) zusätzlich per Pfad nach LFS.

**Umsetzung** (MVP-Schritt 7):
- **Klonen:** `synk add` klont partiell (`--filter=blob:none`, mit `--full-history` vollständig, F31) und ohne Checkout. Erst werden Einstellungen und LFS eingerichtet, dann die Dateien geschrieben. Sonst kämen Binärdateien als kleine Zeigerdateien an. `--no-local` sorgt dafür, dass lokale Pfade (Tests, Sandbox) wie ein Server behandelt werden. Der Test-Server braucht dafür `uploadpack.allowFilter`.
- **LFS einrichten:** `git lfs install --local` setzt die Filter und den `pre-push`-Hook. Der Hook lädt die LFS-Dateien bei jedem Push hoch, auch wenn andere Git-Werkzeuge im Ordner pushen (F28). Die übrigen LFS-Hooks (`post-checkout`, `post-commit`, `post-merge`) dienen nur Datei-Sperren und starten bei jedem Commit und Checkout einen eigenen Prozess. synk entfernt sie. Jeder Durchlauf prüft Filter und Hook und richtet sie bei Bedarf neu ein, so werden auch ältere Klone nachgerüstet. Fehlt Git LFS, hält der Durchlauf an (`git_lfs_missing`, Status `error`). Sonst würden Zeigerdateien ausgecheckt und als vermeintliche Änderungen zurückcommittet.
- **`.gitattributes`:** `synk add` schreibt den Block in den neuen Klon. Ist er schon da und aktuell, ändert sich nichts. Sonst committet der nächste Durchlauf die Datei wie jede andere Änderung. Legen zwei Personen gleichzeitig einen leeren Ordner an, schreiben beide denselben Inhalt, und das Zusammenführen geht ohne Konflikt.
- **Aufräumen:** Nach einem Durchlauf ruft synk höchstens einmal pro `synk.lfsPruneInterval` `git lfs prune` auf. Ältere Fassungen werden bei Bedarf wieder vom Server geladen. Ein frischer Klon gilt als aufgeräumt.
- **Vergleiche mit gespeicherten Fassungen** (Speichern auf altem Stand, zurückgestellte Änderungen) nutzen `git hash-object` mit Filtern. Damit wird eine LFS-Datei als Zeiger verglichen, wie sie im Commit steht.
- **Konflikte an LFS-Dateien:** Git sieht zwei verschiedene Zeiger und meldet einen Konflikt. Daraus wird wie bei jeder Binärdatei eine Kopie (6.5). Ihr Zeiger verweist auf das lokale LFS-Objekt, das der Hook mit dem Commit hochlädt.

### 6.2 Commit-Nachrichten

Einheitlich englisch, mit einer kurzen Zusammenfassung in der Betreffzeile und maschinenlesbaren Trailern. Aus den Trailern beschriftet die GUI die Zeitleiste in der gewählten Sprache.

```
synk: 3 modified, 1 added, 1 renamed

Synk-Kind: changes
Synk-Host: annas-macbook
Synk-Version: 0.1.0
```

| `Synk-Kind` | Betreffzeile (Beispiel) | Wann |
|---|---|---|
| `changes` | `synk: 3 modified, 1 added` | lokale Änderungen und neue Dateien |
| `deletions` | `synk: 87 deleted` | Löschungen, immer als eigener Commit |
| `merge` | `synk: merge` | Zusammenführen ohne Konflikt |
| `conflict` | `synk: merge with 2 conflicted copies` | Zusammenführen mit Konfliktkopien, zusätzlich Trailer `Synk-Conflicts: 2` |

Autor und Committer sind Name und E-Mail aus dem GitLab-Konto. Dateilisten stehen nicht in der Nachricht, die liefert Git selbst (`git log --name-status`).

### 6.3 Geöffnete und gerade geschriebene Dateien

Zwei Fälle sind zu unterscheiden:

**Ausgehend (lokale Änderung committen):** Hier zählt nur, ob eine Datei **gerade geschrieben** wird. Ob sie geöffnet ist, ist egal, denn der zuletzt gespeicherte Stand ist gültig und soll ankommen (wie bei Dropbox).
- **Stabilität:** Größe und Änderungszeit sind über zwei Beobachtungen gleich geblieben, und die Karenzzeit ist abgelaufen.
- **Nachprüfung:** Nach `git add` wird geprüft, ob sich die Datei währenddessen geändert hat. Wenn ja, wird sie im nächsten Durchlauf erneut versucht.
- **Windows zusätzlich:** Lässt sich die Datei nicht zum Lesen öffnen (Freigabeverletzung), wird gerade geschrieben → später versuchen.

**Eingehend (Datei durch neue Fassung vom Server ersetzen oder löschen):** Hier zählt, ob die Datei **geöffnet** ist. Ein Programm könnte sonst später seinen alten Stand über die neue Fassung speichern. Die Erkennung ist mehrstufig. Schlägt eine Stufe an, gilt die Datei als geöffnet:

| Stufe | Mac | Windows | Erkennt |
|---|---|---|---|
| 1. Sperrdateien im selben Ordner | ja | ja | Office: `~$…` (Word kürzt lange Namen vorne, deshalb Abgleich über das Namensende). LibreOffice: `.~lock.<name>#` |
| 2. Offene Dateihandles | `lsof` für die betroffenen Dateien (wenige pro Durchlauf, daher günstig) | Restart Manager API (`rstrtmgr.dll`, ohne cgo nutzbar): fragt nur ab, stört kein Programm | Programme, die die Datei offen halten (Office, Acrobat, viele andere) |

Geöffnete Dateien werden **zurückgestellt:**
- Der zusammengeführte Commit wird trotzdem übernommen. Die Datei bleibt aber im Arbeitsordner auf dem alten Stand und wird in `.git/synk/deferred.json` als zurückgestellt vermerkt.
- Zurückgestellte Dateien gelten nicht als lokale Änderung, sie werden also nicht versehentlich als „Rückänderung“ committet.
- Jeder Durchlauf prüft sie erneut. Ist die Datei geschlossen und unverändert, wird die neue Fassung geschrieben. Wurde sie inzwischen lokal gespeichert, entsteht eine Konfliktkopie.

**Regel für alle Konflikte:** Die Fassung, die zuerst auf dem Server war, behält den Dateinamen. Die andere wird zur Konfliktkopie.

**Umsetzung** (MVP-Schritt 6):
- **Karenzzeit:** `synk.quietTime` in der lokalen Git-Konfiguration (Go-Dauer wie `2m`, `30s`; Standard 2 Minuten). Maßgeblich ist die jüngste Änderungszeit einer Datei. Auf macOS und Linux ist das das Maximum aus `mtime` und `ctime`, denn `ctime` lässt sich beim Kopieren nicht zurückdatieren. Windows kennt keine `ctime`, dort zählt `mtime` plus die Prüfung auf Freigabeverletzung. Für gelöschte Dateien gilt die Änderungszeit des nächsten vorhandenen Ordners, denn Löschen und Umbenennen ändern den Ordner. So wird das kurze Verschwinden einer Datei beim „sicheren Speichern“ (neu schreiben, alt löschen, umbenennen) nicht als Löschung committet. Wartende Änderungen: Status `pending`, Meldung `waiting_for_quiet_time` mit Anzahl.
- **Nachprüfung:** Größe und `mtime` jeder Datei werden vor `git add` festgehalten. Hat sich eine Datei danach geändert, wird sie wieder aus dem Index genommen und im nächsten Durchlauf erneut versucht.
- **Zurückstellen ohne fremdes Zutun von Git:** Git überschreibt beim Vorspulen auch Dateien mit `skip-worktree`. Deshalb aktualisiert synk den Arbeitsordner auf einen **Zwischenbaum**: den neuen Stand, in dem die zurückgestellten Dateien ihren bisherigen Eintrag behalten (`read-tree -m -u HEAD <zwischenbaum>`). Git hat für sie nichts zu tun und fasst sie nicht an. Danach setzt synk Index und `HEAD` auf den echten neuen Stand. Die zurückgestellten Dateien bekommen im Index die neue Fassung mit `skip-worktree`, damit sie nicht als lokale Änderung zählen. Ist eine Datei auf dem Server gelöscht, verschwindet sie aus dem Index. Bis zum Abschluss überspringt synk sie beim Committen.
- **Zurückgestellt wird** außer bei geöffneten Dateien auch, wenn die Datei lokal geändert, aber noch nicht committet ist (Karenzzeit läuft) oder als neue, noch nicht committete Datei einer eingehenden gleichnamigen Datei im Weg steht. Bisher hätte das die ganze Aktualisierung blockiert.
- **Abschluss** zu Beginn jedes Durchlaufs, sobald die Datei geschlossen ist und die Karenzzeit abgelaufen ist. Unverändert (gleicher Inhalt wie vorher): neue Fassung schreiben. Lokal gelöscht: neue Fassung schreiben (Ändern gewinnt). Lokal geändert: Textdateien werden zuerst zusammengeführt (Basis = die Fassung, von der beide Seiten ausgingen, `git merge-file`). Betreffen die Änderungen verschiedene Stellen, stehen beide in der Datei (`update_merged`), sie wird wie jede lokale Änderung nach der Karenzzeit committet. Bei Überschneidung oder Binärdateien wird die lokale Datei zur Konfliktkopie umbenannt (Zeit = ihre `mtime`, Benutzer = `user.name`), dann wird die neue Fassung geschrieben. Die Kopie wird nach der Karenzzeit wie jede neue Datei committet.
- **Nur lesende Systemdienste zählen nicht:** Finder-Vorschau (QuickLook), Miniaturbilder und Spotlight öffnen Dateien, um sie anzuzeigen oder zu indizieren, und speichern nie. Hält nur einer von ihnen eine Datei offen, darf synk sie ersetzen oder löschen (`plan.HeldOpen`, Liste der Prozessnamen in `internal/plan/quiet.go`, `lsof +c 0` liefert die vollen Namen). Unbekannte Prozesse zählen weiter als „geöffnet“. Unter Windows (Explorer-Vorschau) folgt das in Schritt 11.
- **`lsof`** läuft nur für die Dateien, die eine eingehende Änderung betrifft, mit einer Zeitgrenze von 5 Sekunden (Netzlaufwerke können `lsof` blockieren). Ohne `lsof`, bei Zeitüberschreitung oder Fehler bleibt nur die Erkennung über Sperrdateien. Dann meldet synk `open_file_check_unavailable` mit dem Grund. Die Aktualisierung läuft trotzdem, der Status ändert sich nicht, aber die GUI kann darauf hinweisen.
- Meldungscodes: `update_deferred` (Pfad), `waiting_for_quiet_time` (Anzahl), `open_file_check_unavailable` (Grund), `stale_save_merged` (Pfad), `update_merged` (Pfad). Status `pending`, solange etwas wartet und sonst nichts zu tun ist.

**Speichern auf altem Stand** (MVP-Schritt 6c): Viele Programme lesen eine Datei, schließen sie wieder und halten den Inhalt im Speicher, ohne Sperrdatei und ohne offenen Handle (z. B. GridCraft, vermutlich auch Vorschau, TextEdit, Pages). Sie sind nicht als geöffnet erkennbar, und Sperren will synk bewusst nicht einführen. Speichert ein solches Programm nach einer eingehenden Änderung, schreibt es seinen alten Stand über die neue Fassung („verlorenes Update“). synk erkennt das im Nachhinein:
- **Ankunft vermerken:** Schreibt synk eine neue Fassung über eine vorhandene Datei, merkt es sich Zeit, bisherigen Inhalt (Blob) und wann die alte Fassung zuletzt in einem Programm geöffnet wurde (`.git/synk/arrivals.json`, Einträge verfallen nach 24 Stunden). Den Öffnungszeitpunkt liefert macOS im erweiterten Attribut `com.apple.lastuseddate#PS`. Er muss **vor** dem Schreiben gelesen werden, weil Git die Datei ersetzt und das Attribut dabei verloren geht.
- **Regel:** Ein lokales Speichern gilt als „auf altem Stand“, wenn die alte Fassung vor der Ankunft in einem Programm geöffnet war, die Datei seither nicht wieder geöffnet wurde und nach der Ankunft gespeichert wurde. Dateien, die nie in einem Programm geöffnet wurden (Skripte, KI-Agenten), sind nicht betroffen.
- **Folge:** Textdateien werden zusammengeführt (Basis = alte Fassung, `git merge-file`). Verschiedene Stellen ergeben keine Kopie, beide Änderungen bleiben (`stale_save_merged`, committet im nächsten Durchlauf). Speichert das Programm später erneut auf demselben alten Stand, wird wieder zusammengeführt. Bei Überschneidung oder Binärdateien wird das lokale Speichern zur Konfliktkopie, die neue Fassung behält den Namen (Regel aus 6.4).
- **Grenzen:** Bisher nur macOS. Für Windows ist „Zuletzt verwendet“ (Verknüpfungen mit Zeitstempel) zu prüfen (Schritt 11). Programme, die das Öffnen nicht beim System vermerken, bleiben unerkannt. Die überschriebene Fassung steht dann aber in der Historie. Lädt ein Programm die neue Fassung selbst nach und wird danach gespeichert, entsteht unter Umständen eine unnötige Kopie. Das ist lästig, aber sicher.

**Prüfmatrix** (Handtests mit echten Programmen, Stand 2026-12-25):

| Programm | System | Sperrdatei | Handle offen | Ergebnis |
|---|---|---|---|---|
| Excel | macOS | ja (`~$…`) | nicht geprüft | erkannt: Update zurückgestellt; nach Schließen ohne Speichern kommt die neue Fassung; gespeichert → Konfliktkopie |
| GridCraft | macOS | nein | nein | nicht erkennbar; Speichern überschrieb die neuere Fassung (vor 6c). `lastuseddate` wird gesetzt. Mit 6c erkannt: gespeichert → Konfliktkopie, neuere Fassung behält den Namen (Handtest bestanden) |
| Finder-Vorschau (QuickLook), Miniaturbilder, Spotlight | macOS | nein | ja (`QuickLookUIService`, `…ThumbnailExtension`, `mdworker`) | eine im Finder ausgewählte Datei verzögerte das Umbenennen bei Bernd. Diese Dienste lesen nur, sie zählen seither nicht als „geöffnet“ (`plan.HeldOpen`) |

Offen: Word, PowerPoint, LibreOffice, Acrobat, Vorschau, TextEdit, Pages, Bildbearbeitung; Windows insgesamt. Hinweis für Tests: Excel kann zwei gleichnamige Dateien nicht gleichzeitig öffnen, deshalb auf der anderen Seite ein anderes Programm verwenden.

### 6.4 Namen der Konfliktkopien

**Grundsatz (entschieden 2026-12-27):** Einfache Fälle führt synk selbst zusammen: Textdateien, die auf beiden Seiten an verschiedenen Stellen geändert wurden, mit gemeinsamem Ausgangsstand (Git-Merge, zurückgestellte Änderungen, Speichern auf altem Stand). Alles andere wird eine sichtbare Konfliktkopie: Überschneidungen, Binärdateien, gleichzeitig neu angelegte Dateien ohne gemeinsamen Ausgangsstand. Keine Heuristiken darüber hinaus („die längere Fassung gewinnt“ o. Ä.). Ein offensichtlicher Konflikt ist besser als ein verpatzter Merge.

```
abc.docx
abc (conflict 2026-12-24 21-20-32 bernd).docx
abc (conflict 2026-12-24 22-01-12 anna).docx
```

Schema: `<Name> (conflict <JJJJ-MM-TT> <hh-mm-ss> <benutzer>)<.Endung>`

- **Zeitstempel zuerst:** Mehrere Kopien derselben Datei stehen im Ordner automatisch in zeitlicher Reihenfolge, direkt unter dem Original.
- **Zeit:** wann diese Fassung gespeichert wurde (Commit-Zeit), in lokaler Zeit, mit Sekunden. Nicht der Zeitpunkt, an dem der Konflikt erkannt wurde. Trennzeichen `-`, weil `:` unter Windows verboten ist.
- **Benutzer:** GitLab-Benutzername dessen, der die Fassung **in der Kopie** gespeichert hat (Autor dieses Commits). Der Benutzername ist eindeutig, auch bei zwei Annas.
- **Immer `conflict`**, unabhängig von der Sprache: Das ist eine technische Benennung, keine Übersetzung.
- **Position:** vor der Endung, damit die Datei weiter mit dem richtigen Programm aufgeht.
- **Eindeutigkeit:** Gibt es den Namen trotzdem schon (auch bis auf Groß/Klein oder als Ordner), kommt ` 2`, ` 3` … in die Klammer: `abc (conflict 2026-12-24 21-20-32 bernd 2).docx`.
- **Benutzer im MVP:** Bis zur GitLab-Anmeldung (Schritt 9) steht dort der Autorname des Commits (`user.name`). Zeichen, die in Dateinamen verboten sind, sowie Klammern werden durch `_` ersetzt.
- Der vollständige Name und die Details stehen in der Meldung im Status.

### 6.5 Mehrere Konflikte und Sonderfälle

Grundregel bleibt: Pro Datei behält die Fassung, die zuerst auf dem Server war, den Namen. Jede andere Fassung wird **zu einer eigenen Kopie**. Nichts wird zusammengefasst, nichts geht verloren.

| Fall | Ergebnis |
|---|---|
| Mehrere Dateien in einem Durchlauf | je Datei eine Kopie. Ein gemeinsamer Commit `conflict` mit `Synk-Conflicts: <Anzahl>`, eine gemeinsame Meldung |
| Drei Personen ändern dieselbe Datei gleichzeitig | A kommt zuerst an und behält den Namen. B und C erhalten je eine Kopie mit eigenem Namen und eigener Zeit, also bei N Fassungen N−1 Kopien |
| Dieselbe Person, wiederholte Konflikte an derselben Datei | unterschiedliche Zeiten. Bei gleicher Minute ` 2`, ` 3` |
| Konflikt an einer Konfliktkopie | Kopien sind normale Dateien, es entsteht eine Kopie der Kopie. Selten, akzeptiert |
| Ändern gegen Löschen | **Die Änderung gewinnt zunächst:** Die Datei bleibt bzw. wird wiederhergestellt. Keine Kopie. Wer zusammenführt, entscheidet danach, ob die Löschung doch gelten soll (6.6) |
| Umbenennen gegen Ändern | Git erkennt die Umbenennung, die Änderung landet in der umbenannten Datei. Gelingt das nicht sauber: Kopie |
| Beide legen eine neue Datei mit gleichem Namen an | wie gleichzeitiges Ändern: Kopie |
| Gleicher Name bis auf Groß/Klein (`Angebot.docx` / `angebot.docx`) | wie gleicher Name: Die zweite wird zur Kopie |
| Datei gegen Ordner gleichen Namens | der Ordner bleibt, die Datei wird zur Kopie |
| Text teilweise zusammenführbar | alles oder nichts pro Datei: Bleibt auch nur eine Stelle strittig, wird die ganze Fassung zur Kopie |

**Viele Konflikte auf einmal** (z. B. nach langer Offline-Zeit): Kopien werden trotzdem angelegt, denn Sicherheit geht vor Ordnung. Der Nutzer erhält eine zusammengefasste Meldung statt vieler einzelner.

**Umsetzung** (MVP-Schritt 4):
- `merge-tree --write-tree -z --no-messages` liefert den zusammengeführten Baum und pro strittigem Pfad die Stufen 1 (Basis), 2 (lokal) und 3 (Server). Die Entscheidung trifft die reine Funktion `plan.ResolveConflicts`: Stufe 2 und 3 → Server-Fassung unter dem Namen, lokale als Kopie. Nur eine Stufe → Änderung gewinnt. Eine Fassung, die Git beiseitegelegt hat (`name~zweig`, Datei gegen Ordner), wird zur Kopie unter dem ursprünglichen Namen.
- Der konfliktfreie Baum entsteht in einem privaten Index (`.git/synk/merge-index`). Der Index des Nutzers und der Arbeitsordner bleiben unberührt, bis der fertige Merge-Commit per Fast-Forward übernommen wird.
- **Groß/Klein-Kollisionen** (A18) meldet Git nicht als Konflikt. synk prüft deshalb jeden zusammengeführten Baum mit `names.Collisions`: Die Datei, die auf dem Server liegt, behält den Namen, die andere wird zur Kopie. Kollisionen von Ordnern werden im MVP nur gemeldet (`case_collision`).
- **Offene Konflikte** erkennt synk ohne eigenes Gedächtnis (L4) am Namensmuster der Kopien im aktuellen Stand. Solange es welche gibt, ist der Status `conflict`. „Ändern gegen Löschen“ lässt sich nicht am Stand ablesen. synk merkt es sich deshalb in `.git/synk/kept.json` (Pfad, wer gelöscht hat, wann), bis entschieden ist oder die Datei ohnehin fehlt. Solange ist es ein offener Konflikt (`deletion_conflict_open`, Status `conflict`).
- Meldungscodes: `conflict_copy_created` (Pfad = Original, Detail = Kopie), `conflict_copy_open` (Pfad = Kopie, Detail = Original), `modified_file_kept` (gerade eben), `deletion_conflict_open` (Pfad, Parameter `by`, `at`), `case_collision`.

**Überblick:** `synk conflicts` (und später die GUI) listet alle offenen Kopien, gruppiert nach Originaldatei. Erledigt ist ein Konflikt, sobald die Kopie gelöscht oder umbenannt wurde.

**Ursachen erklären** (F34, umgesetzt in Schritt 8): Nutzer sollen verstehen, wodurch Konflikte entstehen, um sie künftig zu vermeiden. Jede Kopie bekommt eine Ursache:

| Ursache | Entsteht in | Tipp an den Nutzer |
|---|---|---|
| `concurrent_edit` | Merge (6.5): beide haben geändert, bevor der andere Stand ankam | Häufiger synchronisieren lassen, Arbeit absprechen |
| `stale_save` | Speichern auf altem Stand (6.3): Datei war geöffnet, als die neuere Fassung kam, danach gespeichert | Datei schließen und neu öffnen, wenn eine neue Fassung gemeldet wird |
| `edited_while_deferred` | zurückgestellte Änderung (6.3): Datei war offen und wurde gespeichert, während die neuere Fassung wartete | wie oben |
| `case_collision`, `file_vs_folder` | Namen, die auf Mac/Windows zusammenfallen | Namen nicht nur in Groß/Klein unterscheiden |

Die Ursache wird gemeinsam sichtbar, nicht nur lokal: als Trailer im Commit, der die Kopie anlegt (`Synk-Conflict: <kopie> | <ursache> | <neuere Fassung von, Zeit>`), damit auch die andere Seite sie in der Historie und in `synk conflicts` sieht. Lokal zusätzlich im Protokoll und in der Meldung (`conflict_copy_created` mit Detail `cause`).

Umsetzung: Die Meldung `conflict_copy_created` trägt die Parameter `cause`, `by` und `at` (Autor und Zeit der Fassung, die den Namen behalten hat). Der Commit, der die Kopie anlegt, trägt pro Kopie `Synk-Conflict: <kopie> | <ursache> | <von> | <zeit>`. Das ist der Merge-Commit bei gleichzeitigen Änderungen und der normale Änderungs-Commit beim Speichern auf altem Stand und bei zurückgestellten Änderungen. Diese Kopien werden ohne Karenzzeit im selben Durchlauf committet, damit die Erklärung nicht verloren geht. `synk conflicts` sucht für jede offene Kopie den Commit, der sie angelegt hat (`log --diff-merges=first-parent --diff-filter=A`), und zeigt Ursache und Tipp. Kopien älterer synk-Versionen oder von Hand angelegte haben keine Ursache.

**Zeitfenster beim Speichern auf altem Stand:** Bis synk umbenennt, zeigt die Datei die lokal gespeicherte Fassung. Das Fenster ist mindestens die Karenzzeit (`synk.quietTime`) lang, im Mittel Karenzzeit plus einen halben Abstand zwischen zwei Durchläufen. Es geht dabei nichts verloren, die neuere Fassung liegt im Commit. Eine kürzere, eigene Karenzzeit nur für diesen Fall (z. B. 10 s) ist denkbar, wird aber erst eingeführt, wenn die Praxis zeigt, dass das Fenster stört.

### 6.6 Konflikte auflösen

Die Auflösung startet der Nutzer bewusst. Pro Datei gibt es immer **eine akzeptierte Version** (die mit dem Namen) und null oder mehr andere Versionen (Konfliktkopien). Angeboten wird immer ein Paar: die akzeptierte und die **älteste andere** (Zeit aus dem Kopienamen, `plan.OldestFirst`). Danach gibt es wieder genau eine akzeptierte. Bleiben weitere Kopien, folgt das nächste Paar.

| Wahl (`synk resolve <ordner> <datei> --keep …`) | Mehrere Versionen | Geändert gegen gelöscht |
|---|---|---|
| `accepted` | die Kopie wird gelöscht | die Datei bleibt |
| `other` | die Kopie ersetzt die akzeptierte und übernimmt ihren Namen | die Datei wird doch gelöscht |
| `both` | die Kopie bekommt einen normalen Namen: `conflict` → `version`, z. B. `abc (version 2026-12-24 21-20-32 bernd).docx`, und zählt nicht mehr als Konflikt | – |

- Die verworfene Version bleibt im Verlauf (I2). Hat sich eine der beiden Dateien seit dem letzten Durchlauf geändert (ungesendete Arbeit, zurückgestellte Aktualisierung), lehnt synk ab (`ErrChangedMeanwhile`) und bittet, nach dem nächsten Abgleich erneut zu entscheiden.
- Die Entscheidung wird sofort committet, nur mit den betroffenen Pfaden (`commit -- <pfade>`), unter der Repo-Sperre (L6). Die GUI schließt den Dialog sofort und gleicht im Hintergrund ab. Scheitert die Entscheidung, öffnet sich der Dialog wieder mit dem Grund.
- Hat ein Ordner den Namen (Datei gegen Ordner), ist `other` nicht möglich.
- `synk conflicts --json` liefert pro Datei die nächste Entscheidung: Art (`versions`, `deleted`), beide Versionen mit Autor, Zeit und Größe, Ursache und wie viele Versionen danach noch warten.

### 6.7 Gemeinsame Einstellungen eines Repos

Einstellungen, die für alle Beteiligten gleich gelten sollen, stehen in der Datei **`.synchronik.json`** im Wurzelordner des Repos. Sie wird wie jede andere Datei synchronisiert. So kennt jeder Klon dieselben Werte, auch neu hinzukommende, ohne Server-Funktion und ohne Kosten (GitLab CE kann keine Grenzen pro Projekt setzen).

```json
{ "maxFileSize": "25MB" }
```

- **`maxFileSize`** (F10): Größere Dateien werden nicht committet. Sie bleiben lokal liegen, Meldung `file_too_large` (Pfad, Detail z. B. `130 MB > 25 MB`), Status `problem`. Alle anderen Dateien werden normal synchronisiert. Standard 100 MB. Größenangaben: `KB`/`MB`/`GB` dezimal (wie macOS anzeigt), `KiB`/`MiB`/`GiB` binär, oder eine Zahl in Bytes. Die Grenze gilt beim Sichern. Was schon im Repo ist oder von anderen kommt, ist nicht betroffen.
- **Maßgeblich ist der committete Stand** (`HEAD:.synchronik.json`), nicht die Datei im Ordner. Alle wenden damit dieselben Werte an. Eine lokale Änderung wirkt ab dem Durchlauf nach ihrem Commit.
- **Änderungen werden gemeldet:** Ändert ein Durchlauf den Stand der Einstellungen (eigener Commit oder vom Server), meldet synk `repo_settings_changed` mit Inhalt und Autor, z. B. `maxFileSize: 25 MB -> 1 GB (bernd)`. Die Meldung erscheint einmal, in dem Durchlauf, in dem die Änderung ankommt. Die GUI zeigt sie als Benachrichtigung.
- **Fehlerhafte Datei:** Meldung `repo_settings_invalid`, Status `problem`, es gelten die Standardwerte.
- **Schutz gegen Irrtum, nicht gegen Absicht:** Wer Git direkt benutzt oder die Datei ändert, kommt vorbei. Durch die Meldung fällt eine Änderung aber auf.
- Später können hier weitere gemeinsame Werte stehen, etwa die Löschschwelle.


### 6.8 Einstellungen eines Ordners

Jeder Klon hat seine eigenen Einstellungen in der lokalen Git-Konfiguration. `synk settings [--json] [--set name=wert]… [<ordner>…]` zeigt und ändert sie, ohne Ordnerangabe für alle Ordner des Profils. Die Prüfung ist eine reine Funktion (`plan.ParseSetting`). Ein laufendes `synk watch` übernimmt Änderungen mit dem nächsten Durchlauf.

| Name | Git-Schlüssel | Standard | Werte |
|---|---|---|---|
| `quiet_time` | `synk.quietTime` | 2 Minuten | Dauer (`90s`, `2m`, auch Sekunden als Zahl), 0 bis 24 h |
| `interval` | `synk.interval` | 1 Minute | Dauer, 5 s bis 24 h |
| `delete_threshold` | `synk.deleteThreshold` | 50 | Zahl, 0 = nie zurückhalten |
| `notify` | `synk.notify` | `none` | `none`, `all` oder Liste aus `added`, `modified`, `deleted` (Umbenennen zählt als Ändern) |

### 6.9 Benachrichtigungen

Eine Benachrichtigung ist ein **Ereignis**. Sie ist **offen**, bis der Nutzer sie **ignoriert** oder ihr Problem **aufgelöst** ist. Ignorierte bleiben in der Liste und lassen sich weiter auflösen. Aufgelöste erscheinen gar nicht mehr, auf allen Rechnern: synk listet eine Problem-Benachrichtigung nur, solange ihre Lage noch unter den Meldungen des letzten vollständigen Durchlaufs ist (`plan.Resolved`; bei Fehler, Pause oder „beschäftigt“ bleibt alles, wie es ist). Löst Bernd einen Konflikt, verschwindet die Benachrichtigung bei Anna mit ihrem nächsten Durchlauf. Das Badge zeigt die Zahl der offenen, ohne offene gibt es keins. Es gibt zwei Arten:
- **Probleme** (immer): Nach jedem Durchlauf vergleicht synk die Meldungen mit denen des vorigen Durchlaufs (`plan.ProblemNotices`). Neu aufgetretene Lagen, die den Nutzer brauchen, werden zur Benachrichtigung: neuer Konflikt (einmal pro Datei, auch bei mehreren Kopien), „geändert gegen gelöscht“, zurückgehaltene Löschungen, zu große Datei, ungültiger Name, blockierte Aktualisierung, umgeschriebene Historie, fehlendes git-lfs u. a. Vorübergehendes (Warten, offline, beschäftigt) und Hinweise nicht.
- **Änderungen anderer** (nur wenn gewünscht, `notify`): die Commits zwischen dem Stand vor und nach dem Durchlauf, ohne eigene (gleiche E-Mail) und ohne gewöhnliche Merges, gefiltert nach den gewünschten Arten (`plan.ChangeNotices`). Eine Benachrichtigung pro Commit, mit Anzahl je Art und den ersten Dateien.

Speicherung pro Ordner in `.git/synk`: Der Durchlauf hängt an `notifications.json` an (unter der Repo-Sperre, älter als 60 Tage oder über 500 Einträge fallen weg). Ignoriert-Markierungen stehen getrennt in `notifications-ignored.json` (einzelne IDs und „alle bis ID“), damit Markieren nie mit einem Durchlauf kollidiert. Die ID ist die Ankunftszeit in Nanosekunden. `synk notifications [--json] [--ignore <id>]… [--ignore-all]` listet und ignoriert. Die App zeigt die Zahl der offenen als Badge am Dock-Symbol (Wails-Dienst `dock`, unter Windows an der Taskleiste) und die Liste auf der Seite „Benachrichtigungen“. Einen Toast gibt es bewusst nicht.

### 6.10 Frühere Versionen wiederherstellen

Jede committete Fassung einer Datei steht in der Historie. **Wiederherstellen schreibt nichts um:** Die gewählte Fassung wird als neuer Commit zur aktuellen (`synk: restored <pfad> (version of <zeit>)`), die bisherige bleibt in der Liste. So lässt sich jedes Wiederherstellen wieder rückgängig machen, und es kommt bei allen an wie jede andere Änderung.

- **Auflisten:** `synk versions <ordner> <datei> [--json]` nutzt `git log --follow -M100% --diff-merges=first-parent --raw`. Umbenennungen werden verfolgt, aber nur ohne Inhaltsänderung (wie bei der Aktivität, damit der partielle Clone keine alten Inhalte laden muss). Merges werden mit dem ersten Elternteil verglichen, so erscheint auch eine Fassung, die erst beim Zusammenführen entstanden ist. Einträge ohne neuen Inhalt (gleicher Blob wie die vorige Fassung) fallen weg. Die Fassung mit dem Blob aus `HEAD` ist „aktuell“. `--follow` folgt auch **Kopien** (Status `C`); dort endet die Geschichte, denn die Quelle ist eine eigene Datei mit eigener Geschichte. Ohne Datei listet der Befehl die Dateien des Ordners und die **gelöschten Dateien** (`log --diff-filter=D`, ohne die heute vorhandenen und ohne aufgelöste Konfliktkopien), dazu die **Zahl der Versionen** je Datei. Die kommt aus einem einzigen `git log -M100% --diff-merges=first-parent --raw` über die ganze Geschichte (ohne `--follow`), gezählt wie die Liste: Umbenennung trägt die Zahl zum neuen Namen und zählt selbst mit, Löschung zählt, gleicher Blob zählt nicht. Ein Szenario-Test prüft, dass Zahl und Liste übereinstimmen.
- **Wiederherstellen:** `synk restore <ordner> <datei> --version <commit>` unter der Repo-Sperre. Inhalt per `git cat-file --filters <commit>:<pfad>` (wendet die LFS-Filter an und lädt fehlende Objekte nach, partieller Clone und LFS), mit dem Ausführbar-Bit der Fassung, über eine temporäre Datei und Umbenennen. Danach `git add` und Commit nur dieser Datei. Die Fassung kommt unter dem heutigen Namen zurück, auch wenn sie damals anders hieß.
- **Sicherheit (I2):** Hat die Datei Änderungen, die noch nicht committet sind (Karenzzeit, zurückgestellt), lehnt synk ab (`ErrNotCommitted`). Steht an der Stelle einer gelöschten Datei inzwischen etwas anderes, ebenso (`ErrNameTaken`). Pfade außerhalb des Ordners und `.git` werden abgewiesen.
- **Ansehen:** `--to <pfad>` schreibt die Fassung nur dorthin, der Ordner bleibt unberührt. Die App legt sie schreibgeschützt in einem temporären Ordner ab (`<tmp>/Synchronik versions/<commit>/<name> (<zeit>).<endung>`) und öffnet sie mit dem zugehörigen Programm.
- **Noch nicht:** ein Zeitregler für den ganzen Ordner („so sah der Ordner am … aus“) und Versionen direkt aus der Aktivität heraus.

## 7. Konfiguration, Zugangsdaten, Protokoll

- **Profile:** Alles, was synk speichert, gehört zu einem Profil: Konto, Konfiguration, Protokolle, Einträge im Schlüsselbund. Profile sind vollständig voneinander getrennt.
  - Auswahl mit `--profile <name>` oder `SYNK_PROFILE`, Standard `default`.
  - Ablage: `os.UserConfigDir()/synchronik/profiles/<name>/`. Für automatische Tests lässt sich das Basisverzeichnis mit `SYNK_HOME` auf einen Temp-Ordner umlenken.
  - Schlüsselbund: Dienstname `synk/<profil>`, Eintrag pro Konto.
  - Jedes Profil hat seinen eigenen `watch`-Prozess.
- **Repos werden über ihren lokalen Ordner identifiziert, nie über die Server-URL.** Dasselbe Repo darf beliebig oft geklont sein (Sperre und Status liegen ohnehin im jeweiligen `.git`). Ein Ordner darf aber nur zu einem Profil gehören. `add` prüft das über eine Markierung in der lokalen Git-Konfiguration (`synk.profile`).
- **Zuordnung Klon → Konto:** Der Benutzername steht in der Remote-URL (`https://peter@gitlab.example.de/firma/a.git`). Git übergibt ihn an den Credential-Helper, der damit den passenden Token aus dem Schlüsselbund holt. `user.name`/`user.email` werden pro Klon gesetzt.
- **Konfiguration** pro Profil in `config.json`: Konto, Liste der Repos mit Ordner und Einstellungen (Karenzzeit, Abrufintervall, Schwellen, Pause).
- **Anmelden mehrerer Test-Nutzer:** Beim Device-Flow bestätigt der Nutzer im Browser. Ist der Browser noch als Peter angemeldet, würde Paul versehentlich als Peter autorisiert. Deshalb für jeden weiteren Nutzer ein privates Browserfenster verwenden, oder für Tests persönliche Access-Tokens (`synk login --token`).
- **Zugangsdaten** nur im Schlüsselbund des Systems, nie in Dateien, Protokollen oder Argumenten von Prozessen.
- **Umsetzung Anmeldung (Schritte 9 und 9b):**
  - `synk login [<gitlab-adresse>]` (Standard `https://gitlab.com`) meldet per **OAuth Device-Flow** an (RFC 8628): `POST /oauth/authorize_device` liefert einen Code und eine Adresse mit eingetragenem Code. synk öffnet den Browser (`--no-browser` nur anzeigen) und fragt im angegebenen Abstand `POST /oauth/token`, bis der Nutzer bestätigt, ablehnt oder der Code verfällt (5 Minuten). `--json` gibt Ereignisse als JSON-Zeilen aus (`code`, `logged_in`, `error`), damit die GUI „Bitte im Browser bestätigen“ zeigen kann.
  - **OAuth-Anwendung:** synk ist ein öffentlicher Client ohne Secret. **Im Code steht keine Application ID** (Open Source: jede Organisation nutzt ihre eigene Anwendung, nicht die eines Dritten). Der Admin registriert die Anwendung „Synchronik“ in seiner Gruppe (gitlab.com) bzw. für die Instanz und gibt die ID an die Nutzer weiter. `synk login --client-id <id>` übernimmt sie und speichert sie pro Instanz im Profil (`oauth_apps` in `config.json`, bleibt auch nach `logout`); das Erneuern nutzt die ID aus dem Schlüsselbund-Eintrag. Für Laien soll die ID später über einen Einladungslink oder eine Einrichtungsdatei des Admins in die GUI kommen, ohne Abtippen. Die Option „Device authorization grant“ der Anwendung muss eingeschaltet sein (bei neuen Anwendungen aus; sonst antwortet GitLab mit `access_denied`).
  - **Erneuern:** OAuth-Zugriffstokens gelten bei GitLab 2 Stunden. Im Schlüsselbund liegt deshalb JSON mit Zugriffstoken, Erneuerungstoken, Ablaufzeit und Client-ID (`internal/auth`). Ab 10 Minuten vor Ablauf erneuert synk mit dem Erneuerungstoken, das dabei ersetzt wird und nur einmal gilt. Da mehrere git-Prozesse gleichzeitig fragen können, erneuert immer nur einer: Sperre `auth/lock` im Profilordner, danach erneut lesen. Ist das Erneuerungstoken ungültig (widerrufen), meldet git `auth_failed` und der Nutzer meldet sich neu an. `synk logout` widerruft das Token bei GitLab (`/oauth/revoke`) und löscht es.
  - Mit `--token` bzw. `--token-stdin` stattdessen ein persönliches Access-Token (verdeckt vom Terminal oder aus der Standardeingabe), geprüft über `/user` und `/personal_access_tokens/self` (Scopes `read_api`, `read_repository`, `write_repository` oder `api`).
  - Ablage: Dienst `synk/<profil>`, Eintrag `<benutzername>@<host>`. In `config.json` stehen nur Adresse, Benutzername, Anzeigename und Commit-E-Mail, dazu die Application IDs pro Instanz. Ein Konto pro Instanz und Profil; mehrere Personen auf einem Rechner nutzen mehrere Profile (A19).
  - API-Aufrufe mit OAuth-Token senden `Authorization: Bearer`, mit Access-Token `PRIVATE-TOKEN`.
  - `synk repos [--json]` listet die Projekte des Kontos (`/projects?membership=true&min_access_level=20`, alle Seiten, zuletzt aktive zuerst) mit Rolle (Maximum aus Projekt- und Gruppenrolle), `read_only` und den Ordnern des Profils, die schon damit synchronisieren. Grundlage für die Auswahl in der GUI (F4).
  - `synk credential get` beantwortet git das Credential-Protokoll: Für `protocol`/`host` des Profilkontos (und passenden Benutzernamen aus der URL) gibt es Benutzername und gültiges Token aus. Bei OAuth-Tokens ist der Benutzername `oauth2`, so verlangt es GitLab für git. Für alles andere schweigt es, git scheitert dann ohne Rückfrage. `store`/`erase` werden ignoriert, synk verwaltet seine Tokens selbst. Das gilt auch für git-lfs.
  - Alle git-Aufrufe von synk laufen mit `GIT_TERMINAL_PROMPT=0`, leerem `GIT_ASKPASS`/`SSH_ASKPASS` und `GCM_INTERACTIVE=never`: synk läuft unbeaufsichtigt und darf nie auf eine Eingabe warten.
  - `synk add <gruppe/projekt | https-url> <ordner>`: Ein Projektname wird mit der Instanz des Profilkontos zur URL. `add` verlangt eine Anmeldung für die Instanz, fragt die Rolle im Projekt ab (Projekt- oder Gruppenrolle, das Maximum) und setzt den Benutzernamen in die URL. Autor der Commits ist das GitLab-Konto; die Namen in Konfliktkopien kommen damit aus GitLab. `clone` läuft schon mit dem Credential-Helper (`-c credential.helper=…`). Der Durchlauf prüft die Einstellung bei jedem Lauf.
- **Nur-Lese-Ordner (F14, A12):** Rolle unter Developer → `synk.readOnly=true`. synk committet dort nie und schreibt keine `.gitattributes`. Lokale Änderungen bleiben im Ordner und werden als `read_only_local_changes` gemeldet, als Hinweis, nicht als Problem: Der Ordner bleibt `synced`, denn alles vom Server kommt weiter an. Eingehende Änderungen kommen weiter an; lokal geänderte Dateien werden dabei wie geöffnete Dateien zurückgestellt (6.3). Lokale Commits (z. B. von Hand) werden weder zusammengeführt noch gepusht: `read_only_local_commits` (Problem). Ändert sich die Rolle, den Ordner neu hinzufügen (später: Prüfung bei jedem Login).
- **`.gitattributes` beim Hinzufügen:** Ändert `add` die `.gitattributes` (leeres Repo, neue LFS-Regeln), committet und pusht es sie sofort, bevor Dateien dazukommen. Sonst würden mehrere neue Mitglieder dieselbe Änderung gleichzeitig committen. Scheitert der Push, übernimmt der nächste Durchlauf.
- **Fehler beim Server-Zugriff** werden aus der Ausgabe von git klassifiziert (`plan.ClassifyRemoteError`): `server_unreachable` → Status `offline`, später erneut versuchen. `auth_failed` (Token falsch, abgelaufen, fehlt) und `push_denied` (Rolle, geschützter Zweig) → Status `problem`, der Nutzer muss handeln. `push_denied` wird vor „rejected“ geprüft und nicht wiederholt.
- **Sprache:** Die CLI-Schnittstelle ist englisch (Befehle, Optionen, Hilfetexte, Textausgabe). Übersetzt wird erst in der GUI (DE/EN).
- **Meldungen** im Status sind strukturiert: ein stabiler Code und Parameter (`{"code": "invalid_filename", "path": "...", "reason": "forbidden_char"}`). Die Codes sind Teil der Schnittstelle zur GUI und werden nur rückwärtskompatibel geändert. Die Textausgabe des CLI erzeugt daraus englische Sätze.
- **Protokoll** pro Repo als Datei mit Rotation, technisch und auf Englisch, getrennt von den Meldungen. Umsetzung: `.git/synk/synk.log`. Eine Zeile mit Zeit, Status und Stand plus die Meldungen, nur wenn sich das Ergebnis gegenüber dem letzten Durchlauf ändert. Ab 1 MB wird sie zu `synk.log.1` (eine ältere Datei bleibt).
- **Status ohne Durchlauf:** `synk status [--json]` liest `.git/synk/status.json` jedes Ordners. Eine Pause wirkt sofort auf die Anzeige. Ein Ordner ohne bisherigen Durchlauf hat den Status `unknown`. Das JSON (`{"profile", "watching", "repos": [...]}`) ist die Schnittstelle für die GUI.
- **Pause:** `synk pause|resume [<ordner>...]` setzt bzw. löscht `synk.paused`. `synk remove <ordner>` meldet nur ab, Ordner und Dateien bleiben.
- **Fehler werden klassifiziert:** *vorübergehend* (Netz) → später erneut versuchen, *Nutzer muss handeln* (Konflikt, ungültiger Name, Massenlöschung) → im Status melden, *schwerwiegend* (I6, I7) → anhalten.

## 8. Abhängigkeiten

- Go-Standardbibliothek, so weit wie möglich.
- `github.com/zalando/go-keyring` (Schlüsselbund), ohne cgo: unter macOS über `/usr/bin/security`, unter Windows über die Anmeldeinformationsverwaltung (`danieljoos/wincred`), unter Linux über Secret Service (`godbus/dbus`). `golang.org/x/term` für die verdeckte Token-Eingabe. `fsnotify` ist vorerst nicht nötig (siehe Umsetzung von `watch` in Abschnitt 2).
- `golang.org/x/text` (Unicode-Normalisierung und Groß/Klein-Faltung für Dateinamen) und `golang.org/x/sys` (erweiterte Dateiattribute, z. B. `lastuseddate` unter macOS). Beide vom Go-Team, ohne cgo.
- **`CGO_ENABLED=0`**, damit das Programm für alle Plattformen von einem Rechner aus gebaut werden kann.
- Jede weitere Abhängigkeit braucht einen Grund.

## 9. Tests

- **Unit-Tests** für alle reinen Entscheidungsfunktionen (L7). Sie sind die Mehrheit der Tests.
- **Szenario-Tests** mit echtem Git: ein lokales Bare-Repo als „Server“ (`file://`) und zwei Klone als Nutzer A und B. Damit lassen sich die Abnahmeszenarien A1–A13 ohne GitLab durchspielen. Für LFS-Tests ein lokaler LFS-Transfer (Standalone-Transfer für `file://`, vorher prüfen).
- **GitLab-Tests** gegen eine CE-Instanz im Container, nur für Anmeldung, API und LFS (A14).
- **Plattformtests** laufen in der CI auf macOS und Windows (z. B. GitHub Actions oder GitLab Runner).

## 10. Bauen und Verteilen

**Bauen:** Go baut ohne cgo von einem Rechner aus für alle Ziele: `darwin/arm64`, `darwin/amd64`, `windows/amd64` und `windows/arm64`. Automatisiert mit **GoReleaser**.

**Git auf den Rechnern:**
- MVP: Git wird vorausgesetzt.
  - Windows: *Git for Windows*, enthält Git LFS.
  - Mac: Apples Git aus den Xcode Command Line Tools enthält kein LFS. Deshalb Git und Git LFS über Homebrew oder einen eigenen Installer.
  - `synk` prüft beim Start die Versionen und meldet verständlich, was fehlt.
- Später liefert der Installer ein eigenes Git mit (Windows: *MinGit* plus git-lfs, Mac: eigenes Git-Bundle). `synk` nutzt dann bevorzugt dieses.

**Verteilung:**
- MVP / Pilotkunden: **Bauen aus dem Quellcode auf dem Zielrechner** mit `scripts/install.sh` bzw. `scripts/install.ps1` (installieren fehlendes Go und Git LFS ohne Admin-Rechte, prüfen Prüfsummen). Kein Signieren nötig. Siehe [installation.md](installation.md).
- **Entscheidung 2026-12-27: keine Notarisierung, kein bezahltes Apple-Entwicklerkonto** („open source denken“). Zwei Wege, beide in [installation.md](installation.md) Schritt für Schritt:
  - **Selbst bauen** (Standard): `scripts/install.sh --install-prereqs --app` baut synk und die App und legt sie nach `~/Applications`. Lokal gebaut heißt: keine Quarantäne-Markierung, kein Gatekeeper-Dialog. Braucht die Apple-Entwicklerwerkzeuge (`xcode-select --install`) wegen cgo.
  - **Weitergeben:** Wer gebaut hat, gibt die ad hoc signierte App als ZIP weiter. Beim Empfänger einmal „Trotzdem öffnen“ (Systemeinstellungen → Datenschutz & Sicherheit). Die App bringt git-lfs mit (`build_mac.sh` legt das gefundene `git-lfs` nach `Contents/MacOS`, das vorne im `PATH` der App steht); nötig ist dann nur noch Git aus den Apple-Entwicklerwerkzeugen. Gilt für dieselbe Prozessorart wie beim Bauen.
- Später denkbar: Homebrew-Tap und winget (bauen ebenfalls aus dem Quellcode bzw. aus CI-Artefakten), ein Windows-Installer, automatische Aktualisierung. Für Firmen-IT: Verteilung über Softwareverteilung (MDM, Intune), die eigene Signaturen setzen kann.

**GUI (Entscheidung 2026-12-27):** Wails v3 (Go plus die Webansicht des Systems: WebKit auf dem Mac, WebView2 unter Windows). Die Oberfläche ist HTML/CSS/JS ohne npm-Kette, das Go-Programm dahinter ruft nur `synk` auf.
- Eigenes Go-Modul `gui/`, damit die Abhängigkeiten von synk klein bleiben. Die GUI braucht auf dem Mac cgo (WebKit); die Regel `CGO_ENABLED=0` gilt nur für synk. Unter Windows baut die GUI ohne cgo, also auch vom Mac aus.
- Gründe gegen Electron: Die App läuft dauerhaft im Hintergrund (Größe ca. 150–250 MB und Speicherbedarf von Chromium), und Node/npm wären eine zweite Werkzeugkette. Ersatz, falls Wails nicht trägt: Tauri (gleiche HTML-Oberfläche).
- Paket: `Synchronik.app` enthält `Contents/MacOS/synchronik` (GUI) und `Contents/MacOS/synk`. Die GUI findet synk neben sich (sonst `SYNK_BIN` oder `PATH`). Die App hat ein Symbol im Dock bzw. in der Taskleiste (ein Klick öffnet das Hauptfenster) und eines in der Menüleiste bzw. im Infobereich (Kurzübersicht). Schließen des Fensters beendet die App nicht. Bauen: `gui/build_mac.sh`.
- Symbole: Quelle `gui/app-icon/git-cloud-icon-gold.svg`. `gui/app-icon/make_icons.sh` erzeugt daraus `gui/icons/` (App-Symbol mit Rand, `.icns`, Vorlage für die Menüleiste: schwarz auf transparent, macOS färbt sie für hell/dunkel). Die erzeugten Dateien sind eingecheckt, damit das Bauen ohne Bildwerkzeuge geht.
- Die GUI startet `synk watch` für ihr Profil, falls keiner läuft und das Profil Ordner hat, und beendet ihn beim Beenden der App.
- Die Seiten liegen in `gui/frontend/` und werden mit `application.BundledAssetFileServer` ausgeliefert: Nur dieser liefert auch die Wails-Laufzeit `/wails/runtime.js`, ohne die keine Seite Daten bekommt. Wails nimmt den Ordner mit `index.html` als Wurzel, die Adresse ist also `/index.html`. Ein Test (`gui/assets_test.go`) prüft beides.
- Aus dem Finder gestartete Apps bekommen nur einen minimalen `PATH`. Die GUI ergänzt ihn für synk und git um den eigenen Programmordner, `~/.local/bin`, `/opt/homebrew/bin` und `/usr/local/bin`, damit z. B. git-lfs gefunden wird.
- Aufbau des Hauptfensters: Seitenleiste mit Übersicht, Aktivität, Verlauf, Versionen, Einstellungen, den Ordnern und dem Konto. Ohne Anmeldung bzw. ohne Ordner führt das Fenster durch Anmelden und Ordnerwahl. Die Seiten lassen sich über die Adresse öffnen (`#pick`, `#login`, `#folder=<pfad>`), z. B. für Bildschirmfotos mit Beispieldaten.
- `synk add` prüft vor dem Klonen, ob Git LFS da ist, und entfernt bei einem Fehler den angelegten Ordner wieder (er war leer, nichts darin gehört dem Nutzer), damit ein zweiter Versuch geht. `synk repos` lässt Projekte weg, die zur Löschung vorgemerkt sind.
- git-lfs steckt im Mac-Paket (siehe Verteilung). Unter Windows bringt Git for Windows es mit; später ggf. MinGit mit git-lfs im Paket.

**Signieren:** Mac nur ad hoc (`codesign -s -`, nötig für Apple-Chips, kostenlos). Keine Developer ID, keine Notarisierung (Entscheidung oben). Windows: offen; lokal gebaut gibt es keine SmartScreen-Warnung, für weitergegebene Programme wäre eine Code-Signatur nötig oder ein einmaliges „Trotzdem ausführen“.
