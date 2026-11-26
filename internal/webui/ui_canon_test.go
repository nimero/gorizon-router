package webui_test

import (
	"strings"
	"testing"
)

// migratedViews lists the tabs that already follow the canon. Every rule below
// is a hard gate for these files; the list grows with each migrated tab.
var migratedViews = []string{
	"overview.js",
	"logs.js",
	"settings.js",
	"proxies.js",
	"combos.js",
}

func readView(t *testing.T, name string) string {
	t.Helper()
	return readAsset(t, "web/js/views/"+name)
}

func TestMigratedViewsUseSharedHelpers(t *testing.T) {
	for _, name := range migratedViews {
		source := readView(t, name)
		if strings.Contains(source, "twoStepButton(") {
			t.Errorf("%s still uses twoStepButton, use armConfirm", name)
		}
		if strings.Contains(source, "el('button'") || strings.Contains(source, `document.createElement('button')`) {
			t.Errorf("%s builds a raw button, use makeButton", name)
		}
		if strings.Contains(source, "window.confirm") || strings.Contains(source, "alert(") || strings.Contains(source, "prompt(") {
			t.Errorf("%s uses a blocking browser dialog", name)
		}
		if strings.Contains(source, ".style.") {
			t.Errorf("%s sets an inline style, use a class", name)
		}
	}
}

func TestMigratedTablesComeFromDataTable(t *testing.T) {
	for _, name := range migratedViews {
		source := readView(t, name)
		if strings.Contains(source, "grid(") && !strings.Contains(source, "dataTable(") {
			t.Errorf("%s builds its table with grid(), use dataTable", name)
		}
	}
}
