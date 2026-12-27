package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/dock"
)

// Synk runs the synk command line program. It is bound to the frontend as a service:
// JavaScript calls e.g. "main.Synk.Status".
type Synk struct {
	bin      string
	app      *application.App
	showMain func()
	// onLanguage updates the texts the Go side shows (menu, dialogs) after a change.
	onLanguage func(lang string)

	dock *dock.DockService

	mu    sync.Mutex
	watch *exec.Cmd // "synk watch" started by the app
	login *exec.Cmd // running "synk login"
}

// NewSynk finds the synk program: SYNK_BIN, next to the app executable (inside the
// app bundle), or on the PATH.
func NewSynk() *Synk {
	extendPath()
	name := "synk"
	if runtime.GOOS == "windows" {
		name = "synk.exe"
	}
	if b := os.Getenv("SYNK_BIN"); b != "" {
		return &Synk{bin: b}
	}
	if exe, err := os.Executable(); err == nil {
		if p := filepath.Join(filepath.Dir(exe), name); fileExists(p) {
			return &Synk{bin: p}
		}
	}
	if p, err := exec.LookPath(name); err == nil {
		return &Synk{bin: p}
	}
	return &Synk{bin: name}
}

// extendPath adds the usual places of git and git-lfs to PATH. Apps started from Finder
// get a minimal PATH (/usr/bin:/bin:…) and would not find a git-lfs installed with
// Homebrew or into ~/.local/bin. The app's own folder comes first: later the bundle
// brings its own git-lfs.
func extendPath() {
	if runtime.GOOS == "windows" {
		return
	}
	var dirs []string
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Dir(exe))
	}
	dirs = append(dirs, os.Getenv("PATH"))
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".local", "bin"), filepath.Join(home, "bin"))
	}
	dirs = append(dirs, "/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin", "/usr/sbin", "/sbin")
	seen := map[string]bool{}
	var keep []string
	for _, d := range filepath.SplitList(strings.Join(dirs, string(filepath.ListSeparator))) {
		if d != "" && !seen[d] {
			seen[d] = true
			keep = append(keep, d)
		}
	}
	os.Setenv("PATH", strings.Join(keep, string(filepath.ListSeparator)))
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// Message is a status message of synk (code, path, detail, params).
type Message struct {
	Code   string            `json:"code"`
	Path   string            `json:"path,omitempty"`
	Detail string            `json:"detail,omitempty"`
	Params map[string]string `json:"params,omitempty"`
}

// RepoStatus is the last result of a folder.
type RepoStatus struct {
	Repo     string    `json:"repo"`
	Status   string    `json:"status"`
	Head     string    `json:"head,omitempty"`
	Time     time.Time `json:"time"`
	Messages []Message `json:"messages,omitempty"`
	ReadOnly bool      `json:"read_only,omitempty"`
}

// Account is a GitLab login of the profile.
type Account struct {
	URL      string `json:"url"`
	Username string `json:"username"`
	Name     string `json:"name"`
}

// StatusOutput is "synk status --json".
type StatusOutput struct {
	Profile   string            `json:"profile"`
	Watching  bool              `json:"watching"`
	Accounts  []Account         `json:"accounts"`
	OAuthApps map[string]string `json:"oauth_apps,omitempty"`
	Repos     []RepoStatus      `json:"repos"`
}

// PendingFile is one entry of "synk pending --json".
type PendingFile struct {
	Repo    string    `json:"repo"`
	Path    string    `json:"path"`
	State   string    `json:"state"`
	ReadyAt time.Time `json:"ready_at,omitzero"`
}

func (s *Synk) run(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, s.bin, args...)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	if err != nil && out.Len() == 0 {
		return nil, fmt.Errorf("synk %v: %v: %s", args, err, bytes.TrimSpace(errOut.Bytes()))
	}
	return out.Bytes(), nil // synk exits 1 when a folder is not synced; the JSON is still valid
}

// Status returns the state of all folders of the profile.
func (s *Synk) Status() (StatusOutput, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var st StatusOutput
	out, err := s.run(ctx, "status", "--json")
	if err != nil {
		return st, err
	}
	err = json.Unmarshal(out, &st)
	return st, err
}

// Pending lists local changes that have not reached the server yet.
func (s *Synk) Pending() ([]PendingFile, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, err := s.run(ctx, "pending", "--json")
	if err != nil {
		return nil, err
	}
	var repos []struct {
		Repo  string        `json:"repo"`
		Files []PendingFile `json:"files"`
	}
	if err := json.Unmarshal(out, &repos); err != nil {
		return nil, err
	}
	var files []PendingFile
	for _, r := range repos {
		for _, f := range r.Files {
			f.Repo = r.Repo
			files = append(files, f)
		}
	}
	return files, nil
}

// Log returns the activity (synk log --json) of all folders or of one, newest first.
// The entries are passed on as synk writes them.
func (s *Synk) Log(folder string, limit int) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	args := []string{"log", "--json", "--limit", strconv.Itoa(limit)}
	if folder != "" {
		args = append(args, folder)
	}
	out, err := s.run(ctx, args...)
	if err != nil {
		return nil, err
	}
	if !json.Valid(out) {
		return nil, fmt.Errorf("synk log: no valid answer")
	}
	return json.RawMessage(out), nil
}

// PushNow sends all local changes without waiting for the quiet time.
func (s *Synk) PushNow() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	_, err := s.run(ctx, "push")
	return err
}

// SetPaused pauses or resumes all folders.
func (s *Synk) SetPaused(paused bool) error {
	verb := "resume"
	if paused {
		verb = "pause"
	}
	_, err := s.run(context.Background(), verb)
	return err
}

// SyncFolder runs a sync pass for one folder now.
func (s *Synk) SyncFolder(folder string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	_, err := s.run(ctx, "sync", folder)
	return err
}

// PushFolder sends the local changes of one folder now, without waiting for the quiet time.
func (s *Synk) PushFolder(folder string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	_, err := s.run(ctx, "push", folder)
	return err
}

// SetFolderPaused pauses or resumes one folder.
func (s *Synk) SetFolderPaused(folder string, paused bool) error {
	verb := "resume"
	if paused {
		verb = "pause"
	}
	_, err := s.run(context.Background(), verb, folder)
	return err
}

// Deletions confirms ("confirm") or reverts ("revert") the held-back deletions of a folder.
func (s *Synk) Deletions(folder, action string) error {
	if action != "confirm" && action != "revert" {
		return fmt.Errorf("unknown action %q", action)
	}
	_, err := s.strict(context.Background(), "deletions", "--"+action, folder)
	return err
}

// Conflicts returns the next decision per file of all folders (synk conflicts --json).
func (s *Synk) Conflicts() (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := s.run(ctx, "conflicts", "--json")
	if err != nil {
		return nil, err
	}
	if !json.Valid(out) {
		return nil, fmt.Errorf("synk conflicts: no valid answer")
	}
	return out, nil
}

// Resolve carries out the decision for the next conflict of a file: keep "accepted",
// "other" or "both". The folder is synchronized right after, in the background, so the
// others get it; the call returns as soon as the decision is committed.
func (s *Synk) Resolve(folder, file, keep string) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if _, err := s.strict(ctx, "resolve", folder, file, "--keep", keep); err != nil {
		return err
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		_, _ = s.run(ctx, "sync", folder)
		s.UpdateBadge()
	}()
	return nil
}

// Notification is an entry of "synk notifications --json" (only what the badge needs;
// the page gets the raw JSON).
type Notification struct {
	ID      string `json:"id"`
	Repo    string `json:"repo"`
	Ignored bool   `json:"ignored"`
}

// Notifications lists the notifications of all folders, newest first, and updates the badge.
func (s *Synk) Notifications() (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, err := s.run(ctx, "notifications", "--json")
	if err != nil {
		return nil, err
	}
	if !json.Valid(out) {
		return nil, fmt.Errorf("synk notifications: no valid answer")
	}
	s.setBadge(out)
	return out, nil
}

// Ignore sets notifications aside (all of them if ids is empty); they stay listed.
func (s *Synk) Ignore(ids []string) error {
	args := []string{"notifications"}
	if len(ids) == 0 {
		args = append(args, "--ignore-all")
	}
	for _, id := range ids {
		args = append(args, "--ignore", id)
	}
	_, err := s.strict(context.Background(), args...)
	s.UpdateBadge()
	return err
}

// UpdateBadge shows the number of open notifications on the app icon (none: no badge).
func (s *Synk) UpdateBadge() {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if out, err := s.run(ctx, "notifications", "--json"); err == nil {
		s.setBadge(out)
	}
}

func (s *Synk) setBadge(out []byte) {
	var list []Notification
	if s.dock == nil || json.Unmarshal(out, &list) != nil {
		return
	}
	n := 0
	for _, x := range list {
		if !x.Ignored {
			n++
		}
	}
	if n == 0 {
		_ = s.dock.RemoveBadge()
		return
	}
	_ = s.dock.SetBadge(strconv.Itoa(n))
}

// Settings returns the settings of all folders (synk settings --json).
func (s *Synk) Settings() (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, err := s.run(ctx, "settings", "--json")
	if err != nil {
		return nil, err
	}
	if !json.Valid(out) {
		return nil, fmt.Errorf("synk settings: no valid answer")
	}
	return out, nil
}

// SetSetting changes a setting of one folder, or of all folders if folder is "".
func (s *Synk) SetSetting(folder, name, value string) error {
	args := []string{"settings", "--set", name + "=" + value}
	if folder != "" {
		args = append(args, folder)
	}
	_, err := s.strict(context.Background(), args...)
	return err
}

// OpenFile opens a file with its default program.
func (s *Synk) OpenFile(path string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", path).Start()
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", path).Start()
	}
	return exec.Command("xdg-open", path).Start()
}

// RevealFile shows a file selected in Finder or Explorer.
func (s *Synk) RevealFile(path string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", "-R", path).Start()
	case "windows":
		return exec.Command("explorer", "/select,"+path).Start()
	}
	return exec.Command("xdg-open", filepath.Dir(path)).Start()
}

// RemoveFolder stops synchronizing a folder; the folder and its files stay.
func (s *Synk) RemoveFolder(folder string) error {
	_, err := s.strict(context.Background(), "remove", folder)
	return err
}

// strict runs synk and fails on any non-zero exit, with synk's message as error.
func (s *Synk) strict(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, s.bin, args...)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(errOut.String()), "synk: "))
		if msg == "" {
			msg = err.Error()
		}
		return nil, errors.New(msg)
	}
	return out.Bytes(), nil
}

// OpenFolder shows a folder in Finder or Explorer.
func (s *Synk) OpenFolder(path string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", path).Start()
	case "windows":
		return exec.Command("explorer", path).Start()
	}
	return exec.Command("xdg-open", path).Start()
}

// EnsureWatch starts "synk watch" for the profile unless one is running already
// (started by this app or by someone else, e.g. a terminal).
func (s *Synk) EnsureWatch() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.watch != nil && s.watch.ProcessState == nil {
		return
	}
	if st, err := s.Status(); err != nil || st.Watching || len(st.Repos) == 0 {
		return
	}
	cmd := exec.Command(s.bin, "watch")
	if err := cmd.Start(); err != nil {
		return
	}
	s.watch = cmd
	go cmd.Wait()
}

// StopWatch ends the "synk watch" started by the app; it finishes its current pass.
func (s *Synk) StopWatch() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.watch != nil && s.watch.ProcessState == nil {
		stopGracefully(s.watch)
	}
}

// Defaults are the suggestions of the setup screens.
type Defaults struct {
	URL      string `json:"url"`
	ClientID string `json:"client_id"` // from an invitation (later) or SYNK_CLIENT_ID
	Folder   string `json:"folder"`    // where new folders go
	Home     string `json:"home"`      // to show folders as "~/…"
}

// Defaults returns the suggestions for login and folder selection.
func (s *Synk) Defaults() Defaults {
	home, _ := os.UserHomeDir()
	// Location for new folders: chosen in the settings, else SYNCHRONIK_FOLDER (test apps),
	// else ~/Synchronik.
	d := Defaults{URL: "https://gitlab.com", ClientID: os.Getenv("SYNK_CLIENT_ID"), Folder: loadPrefs().Folder, Home: home}
	if d.Folder == "" {
		d.Folder = os.Getenv("SYNCHRONIK_FOLDER")
	}
	if d.Folder == "" {
		d.Folder = filepath.Join(home, "Synchronik")
	}
	return d
}

// LoginEvent is one line of "synk login --json".
type LoginEvent struct {
	Event                   string    `json:"event"`
	URL                     string    `json:"url,omitempty"`
	UserCode                string    `json:"user_code,omitempty"`
	VerificationURIComplete string    `json:"verification_uri_complete,omitempty"`
	ExpiresAt               time.Time `json:"expires_at,omitzero"`
	Username                string    `json:"username,omitempty"`
	Name                    string    `json:"name,omitempty"`
	Code                    string    `json:"code,omitempty"`
	Message                 string    `json:"message,omitempty"`
}

// Login runs "synk login" in the browser. While waiting it emits the event "login:code"
// with the code to show; it returns the last event ("logged_in" or "error").
func (s *Synk) Login(url, clientID string) (LoginEvent, error) {
	args := []string{"login", "--json"}
	if clientID = strings.TrimSpace(clientID); clientID != "" {
		args = append(args, "--client-id", clientID)
	}
	args = append(args, strings.TrimSpace(url))
	cmd := exec.Command(s.bin, args...)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return LoginEvent{}, err
	}
	var errOut bytes.Buffer
	cmd.Stderr = &errOut
	if err := cmd.Start(); err != nil {
		return LoginEvent{}, err
	}
	s.mu.Lock()
	s.login = cmd
	s.mu.Unlock()
	var last LoginEvent
	sc := bufio.NewScanner(out)
	for sc.Scan() {
		var ev LoginEvent
		if json.Unmarshal(sc.Bytes(), &ev) != nil {
			continue
		}
		last = ev
		if ev.Event == "code" && s.app != nil {
			s.app.Event.Emit("login:code", ev)
		}
	}
	cmd.Wait()
	s.mu.Lock()
	s.login = nil
	s.mu.Unlock()
	if last.Event == "" {
		return LoginEvent{Event: "error", Code: "cancelled", Message: strings.TrimSpace(errOut.String())}, nil
	}
	return last, nil
}

// CancelLogin stops a running login.
func (s *Synk) CancelLogin() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.login != nil && s.login.Process != nil {
		_ = s.login.Process.Kill()
	}
}

// Logout removes the login of an instance.
func (s *Synk) Logout(url string) error {
	_, err := s.run(context.Background(), "logout", url)
	return err
}

// Project is a repository the user may synchronize.
type Project struct {
	Path     string   `json:"path"`
	Name     string   `json:"name"`
	Role     string   `json:"role"`
	ReadOnly bool     `json:"read_only"`
	Folders  []string `json:"folders,omitempty"`
}

// AccountProjects are the repositories of one login.
type AccountProjects struct {
	URL      string    `json:"url"`
	Username string    `json:"username"`
	Error    string    `json:"error,omitempty"`
	Repos    []Project `json:"repos"`
}

// Repos lists the repositories of the profile's logins.
func (s *Synk) Repos() ([]AccountProjects, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	out, err := s.run(ctx, "repos", "--json")
	if err != nil {
		return nil, err
	}
	var r struct {
		Accounts []AccountProjects `json:"accounts"`
	}
	err = json.Unmarshal(out, &r)
	return r.Accounts, err
}

// FolderName suggests the local folder name of a repository ("group/Kunden" → "Kunden").
func (s *Synk) FolderName(project string) string {
	return path.Base(project)
}

// Add clones a repository into a new folder and registers it.
func (s *Synk) Add(project, dir string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	cmd := exec.CommandContext(ctx, s.bin, "add", project, dir)
	var errOut bytes.Buffer
	cmd.Stderr = &errOut
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(errOut.String()), "synk: "))
		if msg == "" {
			msg = err.Error()
		}
		return errors.New(msg)
	}
	return nil
}

// ChooseFolder lets the user pick a folder.
func (s *Synk) ChooseFolder(start string) (string, error) {
	return s.app.Dialog.OpenFile().
		SetTitle(tr(s.Language(), "Ablageort wählen", "Choose location")).
		CanChooseDirectories(true).
		CanChooseFiles(false).
		CanCreateDirectories(true).
		SetDirectory(start).
		PromptForSingleSelection()
}

// ShowMain opens the main window (from the menu bar overview).
func (s *Synk) ShowMain() {
	if s.showMain != nil {
		s.showMain()
	}
}

// trayLabel is the short text next to the icon: nothing when all is well.
func trayLabel(st StatusOutput) string {
	conflicts, problems, pending := 0, 0, 0
	for _, r := range st.Repos {
		switch r.Status {
		case "conflict":
			conflicts++
		case "problem", "error", "history_rewritten":
			problems++
		case "pending":
			pending++
		}
	}
	switch {
	case conflicts+problems > 0:
		return "!" + strconv.Itoa(conflicts+problems)
	case pending > 0:
		return "↑"
	}
	return ""
}
