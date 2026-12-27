package main

import (
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// appMenu is the menu bar of macOS: Synchronik (with Settings…, ⌘,), Edit and Window.
// Wails labels its standard items in English; localize relabels them for German.
type appMenu struct {
	menu     *application.Menu
	settings *application.MenuItem
	original map[*application.MenuItem]string // English labels, to switch back
}

func newAppMenu(showSettings func()) *appMenu {
	m := &appMenu{menu: application.NewMenu(), original: map[*application.MenuItem]string{}}
	sub := m.menu.AddSubmenu("Synchronik")
	sub.AddRole(application.About)
	sub.AddSeparator()
	m.settings = sub.Add("Settings…").SetAccelerator("CmdOrCtrl+,").OnClick(func(*application.Context) { showSettings() })
	sub.AddSeparator()
	sub.AddRole(application.ServicesMenu)
	sub.AddSeparator()
	sub.AddRole(application.Hide)
	sub.AddRole(application.HideOthers)
	sub.AddRole(application.UnHide)
	sub.AddSeparator()
	sub.AddRole(application.Quit)
	m.menu.AddRole(application.EditMenu)
	m.menu.AddRole(application.WindowMenu)
	m.remember(m.menu)
	return m
}

func (m *appMenu) remember(menu *application.Menu) {
	for i := 0; ; i++ {
		it := menu.ItemAt(i)
		if it == nil {
			return
		}
		m.original[it] = it.Label()
		if s := it.GetSubmenu(); s != nil {
			m.remember(s)
		}
	}
}

// localize sets the labels for lang ("de" or "en").
func (m *appMenu) localize(lang string) {
	for it, en := range m.original {
		label := en
		if lang == "de" {
			label = germanMenuLabel(en)
		}
		if label != "" && label != it.Label() {
			it.SetLabel(label)
		}
	}
}

// germanMenuLabel is the macOS wording for Wails' standard menu items; unknown labels
// stay as they are.
func germanMenuLabel(en string) string {
	if de, ok := germanMenu[en]; ok {
		return de
	}
	for _, p := range []struct{ prefix, de string }{{"About ", "Über %s"}, {"Hide ", "%s ausblenden"}, {"Quit ", "%s beenden"}} {
		if name, ok := strings.CutPrefix(en, p.prefix); ok && name != "Others" {
			return strings.Replace(p.de, "%s", name, 1)
		}
	}
	return en
}

var germanMenu = map[string]string{
	"Settings…":             "Einstellungen …",
	"Services":              "Dienste",
	"Hide Others":           "Andere ausblenden",
	"Show All":              "Alle einblenden",
	"Edit":                  "Bearbeiten",
	"Undo":                  "Widerrufen",
	"Redo":                  "Wiederholen",
	"Cut":                   "Ausschneiden",
	"Copy":                  "Kopieren",
	"Paste":                 "Einsetzen",
	"Paste and Match Style": "Einsetzen und Stil anpassen",
	"Delete":                "Löschen",
	"Select All":            "Alles auswählen",
	"Speech":                "Sprachausgabe",
	"Start Speaking":        "Sprachausgabe starten",
	"Stop Speaking":         "Sprachausgabe stoppen",
	"Window":                "Fenster",
	"Minimize":              "Im Dock ablegen",
	"Zoom":                  "Zoomen",
	"Bring All to Front":    "Alle nach vorne bringen",
	"Close":                 "Schließen",
	"Fullscreen":            "Vollbild",
	"Toggle Full Screen":    "Vollbild ein/aus",
}
