package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testLandingTemplate = `<!DOCTYPE html>
<html lang="{{ .html_lang }}"{{ with .theme_attr }}{{ . }}{{ end }}>
<head><title>{{ .title }}</title></head>
<body><h1>{{ .header }}</h1></body>
</html>`

func writeTestPlayground(t *testing.T) *Playground {
	t.Helper()

	dir := t.TempDir()
	templates := filepath.Join(dir, "templates")
	i18n := filepath.Join(dir, "i18n")

	check(os.MkdirAll(templates, 0o755))
	check(os.MkdirAll(i18n, 0o755))
	check(os.WriteFile(filepath.Join(templates, "index.html"), []byte(testLandingTemplate), 0o644))
	check(os.WriteFile(filepath.Join(i18n, "de.json"), []byte(`{"html": {"html_lang": "de", "title": "Wir sind gleich wieder da", "header": "Willkommen zurueck"}}`), 0o644))
	check(os.WriteFile(filepath.Join(i18n, "en.json"), []byte(`{"html": {"html_lang": "en", "title": "We will be right back", "header": "We will be back for you in a moment!"}}`), 0o644))

	playground, err := NewPlayground(templates, i18n)
	check(err)

	return playground
}

func TestResolveRoot(t *testing.T) {
	existing := t.TempDir()
	missing := filepath.Join(existing, "missing")

	got := resolveRoot([]string{missing, existing})
	if got != existing {
		t.Errorf("resolveRoot = %q, want %q", got, existing)
	}

	got = resolveRoot([]string{missing})
	if got != missing {
		t.Errorf("resolveRoot fallback = %q, want %q", got, missing)
	}
}

func TestNewPlaygroundListsLanguagesSorted(t *testing.T) {
	playground := writeTestPlayground(t)

	want := []string{"de", "en"}
	for i, lang := range want {
		if playground.languages[i] != lang {
			t.Errorf("language at %d = %s, want %s", i, playground.languages[i], lang)
		}
	}
}

func TestResolveTheme(t *testing.T) {
	tests := []struct {
		mode string
		want string
		ok   bool
	}{
		{"auto", "", true},
		{"light", ` data-theme="light"`, true},
		{"dark", ` data-theme="dark"`, true},
		{"", "", true},
		{"neon", "", false},
	}

	for _, test := range tests {
		got, ok := resolveTheme(test.mode)
		if got != test.want || ok != test.ok {
			t.Errorf("resolveTheme(%q) = %q, %v, want %q, %v", test.mode, got, ok, test.want, test.ok)
		}
	}
}

func TestHandleIndexListsOptions(t *testing.T) {
	playground := writeTestPlayground(t)

	recorder := httptest.NewRecorder()
	playground.Routes().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	body := recorder.Body.String()
	for _, want := range []string{"de", "en", "auto", "light", "dark", `class="toolbar"`, `<iframe id="preview"`, "addEventListener(\"change\", reloadPreview)"} {
		if !strings.Contains(body, want) {
			t.Errorf("index page does not contain %q", want)
		}
	}
}

func TestHandlePreview(t *testing.T) {
	tests := []struct {
		url         string
		status      int
		contains    string
		notContains string
	}{
		{"/preview/de", http.StatusOK, `<html lang="de">`, "data-theme"},
		{"/preview/en?theme=dark", http.StatusOK, ` data-theme="dark"`, ""},
		{"/preview/de?theme=light", http.StatusOK, ` data-theme="light"`, ""},
		{"/preview/de?theme=auto", http.StatusOK, `<html lang="de">`, "data-theme"},
		{"/preview/de", http.StatusOK, "Willkommen zurueck", ""},
		{"/preview/fr", http.StatusNotFound, "", ""},
		{"/preview/de?theme=neon", http.StatusBadRequest, "", ""},
	}

	playground := writeTestPlayground(t)

	for _, test := range tests {
		recorder := httptest.NewRecorder()
		playground.Routes().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, test.url, nil))

		if recorder.Code != test.status {
			t.Errorf("status for %s = %d, want %d", test.url, recorder.Code, test.status)
			continue
		}

		if test.contains != "" && !strings.Contains(recorder.Body.String(), test.contains) {
			t.Errorf("body for %s does not contain %q", test.url, test.contains)
		}

		if test.notContains != "" && strings.Contains(recorder.Body.String(), test.notContains) {
			t.Errorf("body for %s contains %q", test.url, test.notContains)
		}
	}
}
