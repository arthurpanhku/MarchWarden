package uilocale

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode"
)

func containsHan(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

func TestNativeCatalogMatchesSourceKeys(t *testing.T) {
	var catalogs map[string]map[string]string
	if err := json.Unmarshal(nativeCatalog, &catalogs); err != nil {
		t.Fatal(err)
	}
	var reference map[string]string
	for language, messages := range catalogs {
		if reference == nil {
			reference = messages
		}
		if len(messages) != len(reference) {
			t.Errorf("%s has %d native messages, want %d", language, len(messages), len(reference))
		}
		// The About panel must name the browser used for account sessions.
		// A translated value can still name the old browser after its key changes.
		const credits = "基于 agent-vm、Lima、Firefox ESR、noVNC 与 xterm.js"
		if line := messages[credits]; !strings.Contains(line, "Firefox ESR") {
			t.Errorf("%s About credits do not identify Firefox ESR: %q", language, line)
		}
		for source, text := range messages {
			if _, ok := reference[source]; !ok {
				t.Errorf("%s has an unexpected native message %q", language, source)
			}
			if strings.TrimSpace(text) == "" || strings.Count(text, "{0}") != strings.Count(source, "{0}") {
				t.Errorf("%s native message %q has a missing translation or placeholder", language, source)
			}
			if containsHan(text) {
				t.Errorf("%s native message %q contains untranslated Han characters: %q", language, source, text)
			}
		}
	}

	// Verify every native UI string literal in macOS, Windows, and Linux shells is in native.json.
	callRe := regexp.MustCompile(`\b(?:WardenLanguage\.(?:text|format)|InterfaceLanguage\.(?:Text|Format)|ui_text|ui_format)\(\s*("(?:[^"\\]|\\.)*")`)
	shellFiles := []string{
		filepath.Join("..", "..", "desktop", "Warden.swift"),
		filepath.Join("..", "..", "desktop", "windows", "MainWindow.cs"),
		filepath.Join("..", "..", "desktop", "linux", "warden-desktop.c"),
	}
	for _, path := range shellFiles {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		for _, match := range callRe.FindAllSubmatch(data, -1) {
			var key string
			if err := json.Unmarshal(match[1], &key); err != nil {
				t.Fatalf("unquote %s in %s: %v", match[1], path, err)
			}
			if _, ok := reference[key]; !ok {
				t.Errorf("%s references native key %q missing from native.json", path, key)
			}
		}
	}
}

func TestMatchHostDisplayLanguages(t *testing.T) {
	tests := []struct {
		preferred []string
		want      string
	}{
		{nil, "zh-CN"},
		{[]string{"en-US", "de-DE"}, "en"},
		{[]string{"en_GB.UTF-8"}, "en"},
		{[]string{"en"}, "en"},
		// Languages MarchWarden does not ship fall through to the next preference.
		{[]string{"de-DE", "fr-CA", "ko-KR"}, "zh-CN"},
		{[]string{"ru_RU.UTF-8", "en-US"}, "en"},
		// Every Chinese variant takes the source language.
		{[]string{"zh-Hant-CN"}, "zh-CN"},
		{[]string{"zh-Hans-TW"}, "zh-CN"},
		{[]string{"zh-HK", "en-US"}, "zh-CN"},
		{[]string{"zh_SG"}, "zh-CN"},
	}
	for _, tc := range tests {
		if got := Match(tc.preferred); got != tc.want {
			t.Errorf("Match(%q) = %q, want %q", tc.preferred, got, tc.want)
		}
	}
}
