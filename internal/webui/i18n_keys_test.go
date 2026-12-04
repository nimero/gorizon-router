package webui_test

import (
	"regexp"
	"strings"
	"testing"
)

// A key that no dictionary defines renders as its own name, such as
// "common.deleted", in place of the message.
func TestEveryUsedMessageIsDefined(t *testing.T) {
	defined := i18nKeys(t, readAsset(t, "web/js/i18n.js"), "  en: {", "  ru: {")
	namespaces := map[string]bool{}
	for key := range defined {
		namespace, _, _ := strings.Cut(key, ".")
		namespaces[namespace] = true
	}

	used := regexp.MustCompile(`(?:\bt\(|showNotice\([^,()]+, |statusLine\([^,()]+, |data-i18n(?:-[a-z-]+)?=)['"]([A-Za-z0-9_-]+(?:\.[A-Za-z0-9_-]+)+)['"]`)
	files := []string{"web/index.html", "web/js/main.js", "web/js/ui.js", "web/js/ws.js"}
	for _, name := range append([]string{"twofactor.js"}, migratedViews...) {
		files = append(files, "web/js/views/"+name)
	}
	found := 0
	for _, file := range files {
		for _, match := range used.FindAllStringSubmatch(readAsset(t, file), -1) {
			key := match[1]
			namespace, _, _ := strings.Cut(key, ".")
			found++
			if namespaces[namespace] && !defined[key] {
				t.Errorf("%s uses %q, which is not in i18n.js", file, key)
			}
		}
	}
	if found < 100 {
		t.Fatalf("only %d keys matched, the pattern no longer fits the code", found)
	}
}
