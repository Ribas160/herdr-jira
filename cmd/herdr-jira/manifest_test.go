package main

import (
	"bufio"
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const manifestPath = "../../herdr-plugin.toml"

func manifestStrings(t *testing.T, key string) []string {
	t.Helper()

	return manifestValues[string](t, key)
}

func manifestValues[T any](t *testing.T, key string) []T {
	t.Helper()

	file, err := os.Open(manifestPath)

	if err != nil {
		t.Fatalf("open manifest: %v", err)
	}

	defer file.Close()

	var values []T
	scanner := bufio.NewScanner(file)

	for scanner.Scan() {
		name, raw, ok := strings.Cut(scanner.Text(), "=")

		if !ok || strings.TrimSpace(name) != key {
			continue
		}

		var value T

		if err := json.Unmarshal([]byte(raw), &value); err != nil {
			t.Fatalf("decode %s value %s: %v", key, raw, err)
		}

		values = append(values, value)
	}

	if err := scanner.Err(); err != nil {
		t.Fatalf("read manifest: %v", err)
	}

	return values
}

func TestManifestPassesNoSettings(t *testing.T) {
	data, err := os.ReadFile(manifestPath)

	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}

	for _, flagName := range []string{"--site", "--email", "--images"} {
		if strings.Contains(string(data), flagName) {
			t.Errorf("manifest passes %s", flagName)
		}
	}
}

func TestManifestLinkPattern(t *testing.T) {
	patterns := manifestStrings(t, "pattern")

	if len(patterns) != 1 {
		t.Fatalf("got %d link patterns, want 1", len(patterns))
	}

	if !slices.Contains(manifestStrings(t, "action"), string(commandOpenURL)) {
		t.Fatalf("no link handler action %q", commandOpenURL)
	}

	pattern := regexp.MustCompile(patterns[0])
	tests := []struct {
		url  string
		want bool
	}{
		{url: "https://acme.atlassian.net/browse/SHOP-1", want: true},
		{url: "https://acme.atlassian.net/browse/SHOP-1182", want: true},
		{url: "https://acme-dev.atlassian.net/browse/BILL_2-7", want: true},
		{url: "https://acme.atlassian.net/browse/SHOP-1182?focusedCommentId=10042", want: true},
		{url: "https://acme.atlassian.net/browse/SHOP-1182#comment-10042", want: true},
		{url: "https://acme.example.com/browse/SHOP-1182", want: false},
		{url: "https://acme.atlassian.net.example.com/browse/SHOP-1182", want: false},
		{url: "https://acme.atlassian.net/browse/shop-1182", want: false},
		{url: "https://acme.atlassian.net/browse/1SHOP-1182", want: false},
		{url: "https://acme.atlassian.net/jira/software/projects/SHOP/boards/3?selectedIssue=SHOP-1182", want: false},
		{url: "http://acme.atlassian.net/browse/SHOP-1182", want: false},
		{url: "see https://acme.atlassian.net/browse/SHOP-1182", want: false},
	}

	for _, tt := range tests {
		if got := pattern.MatchString(tt.url); got != tt.want {
			t.Errorf("match %q = %v, want %v", tt.url, got, tt.want)
		}
	}
}

func TestManifestCommandsParse(t *testing.T) {
	getenv := testGetenv(map[string]string{clickedURLEnv: ticketURL})
	var parsed []command

	for _, argv := range manifestValues[[]string](t, "command") {
		if argv[0] != "bin/herdr-jira" {
			continue
		}

		opts, err := parseOptions(argv[1:], getenv)

		if err != nil {
			t.Fatalf("parseOptions(%v): %v", argv[1:], err)
		}

		parsed = append(parsed, opts.command)
	}

	want := []command{commandRun, commandToggle, commandOpenURL}

	if !slices.Equal(parsed, want) {
		t.Fatalf("manifest commands parse to %v, want %v", parsed, want)
	}
}
