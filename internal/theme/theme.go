package theme

import (
	"errors"
	"fmt"
	"image/color"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/BurntSushi/toml"
)

const (
	configPathEnv   = "HERDR_CONFIG_PATH"
	herdrConfigFile = "config.toml"
)

type Palette struct {
	Panel     color.Color
	Mantle    color.Color
	Selection color.Color
	Border    color.Color
	Text      color.Color
	Subtext   color.Color
	Dim       color.Color
	Accent    color.Color
	Blue      color.Color
	Green     color.Color
	Red       color.Color
	Yellow    color.Color
	Peach     color.Color
	Mauve     color.Color
	Teal      color.Color
	ErrorBg   color.Color
}

type configFile struct {
	Theme struct {
		Custom map[string]any `toml:"custom"`
	} `toml:"theme"`
}

var namedColors = map[string]color.Color{
	"black":        lipgloss.Black,
	"red":          lipgloss.Red,
	"green":        lipgloss.Green,
	"yellow":       lipgloss.Yellow,
	"blue":         lipgloss.Blue,
	"magenta":      lipgloss.Magenta,
	"cyan":         lipgloss.Cyan,
	"gray":         lipgloss.White,
	"darkgray":     lipgloss.BrightBlack,
	"lightred":     lipgloss.BrightRed,
	"lightgreen":   lipgloss.BrightGreen,
	"lightyellow":  lipgloss.BrightYellow,
	"lightblue":    lipgloss.BrightBlue,
	"lightmagenta": lipgloss.BrightMagenta,
	"lightcyan":    lipgloss.BrightCyan,
	"white":        lipgloss.BrightWhite,
}

func Mocha() Palette {
	return Palette{
		Panel:     rgb(0x1e1e2e),
		Mantle:    rgb(0x181825),
		Selection: rgb(0x313244),
		Border:    rgb(0x45475a),
		Text:      rgb(0xcdd6f4),
		Subtext:   rgb(0xa6adc8),
		Dim:       rgb(0x9399b2),
		Accent:    rgb(0x89b4fa),
		Blue:      rgb(0x89b4fa),
		Green:     rgb(0xa6e3a1),
		Red:       rgb(0xf38ba8),
		Yellow:    rgb(0xf9e2af),
		Peach:     rgb(0xfab387),
		Mauve:     rgb(0xcba6f7),
		Teal:      rgb(0x94e2d5),
		ErrorBg:   rgb(0x3b2533),
	}
}

func Load(getenv func(string) string, homeDir func() (string, error)) (Palette, error) {
	return LoadFile(ConfigPath(getenv, homeDir))
}

func ConfigPath(getenv func(string) string, homeDir func() (string, error)) string {
	if path := getenv(configPathEnv); path != "" {
		return path
	}

	home, err := homeDir()

	if err != nil {
		return ""
	}

	return filepath.Join(home, ".config", "herdr", herdrConfigFile)
}

func LoadFile(path string) (Palette, error) {
	palette := Mocha()

	if path == "" {
		return palette, nil
	}

	data, err := os.ReadFile(path)

	if errors.Is(err, fs.ErrNotExist) {
		return palette, nil
	}

	if err != nil {
		return palette, fmt.Errorf("read herdr config: %w", err)
	}

	var config configFile

	if _, err := toml.Decode(string(data), &config); err != nil {
		return palette, fmt.Errorf("parse herdr config %s: %w", path, err)
	}

	palette.applyOverrides(config.Theme.Custom)

	return palette, nil
}

func (p *Palette) applyOverrides(custom map[string]any) {
	for token, value := range custom {
		text, isString := value.(string)
		slot := p.slot(token)

		if !isString || slot == nil {
			continue
		}

		if parsed, ok := parseColor(text); ok {
			*slot = parsed
		}
	}
}

func (p *Palette) slot(token string) *color.Color {
	slots := map[string]*color.Color{
		"panel_bg":     &p.Panel,
		"selection_bg": &p.Selection,
		"surface1":     &p.Border,
		"text":         &p.Text,
		"subtext0":     &p.Subtext,
		"overlay1":     &p.Dim,
		"accent":       &p.Accent,
		"blue":         &p.Blue,
		"green":        &p.Green,
		"red":          &p.Red,
		"yellow":       &p.Yellow,
		"peach":        &p.Peach,
		"mauve":        &p.Mauve,
		"teal":         &p.Teal,
	}

	return slots[token]
}

func parseColor(value string) (color.Color, bool) {
	normalized := strings.ToLower(strings.TrimSpace(value))

	if normalized == "reset" {
		return lipgloss.NoColor{}, true
	}

	if hex, isHex := strings.CutPrefix(normalized, "#"); isHex {
		return parseHex(hex)
	}

	if strings.HasPrefix(normalized, "rgb(") && strings.HasSuffix(normalized, ")") {
		return parseRGB(normalized[len("rgb(") : len(normalized)-1])
	}

	return parseNamed(normalized)
}

func parseHex(hex string) (color.Color, bool) {
	if len(hex) != 6 {
		return nil, false
	}

	value, err := strconv.ParseUint(hex, 16, 32)

	if err != nil {
		return nil, false
	}

	return rgb(uint32(value)), true
}

func parseRGB(components string) (color.Color, bool) {
	parts := strings.Split(components, ",")

	if len(parts) != 3 {
		return nil, false
	}

	channels := make([]uint8, 0, len(parts))

	for _, part := range parts {
		channel, err := strconv.ParseUint(strings.TrimSpace(part), 10, 8)

		if err != nil {
			return nil, false
		}

		channels = append(channels, uint8(channel))
	}

	return color.RGBA{R: channels[0], G: channels[1], B: channels[2], A: 0xff}, true
}

func parseNamed(name string) (color.Color, bool) {
	compact := strings.NewReplacer(" ", "", "-", "", "_", "").Replace(name)
	compact = strings.NewReplacer("bright", "light", "grey", "gray").Replace(compact)
	named, ok := namedColors[compact]

	return named, ok
}

func rgb(hex uint32) color.Color {
	return color.RGBA{R: uint8(hex >> 16), G: uint8(hex >> 8), B: uint8(hex), A: 0xff}
}
