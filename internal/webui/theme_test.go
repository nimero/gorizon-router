package webui

import (
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var (
	themeBlock = regexp.MustCompile(`(?ms)^\s*(:root|\[data-mode="light"\])\s*\{(.*?)^\}`)
	themeToken = regexp.MustCompile(`--([a-z0-9-]+)\s*:\s*(#[0-9A-Fa-f]{6})\s*;`)
	tokenName  = regexp.MustCompile(`(?m)^\s*--([a-z0-9-]+)\s*:`)
	fontSize   = regexp.MustCompile(`font-size:\s*([0-9.]+)px`)
	varUse     = regexp.MustCompile(`var\((--[a-z0-9-]+)`)
	hexColor   = regexp.MustCompile(`#[0-9A-Fa-f]{3,8}\b`)
	rgbColor   = regexp.MustCompile(`rgba?\([^)]*\)`)
)

type palette map[string]string

func loadPalettes(t *testing.T) (map[string]palette, string) {
	t.Helper()
	raw, err := os.ReadFile("web/app.css")
	if err != nil {
		t.Fatalf("read app.css: %v", err)
	}
	css := string(raw)
	palettes := map[string]palette{"dark": {}, "light": {}}
	for _, match := range themeBlock.FindAllStringSubmatch(css, -1) {
		name := "dark"
		if match[1] == `[data-mode="light"]` {
			name = "light"
		}
		for _, token := range themeToken.FindAllStringSubmatch(match[2], -1) {
			palettes[name]["--"+token[1]] = token[2]
		}
	}
	if len(palettes["dark"]) == 0 || len(palettes["light"]) == 0 {
		t.Fatal("theme blocks not found in app.css")
	}
	return palettes, css
}

func parseHex(t *testing.T, value string) [3]float64 {
	t.Helper()
	if !strings.HasPrefix(value, "#") || len(value) != 7 {
		t.Fatalf("unsupported color %q", value)
	}
	number, err := strconv.ParseUint(value[1:], 16, 32)
	if err != nil {
		t.Fatalf("parse color %q: %v", value, err)
	}
	return [3]float64{float64(number>>16) / 255, float64(number>>8&0xFF) / 255, float64(number&0xFF) / 255}
}

func channel(value float64) float64 {
	if value <= 0.03928 {
		return value / 12.92
	}
	return math.Pow((value+0.055)/1.055, 2.4)
}

func relativeLuminance(color [3]float64) float64 {
	return 0.2126*channel(color[0]) + 0.7152*channel(color[1]) + 0.0722*channel(color[2])
}

func contrastRatio(t *testing.T, first, second string) float64 {
	t.Helper()
	a := relativeLuminance(parseHex(t, first))
	b := relativeLuminance(parseHex(t, second))
	return (math.Max(a, b) + 0.05) / (math.Min(a, b) + 0.05)
}

func TestThemeTokensMeetContrast(t *testing.T) {
	palettes, _ := loadPalettes(t)
	pairs := []struct {
		fg  string
		bg  string
		min float64
	}{
		{"--text-main", "--bg-main", 4.5},
		{"--text-main", "--bg-surface", 4.5},
		{"--text-main", "--bg-elevated", 4.5},
		{"--text-main", "--bg-terminal", 4.5},
		{"--text-muted", "--bg-main", 4.5},
		{"--text-muted", "--bg-surface", 4.5},
		{"--text-muted", "--bg-elevated", 4.5},
		{"--text-muted", "--bg-terminal", 4.5},
		{"--accent-ink", "--bg-main", 4.5},
		{"--accent-ink", "--bg-surface", 4.5},
		{"--accent-ink", "--bg-elevated", 4.5},
		{"--accent-ink", "--bg-terminal", 4.5},
		{"--accent-contrast", "--accent", 4.5},
		{"--focus", "--bg-main", 3},
		{"--focus", "--bg-surface", 3},
		{"--focus", "--bg-elevated", 3},
		{"--accent", "--bg-main", 3},
		{"--accent", "--bg-surface", 3},
		{"--ok-color", "--bg-main", 4.5},
		{"--ok-color", "--bg-surface", 4.5},
		{"--ok-color", "--bg-elevated", 4.5},
		{"--ok-color", "--bg-terminal", 4.5},
		{"--warn-color", "--bg-main", 4.5},
		{"--warn-color", "--bg-surface", 4.5},
		{"--warn-color", "--bg-elevated", 4.5},
		{"--warn-color", "--bg-terminal", 4.5},
		{"--danger-color", "--bg-main", 4.5},
		{"--danger-color", "--bg-surface", 4.5},
		{"--danger-color", "--bg-elevated", 4.5},
		{"--danger-color", "--bg-terminal", 4.5},
	}
	for _, theme := range []string{"dark", "light"} {
		for _, pair := range pairs {
			fg, fgOK := palettes[theme][pair.fg]
			bg, bgOK := palettes[theme][pair.bg]
			if !fgOK || !bgOK {
				t.Errorf("%s: missing token %s or %s", theme, pair.fg, pair.bg)
				continue
			}
			ratio := contrastRatio(t, fg, bg)
			if ratio+0.005 < pair.min {
				t.Errorf("%s: %s on %s = %.2f, want at least %.1f", theme, pair.fg, pair.bg, ratio, pair.min)
			}
		}
	}
}

func TestComponentsDoNotHardcodeColors(t *testing.T) {
	_, css := loadPalettes(t)
	stripped := themeBlock.ReplaceAllString(css, "")
	if match := hexColor.FindString(stripped); match != "" {
		t.Errorf("component CSS hardcodes color %s; add a theme token instead", match)
	}
	if match := rgbColor.FindString(stripped); match != "" {
		t.Errorf("component CSS hardcodes color %s; add a theme token instead", match)
	}
}

func TestThemeBlocksDefineTheSameTokens(t *testing.T) {
	_, css := loadPalettes(t)
	blocks := map[string]map[string]bool{}
	for _, match := range themeBlock.FindAllStringSubmatch(css, -1) {
		name := "dark"
		if match[1] == `[data-mode="light"]` {
			name = "light"
		}
		blocks[name] = map[string]bool{}
		for _, token := range tokenName.FindAllStringSubmatch(match[2], -1) {
			blocks[name]["--"+token[1]] = true
		}
	}
	if len(blocks["dark"]) == 0 || len(blocks["light"]) == 0 {
		t.Fatal("theme blocks not found in app.css")
	}
	for token := range blocks["dark"] {
		if !blocks["light"][token] {
			t.Errorf("light theme is missing %s", token)
		}
	}
	for token := range blocks["light"] {
		if !blocks["dark"][token] {
			t.Errorf("dark theme is missing %s", token)
		}
	}
}

func TestEveryUsedTokenIsDefined(t *testing.T) {
	_, css := loadPalettes(t)
	defined := map[string]bool{}
	for _, match := range regexp.MustCompile(`(?m)^\s*--([a-z0-9-]+)\s*:`).FindAllStringSubmatch(css, -1) {
		defined["--"+match[1]] = true
	}
	for _, match := range varUse.FindAllStringSubmatch(css, -1) {
		if !defined[match[1]] {
			t.Errorf("undefined token %s", match[1])
		}
	}
}

func TestFocusVisibleAndMinimumFontSize(t *testing.T) {
	_, css := loadPalettes(t)
	if !regexp.MustCompile(`:focus-visible\s*\{[^}]*outline:\s*[2-9]px solid var\(--focus\)`).MatchString(css) {
		t.Error("no visible :focus-visible outline using --focus")
	}
	if regexp.MustCompile(`outline:\s*(none|0)`).MatchString(css) {
		t.Error("outline is removed without a replacement")
	}
	for _, match := range fontSize.FindAllStringSubmatch(css, -1) {
		size, err := strconv.ParseFloat(match[1], 64)
		if err != nil {
			t.Fatalf("parse font-size %q: %v", match[1], err)
		}
		if size < 10 {
			t.Errorf("font-size %.1fpx is below the 10px minimum", size)
		}
	}
}
