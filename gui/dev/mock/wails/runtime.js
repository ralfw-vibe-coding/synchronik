// Fake Wails runtime with sample data: look at gui/frontend in a browser (gui/dev/ui_shots.sh).
const now = Date.now(), H = 3600000, R = "/Users/anna/Synchronik/";
const ago = ms => new Date(now - ms).toISOString();
const st = { profile: "anna", watching: true, accounts: [{ url: "https://gitlab.com", username: "anna.berger", name: "Anna Berger" }],
  repos: [
    { repo: R + "synk-test", status: "error", head: "a", time: ago(40000), messages: [{ code: "git_error", detail: "git --literal-pathspecs add -A --pathspec-from-file=- --pathspec-file-nul: exit 128: fatal: something went wrong in /Users/anna/Synchronik/synk-test" }] },
    { repo: R + "Kunden mit einem sehr langen Ordnernamen", status: "pending", head: "b", time: ago(300000), messages: [{ code: "waiting_for_quiet_time", detail: "2" }] },
    { repo: R + "Marketing", status: "conflict", head: "c", time: ago(900000), messages: [{ code: "conflict_copy_open", path: "Flyer Herbst (Konflikt Anna 2026-12-26).indd", detail: "Flyer Herbst.indd" }] },
    { repo: R + "Buchhaltung", status: "problem", head: "d", time: ago(90000), messages: [{ code: "deletions_held", detail: "84" }] },
    { repo: R + "Geschäftsführung", status: "synced", head: "e", time: ago(60000), read_only: true, messages: [{ code: "read_only_local_changes", detail: "1" }] },
  ] };
const pend = [
  { repo: st.repos[1].repo, path: "Angebote/2026/Angebot Müller GmbH – überarbeitete Fassung mit langem Namen.docx", state: "waiting", ready_at: new Date(now + 100000).toISOString() },
  { repo: st.repos[1].repo, path: "Notizen.txt", state: "ready" },
  { repo: st.repos[4].repo, path: "Protokoll.docx", state: "blocked", reason: "read_only_local_changes" },
];
const log = [
  { repo: R + "Kunden mit einem sehr langen Ordnernamen", commit: "1", time: ago(0.05 * H), author: "Anna Berger", kind: "changes", subject: "synk: 1 modified", pushed: false, files: [{ change: "modified", path: "Angebote/Angebot Müller.docx" }], files_total: 1 },
  { repo: R + "Marketing", commit: "2", time: ago(0.3 * H), author: "Balin", kind: "conflict", conflicts: 1, merge: true, pushed: true, files: [], files_total: 0 },
  { repo: R + "Marketing", commit: "3", time: ago(0.5 * H), author: "Balin", kind: "changes", pushed: true, files: [{ change: "added", path: "Flyer/Flyer Winter.indd" }, { change: "modified", path: "Flyer/Flyer Herbst.indd" }, { change: "renamed", from: "Logo alt.png", path: "Archiv/Logo alt.png" }, { change: "deleted", path: "Entwurf.txt" }, { change: "added", path: "Fotos/IMG_0001.jpg" }, { change: "added", path: "Fotos/IMG_0002.jpg" }], files_total: 6 },
  { repo: R + "synk-test", commit: "4", time: ago(26 * H), author: "Dwalin Fundin", kind: "deletions", pushed: true, files: [{ change: "deleted", path: "alt/a.txt" }, { change: "deleted", path: "alt/b.txt" }], files_total: 87 },
  { repo: R + "synk-test", commit: "5", time: ago(27 * H), author: "Claude", kind: "", subject: "Add meeting notes for the december planning session", pushed: true, files: [{ change: "added", path: "Notizen/Planung Dezember.md" }, { change: "modified", path: "README.md" }], files_total: 2 },
  { repo: R + "synk-test", commit: "6", time: ago(80 * H), author: "Anna Berger", kind: "changes", subject: "synk: set up .gitattributes", pushed: true, files: [{ change: "added", path: ".gitattributes" }], files_total: 1 },
];
const repos = [{ url: "https://gitlab.com", username: "anna.berger", repos: [
  { path: "beispiel-gmbh/synk-test", name: "beispiel-gmbh / synk-test", role: "Owner", read_only: false, folders: [R + "synk-test"] },
  { path: "beispiel-gmbh/kunden", name: "beispiel-gmbh / Kunden", role: "Developer", read_only: false },
  { path: "beispiel-gmbh/geschaeftsfuehrung", name: "beispiel-gmbh / Geschäftsführung und ein sehr langer Name", role: "Reporter", read_only: true },
  { path: "anna.berger/ablage", name: "Anna Berger / Ablage", role: "Owner", read_only: false },
] }];
const conflicts = [{ repo: R + "Marketing", conflicts: [
  { kind: "versions", path: "Flyer Herbst.indd", cause: "concurrent_edit", more: 1,
    accepted: { path: "Flyer Herbst.indd", author: "Balin Fundin", time: ago(0.3 * 3600000), size: 2483712 },
    other: { path: "Flyer Herbst (conflict 2026-12-26 09-12-40 anna.berger).indd", author: "anna.berger", time: ago(0.4 * 3600000), size: 2511360 } },
  { kind: "deleted", path: "Preise 2027.xlsx",
    accepted: { path: "Preise 2027.xlsx", author: "Anna Berger", time: ago(2 * 3600000), size: 48213 },
    other: { path: "Preise 2027.xlsx", author: "Balin Fundin", time: ago(1.5 * 3600000), deleted: true } },
] }];
st.repos[2].messages.push({ code: "deletion_conflict_open", path: "Preise 2027.xlsx", params: { by: "Balin Fundin" } });
const notes = [
  { id: "5", repo: R + "Marketing", kind: "problem", code: "deletion_conflict_open", path: "Preise 2027.xlsx", params: { by: "Balin Fundin" }, time: ago(0.2 * 3600000), ignored: false },
  { id: "4", repo: R + "Marketing", kind: "changes", author: "Balin Fundin", time: ago(0.3 * 3600000), added: 3, modified: 1, deleted: 1, files_total: 5, files: [{ change: "added", path: "Flyer/Flyer Winter.indd" }], ignored: false },
  { id: "3", repo: R + "Marketing", kind: "problem", code: "conflict_copy_created", path: "Flyer Herbst.indd", detail: "Flyer Herbst (conflict 2026-12-26 09-12-40 anna.berger).indd", time: ago(0.4 * 3600000), ignored: false },
  { id: "2", repo: R + "Buchhaltung", kind: "problem", code: "deletions_held", detail: "84", time: ago(26 * 3600000), ignored: true },
  { id: "1", repo: R + "synk-test", kind: "changes", author: "Dwalin Fundin", time: ago(27 * 3600000), added: 1, files_total: 1, files: [{ change: "added", path: "Notizen/Planung Dezember.md" }], ignored: true },
];
const settings = st.repos.map((r, i) => ({ repo: r.repo, quiet_time: "2m0s", interval: "1m0s", delete_threshold: 50, notify: i === 2 ? "added,deleted" : "none" }));
// ?lang=en shows the English interface.
// Versions page: tree or flat list, chosen per screenshot (?vview=flat).
try { localStorage.setItem("synk.versionsView", new URLSearchParams(location.search).get("vview") || "tree"); } catch {}
const answers = { Language: new URLSearchParams(location.search).get("lang") || "de", Status: st, Notifications: notes, Settings: settings, Pending: pend, Repos: repos, FolderName: "x", Conflicts: conflicts,
  Defaults: { url: "https://gitlab.com", client_id: "", folder: R.slice(0, -1), home: "/Users/anna" },
  Files: { files: [".gitattributes", "Angebote/2026/Angebot Müller GmbH.docx", "Angebote/2026/Angebot Schulz.docx", "Angebote/Vorlagen/Briefkopf.dotx", "Flyer/Flyer Herbst.indd", "Flyer/Bilder/Titel.jpg", "Flyer/Bilder/Rückseite.jpg", "Notizen.txt", "Preise 2027.xlsx"],
    deleted: [{ path: "Angebote/2025/Angebot alt.docx", time: ago(30 * H), author: "Balin Fundin", commit: "d1" }],
    counts: { "Angebote/2026/Angebot Müller GmbH.docx": 2, "Angebote/2026/Angebot Schulz.docx": 5, "Angebote/Vorlagen/Briefkopf.dotx": 1, "Flyer/Flyer Herbst.indd": 7,
      "Flyer/Bilder/Titel.jpg": 1, "Flyer/Bilder/Rückseite.jpg": 3, "Notizen.txt": 12, "Preise 2027.xlsx": 5, "Angebote/2025/Angebot alt.docx": 3 } },
  Versions: [
    { commit: "c5", time: ago(0.5 * H), author: "Anna Berger", change: "modified", path: "Preise 2027.xlsx", blob: "b5", current: true },
    { commit: "c4", time: ago(5 * H), author: "Balin Fundin", change: "modified", path: "Preise 2027.xlsx", blob: "b4" },
    { commit: "c3", time: ago(28 * H), author: "Anna Berger", change: "renamed", from: "Preise.xlsx", path: "Preise 2027.xlsx", blob: "b3" },
    { commit: "c2", time: ago(50 * H), author: "Dwalin Fundin", change: "modified", path: "Preise.xlsx", blob: "b3" },
    { commit: "c1", time: ago(120 * H), author: "Anna Berger", change: "added", path: "Preise.xlsx", blob: "b1" },
  ],
  AppSettings: { language: "de", folder: R.slice(0, -1), autostart: true, autostart_available: true, version: "8578673-dirty", built: "2026-12-27T20:15:00Z" } };
export const Call = { ByName: async (m, ...a) => {
  const k = m.split(".").pop();
  if (k === "Log") return log.filter(e => !a[0] || e.repo === a[0]).slice(0, a[1]);
  return k in answers ? structuredClone(answers[k]) : null;
} };
export const Events = { On: () => {} };
export const Clipboard = { SetText: async () => {} };
