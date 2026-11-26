package webui_test

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	moduleExportPattern = regexp.MustCompile(`(?m)^export\s+(?:async\s+)?(?:function|const|let)\s+(\w+)`)
	moduleImportPattern = regexp.MustCompile(`(?s)import\s*\{([^}]*)\}\s*from\s*'([^']+)'`)
)

// exportNames lists the names a JavaScript module publishes.
func exportNames(t *testing.T, path string) []string {
	t.Helper()
	var names []string
	for _, match := range moduleExportPattern.FindAllStringSubmatch(readAsset(t, path), -1) {
		names = append(names, match[1])
	}
	return names
}

// TestViewsImportEveryHelperTheyUse catches a helper that a view calls without
// importing it. The module still loads, the render throws when the helper is
// first reached, and only the browser notices.
func TestViewsImportEveryHelperTheyUse(t *testing.T) {
	helperModules := map[string]string{
		"../ui.js":    "web/js/ui.js",
		"../utils.js": "web/js/utils.js",
		"./ui.js":     "web/js/ui.js",
		"./utils.js":  "web/js/utils.js",
	}
	owners := map[string]string{}
	for specifier, path := range helperModules {
		for _, name := range exportNames(t, path) {
			owners[name] = specifier
		}
	}

	files, err := filepath.Glob("web/js/views/*.js")
	if err != nil {
		t.Fatalf("glob views: %v", err)
	}
	files = append(files, "web/js/main.js")

	for _, file := range files {
		source := readAsset(t, file)
		imported := map[string]bool{}
		for _, match := range moduleImportPattern.FindAllStringSubmatch(source, -1) {
			if _, known := helperModules[match[2]]; !known {
				continue
			}
			for _, part := range strings.Split(match[1], ",") {
				name := strings.TrimSpace(strings.Split(part, " as ")[0])
				if name != "" {
					imported[name] = true
				}
			}
		}
		body := moduleImportPattern.ReplaceAllString(source, "")
		for name, specifier := range owners {
			if imported[name] {
				continue
			}
			usage := regexp.MustCompile(`(?:^|[^\-.\w])` + regexp.QuoteMeta(name) + `\b`)
			for _, loc := range usage.FindAllStringIndex(body, -1) {
				// An object key such as "cost:" names a field, not the helper.
				if strings.HasPrefix(strings.TrimLeft(body[loc[1]:], " \t"), ":") {
					continue
				}
				t.Errorf("%s uses %s from %s but does not import it", file, name, specifier)
				break
			}
		}
	}
}
