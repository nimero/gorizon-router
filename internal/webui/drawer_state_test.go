package webui_test

import (
	"os"
	"strings"
	"testing"
)

func readAsset(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(raw)
}

// The model picker adds its checkboxes to the drawer body after the baseline
// snapshot and re-renders them on every search. If the snapshot read them, an
// untouched drawer would report unsaved changes.
func TestDrawerSnapshotIgnoresPickerControls(t *testing.T) {
	ui := readAsset(t, "web/js/ui.js")
	if !strings.Contains(ui, `hasAttribute('data-dirty-ignore')`) {
		t.Error("drawerFormState must skip controls marked data-dirty-ignore")
	}

	keys := readAsset(t, "web/js/views/keys.js")
	if !strings.Contains(keys, "dataset.dirtyIgnore") {
		t.Error("the model picker checkboxes must carry data-dirty-ignore")
	}
	if !strings.Contains(keys, "field.dataset.select = ''") {
		t.Error("the model picker must publish its value through [data-select], like makeSelect")
	}
	if !strings.Contains(keys, "field.value = ") {
		t.Error("the model picker must keep field.value in sync with its selection")
	}
}
