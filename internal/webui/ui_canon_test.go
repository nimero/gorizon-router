package webui_test

import (
	"regexp"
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
	"keys.js",
	"providers.js",
	"providers-modal.js",
	"twofactor.js",
	"usage.js",
	"backup.js",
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

// The retired helpers and the patterns they stood for must not come back.
func TestRetiredPatternsStayOut(t *testing.T) {
	if source := readAsset(t, "web/js/ui.js"); strings.Contains(source, "twoStepButton") {
		t.Error("ui.js still exports twoStepButton, armConfirm replaces it")
	}
	for _, name := range migratedViews {
		source := readView(t, name)
		if strings.Contains(source, "drawerForm('") {
			t.Errorf("%s passes a label to drawerForm, use drawerForm({ editing })", name)
		}
		if strings.Contains(source, "setTimeout(") {
			t.Errorf("%s starts its own timer, move it into a ui.js helper", name)
		}
	}
}

// Any button the toolbar creates must read ADD, not NEW, ISSUE or CREATE.
func TestToolbarAddButtonsUseTheAddLabels(t *testing.T) {
	source := readAsset(t, "web/index.html")
	lines := strings.Split(source, "\n")
	for index, line := range lines {
		if !strings.Contains(line, "[ + ") {
			continue
		}
		if !strings.Contains(line, `data-i18n="`) {
			t.Errorf("line %d has no translation key: %s", index+1, strings.TrimSpace(line))
			continue
		}
		if !strings.Contains(line, ".add\"") {
			t.Errorf("line %d uses a key that is not *.add: %s", index+1, strings.TrimSpace(line))
		}
	}
}

// i18nKeys collects the message keys of one language block.
func i18nKeys(t *testing.T, source, from, to string) map[string]bool {
	t.Helper()
	start := strings.Index(source, from)
	if start < 0 {
		t.Fatalf("i18n block %q not found", from)
	}
	end := strings.Index(source[start:], to)
	if end < 0 {
		t.Fatalf("i18n block end %q not found", to)
	}
	block := source[start : start+end]
	keys := map[string]bool{}
	for _, match := range i18nKeyPattern.FindAllStringSubmatch(block, -1) {
		keys[match[1]] = true
	}
	return keys
}

var i18nKeyPattern = regexp.MustCompile(`'([A-Za-z0-9_.-]+)':`)

// A message that exists in one language only renders as a raw key for half the
// audience.
func TestEveryMessageExistsInBothLanguages(t *testing.T) {
	source := readAsset(t, "web/js/i18n.js")
	en := i18nKeys(t, source, "  en: {", "  ru: {")
	ru := i18nKeys(t, source, "  ru: {", "const dict")
	if len(en) == 0 || len(ru) == 0 {
		t.Fatalf("parsed %d english and %d russian keys", len(en), len(ru))
	}
	for key := range en {
		if !ru[key] {
			t.Errorf("key %q exists only in english", key)
		}
	}
	for key := range ru {
		if !en[key] {
			t.Errorf("key %q exists only in russian", key)
		}
	}
}

// The action menu and drawer internals stay private to ui.js: a tab that
// reaches into them would bypass the canon.
func TestUIOffersOnlyTheCanonSurface(t *testing.T) {
	source := readAsset(t, "web/js/ui.js")
	for _, name := range []string{
		"drawerReturnFocus", "drawerOnClose", "noticeTimers", "searchValue",
		"mountedActionMenu", "mountedActionMenuToggle", "openActionMenu",
		"closeActionMenu", "onActionMenuOutside", "onActionMenuKey",
		"onActionMenuClose", "positionActionMenu", "showNoticeMessage",
	} {
		if strings.Contains(source, "export let "+name) ||
			strings.Contains(source, "export function "+name) ||
			strings.Contains(source, "export const "+name) {
			t.Errorf("ui.js exports %s, keep it private", name)
		}
	}
}

var confirmLabelPattern = regexp.MustCompile(`confirmLabel: t\('([^']+)'\)`)

// A dangerous action asks with the shared wording, so the operator never reads
// a one-off sentence for the same risk.
func TestDangerousActionsUseTheSharedConfirm(t *testing.T) {
	allowed := map[string]bool{"common.confirmDelete": true, "common.confirmReplace": true, "common.confirmOverwrite": true}
	for _, name := range migratedViews {
		for _, match := range confirmLabelPattern.FindAllStringSubmatch(readView(t, name), -1) {
			if !allowed[match[1]] {
				t.Errorf("%s confirms with %q, use common.confirmDelete", name, match[1])
			}
		}
	}
}
