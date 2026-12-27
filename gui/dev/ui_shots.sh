#!/usr/bin/env bash
# Screenshots of gui/frontend with sample data (mock/wails/runtime.js) into /tmp/ui_*.png.
set -euo pipefail
S="$(cd "$(dirname "$0")" && pwd)"
D="$(mktemp -d)"; trap 'kill $PID 2>/dev/null; rm -rf "$D"' EXIT
cp -R "$S/../frontend/." "$D/"; cp -R "$S/mock/wails" "$D/"
(cd "$D" && exec python3 -m http.server 8765 >/dev/null 2>&1) & PID=$!
sleep 1
B=$(find ~/Library/Caches/ms-playwright -name "chrome-headless-shell" -type f | head -1)
shot() { "$B" --headless --disable-gpu --hide-scrollbars --window-size="$2" --virtual-time-budget=4000 --screenshot="/tmp/ui_$1.png" "http://localhost:8765/index.html$3" >/dev/null 2>&1; }
shot overview 900,1000 "?view=main"
shot activity 900,700 "?view=main#activity"
shot folder 900,700 "?view=main#folder=%2FUsers%2Fanna%2FSynchronik%2FKunden%20mit%20einem%20sehr%20langen%20Ordnernamen"
shot readonly 900,700 "?view=main#folder=%2FUsers%2Fanna%2FSynchronik%2FGesch%C3%A4ftsf%C3%BChrung"
shot conflict 900,700 "?view=main#conflict=%2FUsers%2Fanna%2FSynchronik%2FMarketing|Flyer%20Herbst.indd"
shot deleted 900,700 "?view=main#conflict=%2FUsers%2Fanna%2FSynchronik%2FMarketing|Preise%202027.xlsx"
shot notes 900,700 "?view=main#notes"
shot settings 900,800 "?view=main#settings"
shot versions 900,620 "?view=main#versions=%2FUsers%2Fanna%2FSynchronik%2FMarketing|Angebote%2F2026%2FAngebot%20Schulz.docx"
shot versions_tree 900,620 "?view=main#versions=%2FUsers%2Fanna%2FSynchronik%2FMarketing|"
shot versions_flat 900,620 "?view=main&vview=flat#versions=%2FUsers%2Fanna%2FSynchronik%2FMarketing|Angebote%2F2026%2FAngebot%20Schulz.docx"
shot pick 900,620 "?view=main#pick"
shot login 900,620 "?view=main#login"
shot narrow 640,700 "?view=main"
shot pop 380,520 ""
# English interface
shot en_overview 900,1000 "?view=main&lang=en"
shot en_folder 900,700 "?view=main&lang=en#folder=%2FUsers%2Fanna%2FSynchronik%2FKunden%20mit%20einem%20sehr%20langen%20Ordnernamen"
shot en_readonly 900,700 "?view=main&lang=en#folder=%2FUsers%2Fanna%2FSynchronik%2FGesch%C3%A4ftsf%C3%BChrung"
shot en_activity 900,700 "?view=main&lang=en#activity"
shot en_conflict 900,700 "?view=main&lang=en#conflict=%2FUsers%2Fanna%2FSynchronik%2FMarketing|Flyer%20Herbst.indd"
shot en_deleted 900,700 "?view=main&lang=en#conflict=%2FUsers%2Fanna%2FSynchronik%2FMarketing|Preise%202027.xlsx"
shot en_notes 900,700 "?view=main&lang=en#notes"
shot en_settings 900,800 "?view=main&lang=en#settings"
shot en_versions 900,620 "?view=main&lang=en#versions=%2FUsers%2Fanna%2FSynchronik%2FMarketing|Preise%202027.xlsx"
shot en_pick 900,620 "?view=main&lang=en#pick"
shot en_login 900,620 "?view=main&lang=en#login"
shot en_pop 380,520 "?lang=en"
ls /tmp/ui_*.png
