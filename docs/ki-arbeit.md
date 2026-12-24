# Synchronik – Arbeiten mit KI

Stand: 2026-12-24. Ergänzt [spezifikation.md](spezifikation.md) (F25–F28, F31–F33) und [architektur.md](architektur.md) (L9).

Dieses Kapitel beschreibt, wie KI-Agenten (z. B. Claude Code) mit Synchronik-Ablagen arbeiten sollen: lokal neben einem Menschen, im Team und in der Cloud. Grundgedanke: **Die KI arbeitet in ihrem eigenen Bereich, ein Mensch entscheidet, was in den Hauptstand kommt.**

## 1. Warum Git die richtige Grundlage für KI ist

- **KI-Werkzeuge beherrschen Git von Haus aus:** Geschichte lesen, Fassungen vergleichen, Zweige anlegen, zusammenführen, Konflikte in Textdateien lösen.
- **Die Geschichte ist Wissen.** Eine KI kann nachsehen, wann sich was geändert hat:

| Frage | Git |
|---|---|
| Was hat sich seit letzter Woche geändert? | `git log --since="1 week ago" --stat`, `git diff` |
| Wer hat diesen Absatz wann geschrieben? | `git blame <datei>` |
| Wann ist ein bestimmter Text hinzugekommen oder verschwunden? | `git log -S "<text>"` |
| Wie hieß die Datei früher? | `git log --follow <datei>` |
| Wie sah alles beim Meilenstein X aus? | `git show <tag>:<datei>`, `git diff <tag>` |

- **Jede Änderung ist zuordenbar und einzeln zurücknehmbar.**
- **Getrennte Arbeitsbereiche** (Zweige, Worktrees) verhindern, dass sich Mensch und KI gegenseitig Dateien unter den Händen verändern.

**Tipp:** Für Ablagen, in denen KI viel mit der Geschichte arbeitet, die Ablage mit `synk add --full-history` einrichten (F31). Sonst lösen inhaltliche Fragen an die Geschichte viele einzelne Downloads aus.

## 2. Eigene Identität für die KI

Die KI sollte nicht unter dem Konto des Menschen arbeiten, sondern ein **eigenes GitLab-Konto** erhalten (z. B. `claude-clara` oder `ki-vertrieb`).

- **Nachvollziehbar:** In der Geschichte steht, was die KI geändert hat und was der Mensch.
- **Begrenzt:** Das Konto bekommt nur Zugriff auf die Ablagen, an denen die KI arbeiten soll.
- **Kontrolliert:** Mit **geschützten Zweigen** (in der CE enthalten) wird festgelegt, dass die KI nicht direkt in den Standardzweig schreiben darf. Sie arbeitet nur in Zweigen mit dem Präfix `ki/`. In den Hauptstand kommt ihre Arbeit nur über eine Freigabe-Anfrage, die ein Mensch annimmt.

Alternativ zu einem eigenen Konto kommen projektbezogene Zugangstoken in Frage. Ob sie in der eingesetzten GitLab-Edition und -Version verfügbar sind, ist vorher zu prüfen.

Ein zusätzliches Konto kostet auf einem eigenen GitLab-Server nichts.

## 3. Lokal: KI im Worktree neben dem Menschen

Der Mensch arbeitet im synchronisierten Ordner, synk sichert und verteilt. Die KI arbeitet **parallel in einem Worktree außerhalb dieses Ordners**:

```
/Users/clara/Vault          ← Synchronik, Standardzweig, hier arbeitet Clara
/Users/clara/Vault-ki       ← Worktree, Zweig ki/verknuepfen, hier arbeitet die KI
```

**Ablauf:**

```
cd /Users/clara/Vault
git worktree add ../Vault-ki -b ki/verknuepfen     # Arbeitsbereich für die KI
# … KI arbeitet in ../Vault-ki, committet mit eigenen Nachrichten …
git -C ../Vault-ki push -u origin ki/verknuepfen  # Arbeit sichern
# Freigabe-Anfrage in GitLab öffnen, Mensch prüft und nimmt an
git worktree remove ../Vault-ki                   # aufräumen
```

**Eigenschaften:**
- synk synchronisiert den Hauptordner ungestört weiter. Der Worktree teilt sich das Git-Verzeichnis, die KI sieht also frische Änderungen der Kollegen, sobald synk sie geholt hat (`git merge` bzw. `git rebase` auf `origin/<standardzweig>` im Worktree).
- **Der Worktree muss außerhalb des synchronisierten Ordners liegen.** Unterordner mit eigenem `.git` sichert synk nicht, sondern meldet sie (L9).
- Fehlende Inhalte (partieller Clone, LFS) lädt der Worktree bei Bedarf nach, über den Credential-Helper von synk.
- Konflikte beim Zusammenführen löst die KI selbst. Bei Textdateien kann sie das gut.

**Kleine Änderungen ohne Worktree:** Für kurze Aufgaben darf die KI auch direkt im synchronisierten Ordner arbeiten. synk sichert ihre Änderungen nach der Ruhezeit oder übernimmt ihre eigenen Commits unverändert (F28). Gleichzeitige Änderungen an verschiedenen Stellen derselben Textdatei werden zusammengeführt. Für größere Umbauten ist der Worktree der bessere Weg.

## 4. In der Cloud: KI in einer VM

Ein Agent in der Cloud braucht weder Synchronik noch einen Desktop:

```
git clone --filter=blob:none https://ki-vertrieb@gitlab.example.de/firma/vertrieb.git
cd vertrieb
git switch -c ki/quartalsbericht
# … arbeiten, committen …
git push -u origin ki/quartalsbericht
# Freigabe-Anfrage öffnen (GitLab-API oder glab)
```

- Zugang über das eigene Konto der KI bzw. ein Token mit Rechten nur auf diese Ablage.
- Das Ergebnis erreicht die Menschen erst nach der Freigabe. Danach holt synk es auf alle Rechner.
- Für Agenten, die dauerhaft in einer VM laufen und eine Ablage aktuell halten sollen, ist später synk für Linux geplant (F32).

## 5. Im Team: KI mit Freigabe

Für gemeinsame Ablagen (Qualitätshandbuch, Wissensdatenbank, Vorlagen) gilt dieselbe Regel:

1. Die KI arbeitet in einem `ki/…`-Zweig, lokal im Worktree oder in der Cloud.
2. Sie öffnet eine Freigabe-Anfrage mit einer Beschreibung, was sie warum geändert hat.
3. Die verantwortliche Person prüft die Änderungen zeilengenau, kommentiert, lässt nachbessern oder nimmt an.
4. Erst dann sehen alle das Ergebnis, synk verteilt es.

## 6. Regeln für Agenten (Kurzfassung zum Mitgeben)

Diese Regeln lassen sich einem Agenten als Anweisung mitgeben, z. B. in einer `CLAUDE.md` im Repo:

- Arbeite nicht direkt im Standardzweig. Lege für jede Aufgabe einen Worktree mit einem Zweig `ki/<aufgabe>` außerhalb des synchronisierten Ordners an.
- Committe in kleinen, sinnvollen Schritten mit aussagekräftigen Nachrichten.
- Schreibe nie Geschichte um, die schon auf dem Server liegt (kein `push --force`, kein Rebase veröffentlichter Commits).
- Lösche keine fremden Sperren (`.git/index.lock`) und brich keine laufenden Git-Vorgänge ab.
- Nutze die Geschichte (`git log`, `git blame`, `git log -S`), um Zusammenhänge zu verstehen, bevor du änderst.
- Bringe Ergebnisse über eine Freigabe-Anfrage in den Hauptstand, nicht durch direktes Zusammenführen, sofern nicht ausdrücklich anders vereinbart.
- Räume den Worktree nach Abschluss auf.
