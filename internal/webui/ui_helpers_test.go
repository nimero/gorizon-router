package webui_test

import (
	"strings"
	"testing"
)

// Every tab builds its buttons, badges, tables and numbers from these helpers.
// ui_canon_test.go enforces that no view rolls its own; this test guards the
// helpers themselves so a rename cannot silently disarm that check.
func TestUICanonHelpersExist(t *testing.T) {
	ui := readAsset(t, "web/js/ui.js")
	for _, name := range []string{
		"export function makeButton(",
		"export function armConfirm(",
		"export function statusBadge(",
		"export function toggleSwitch(",
		"export function dataTable(",
		"export function formField(",
		"export function formatMoney(",
		"export function formatMs(",
		"export function formatPercent(",
		"export function joinParts(",
	} {
		if !strings.Contains(ui, name) {
			t.Errorf("ui.js is missing %s", name)
		}
	}
	if !strings.Contains(ui, "return statusBadge(") {
		t.Error("keyStatus must render through statusBadge")
	}
	if !strings.Contains(ui, "armConfirm(button,") {
		t.Error("twoStepButton must go through armConfirm so there is one confirm mechanism")
	}
}
