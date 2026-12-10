package theme

import (
	"errors"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"charm.land/lipgloss/v2"
)

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	return path
}

func loadConfig(t *testing.T, content string) Palette {
	t.Helper()
	palette, err := LoadFile(writeConfig(t, content))

	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}

	return palette
}

func TestMochaMatchesDesignPalette(t *testing.T) {
	palette := Mocha()
	tests := []struct {
		name string
		got  color.Color
		want color.RGBA
	}{
		{name: "panel", got: palette.Panel, want: color.RGBA{0x1e, 0x1e, 0x2e, 0xff}},
		{name: "mantle", got: palette.Mantle, want: color.RGBA{0x18, 0x18, 0x25, 0xff}},
		{name: "selection", got: palette.Selection, want: color.RGBA{0x31, 0x32, 0x44, 0xff}},
		{name: "border", got: palette.Border, want: color.RGBA{0x45, 0x47, 0x5a, 0xff}},
		{name: "text", got: palette.Text, want: color.RGBA{0xcd, 0xd6, 0xf4, 0xff}},
		{name: "subtext", got: palette.Subtext, want: color.RGBA{0xa6, 0xad, 0xc8, 0xff}},
		{name: "dim", got: palette.Dim, want: color.RGBA{0x93, 0x99, 0xb2, 0xff}},
		{name: "accent", got: palette.Accent, want: color.RGBA{0x89, 0xb4, 0xfa, 0xff}},
		{name: "blue", got: palette.Blue, want: color.RGBA{0x89, 0xb4, 0xfa, 0xff}},
		{name: "green", got: palette.Green, want: color.RGBA{0xa6, 0xe3, 0xa1, 0xff}},
		{name: "red", got: palette.Red, want: color.RGBA{0xf3, 0x8b, 0xa8, 0xff}},
		{name: "yellow", got: palette.Yellow, want: color.RGBA{0xf9, 0xe2, 0xaf, 0xff}},
		{name: "peach", got: palette.Peach, want: color.RGBA{0xfa, 0xb3, 0x87, 0xff}},
		{name: "mauve", got: palette.Mauve, want: color.RGBA{0xcb, 0xa6, 0xf7, 0xff}},
		{name: "teal", got: palette.Teal, want: color.RGBA{0x94, 0xe2, 0xd5, 0xff}},
		{name: "error banner", got: palette.ErrorBg, want: color.RGBA{0x3b, 0x25, 0x33, 0xff}},
	}

	for _, test := range tests {
		if test.got != test.want {
			t.Errorf("%s = %v, want %v", test.name, test.got, test.want)
		}
	}
}

func TestLoadFileMissingFileGivesMocha(t *testing.T) {
	palette, err := LoadFile(filepath.Join(t.TempDir(), "absent.toml"))

	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}

	if palette != Mocha() {
		t.Errorf("palette = %+v, want mocha", palette)
	}
}

func TestLoadFileEmptyPathGivesMocha(t *testing.T) {
	palette, err := LoadFile("")

	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}

	if palette != Mocha() {
		t.Errorf("palette = %+v, want mocha", palette)
	}
}

func TestLoadFileWithoutThemeSectionGivesMocha(t *testing.T) {
	palette := loadConfig(t, "[ui]\nsidebar_width = 30\n\n[keys]\nprefix = \"ctrl+b\"\n")

	if palette != Mocha() {
		t.Errorf("palette = %+v, want mocha", palette)
	}
}

func TestLoadFileThemeNameFallsBackToMocha(t *testing.T) {
	names := []string{"catppuccin", "catppuccin-latte", "no-such-theme"}

	for _, name := range names {
		palette := loadConfig(t, "[theme]\nname = \""+name+"\"\n")

		if palette != Mocha() {
			t.Errorf("theme %q: palette = %+v, want mocha", name, palette)
		}
	}
}

func TestLoadFileAppliesOverrides(t *testing.T) {
	palette := loadConfig(t, `[theme]
name = "catppuccin"

[theme.custom]
accent = "#F5C2E7"
red = "light red"
green = "Green"
mauve = "bright_magenta"
teal = "dark-grey"
yellow = "rgb(250, 200, 100)"
panel_bg = "reset"
selection_bg = "#000000"
surface1 = "#111111"
text = "#222222"
subtext0 = "#333333"
overlay1 = "#444444"
blue = "#555555"
peach = "#666666"
`)
	tests := []struct {
		name string
		got  color.Color
		want color.Color
	}{
		{name: "hex accent", got: palette.Accent, want: color.RGBA{0xf5, 0xc2, 0xe7, 0xff}},
		{name: "named red", got: palette.Red, want: lipgloss.BrightRed},
		{name: "named green", got: palette.Green, want: lipgloss.Green},
		{name: "bright alias", got: palette.Mauve, want: lipgloss.BrightMagenta},
		{name: "grey alias", got: palette.Teal, want: lipgloss.BrightBlack},
		{name: "rgb yellow", got: palette.Yellow, want: color.RGBA{250, 200, 100, 0xff}},
		{name: "reset panel", got: palette.Panel, want: lipgloss.NoColor{}},
		{name: "selection", got: palette.Selection, want: color.RGBA{0x00, 0x00, 0x00, 0xff}},
		{name: "border", got: palette.Border, want: color.RGBA{0x11, 0x11, 0x11, 0xff}},
		{name: "text", got: palette.Text, want: color.RGBA{0x22, 0x22, 0x22, 0xff}},
		{name: "subtext", got: palette.Subtext, want: color.RGBA{0x33, 0x33, 0x33, 0xff}},
		{name: "dim", got: palette.Dim, want: color.RGBA{0x44, 0x44, 0x44, 0xff}},
		{name: "blue", got: palette.Blue, want: color.RGBA{0x55, 0x55, 0x55, 0xff}},
		{name: "peach", got: palette.Peach, want: color.RGBA{0x66, 0x66, 0x66, 0xff}},
		{name: "error banner untouched", got: palette.ErrorBg, want: Mocha().ErrorBg},
		{name: "mantle untouched", got: palette.Mantle, want: Mocha().Mantle},
	}

	for _, test := range tests {
		if test.got != test.want {
			t.Errorf("%s = %v, want %v", test.name, test.got, test.want)
		}
	}
}

func TestLoadFileIgnoresInvalidColours(t *testing.T) {
	values := []string{
		`"#12345"`,
		`"#1234567"`,
		`"#gggggg"`,
		`"12345f"`,
		`"rgb(1, 2)"`,
		`"rgb(256, 0, 0)"`,
		`"rgb(-1, 0, 0)"`,
		`"rgb(a, b, c)"`,
		`"chartreuse"`,
		`""`,
		`42`,
		`true`,
	}

	for _, value := range values {
		palette := loadConfig(t, "[theme.custom]\nred = "+value+"\n")

		if palette.Red != Mocha().Red {
			t.Errorf("red = %s: got %v, want mocha red", value, palette.Red)
		}
	}
}

func TestLoadFileIgnoresUnknownTokensAndAppearanceTables(t *testing.T) {
	palette := loadConfig(t, `[theme.custom]
sidebar_bg = "#000000"
surface_dim = "#000000"
not_a_token = "#000000"

[theme.custom.light]
panel_bg = "#eff1f5"
text = "#4c4f69"

[theme.custom.dark]
panel_bg = "#000000"
`)

	if palette != Mocha() {
		t.Errorf("palette = %+v, want mocha", palette)
	}
}

func TestLoadFileMalformedConfigReturnsMochaAndError(t *testing.T) {
	palette, err := LoadFile(writeConfig(t, "[theme\nname = \n"))

	if err == nil {
		t.Fatal("LoadFile: want error for malformed TOML")
	}

	if palette != Mocha() {
		t.Errorf("palette = %+v, want mocha", palette)
	}
}

func TestLoadFileUnreadableReturnsMochaAndError(t *testing.T) {
	palette, err := LoadFile(t.TempDir())

	if err == nil {
		t.Fatal("LoadFile: want error for a directory path")
	}

	if palette != Mocha() {
		t.Errorf("palette = %+v, want mocha", palette)
	}
}

func TestLoadHonoursHerdrConfigPath(t *testing.T) {
	path := writeConfig(t, "[theme.custom]\naccent = \"#010203\"\n")
	getenv := func(name string) string {
		return map[string]string{"HERDR_CONFIG_PATH": path}[name]
	}
	palette, err := Load(getenv, failingHomeDir)

	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	want := color.RGBA{0x01, 0x02, 0x03, 0xff}

	if palette.Accent != want {
		t.Errorf("accent = %v, want %v", palette.Accent, want)
	}
}

func failingHomeDir() (string, error) {
	return "", errors.New("no home")
}

func TestConfigPath(t *testing.T) {
	home := func() (string, error) {
		return "/home/you", nil
	}
	noEnv := func(string) string {
		return ""
	}
	custom := func(string) string {
		return "/etc/herdr/custom.toml"
	}
	tests := []struct {
		name    string
		getenv  func(string) string
		homeDir func() (string, error)
		want    string
	}{
		{name: "home default", getenv: noEnv, homeDir: home, want: filepath.Join("/home/you", ".config", "herdr", "config.toml")},
		{name: "HERDR_CONFIG_PATH wins", getenv: custom, homeDir: home, want: "/etc/herdr/custom.toml"},
		{name: "no home", getenv: noEnv, homeDir: failingHomeDir, want: ""},
	}

	for _, tt := range tests {
		if got := ConfigPath(tt.getenv, tt.homeDir); got != tt.want {
			t.Errorf("%s: ConfigPath() = %q, want %q", tt.name, got, tt.want)
		}
	}
}
