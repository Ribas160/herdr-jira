package config

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/Ribas160/herdr-jira/internal/herdr"
	"github.com/Ribas160/herdr-jira/internal/images"
)

const (
	configDirEnv  = "HERDR_PLUGIN_CONFIG_DIR"
	configFile    = "config.toml"
	defaultImages = string(images.Auto)
	acliBinary    = "acli"
	acliTimeout   = 5 * time.Second
	acliWaitDelay = time.Second
)

var ImageModes = []string{string(images.Auto), string(images.Inline), string(images.Preview), string(images.Browser)}

var ErrNotConfigured = errors.New("jira site not configured")

type CommandFunc func(ctx context.Context, name string, args ...string) *exec.Cmd

type Settings struct {
	Site   string `toml:"site"`
	Email  string `toml:"email"`
	Images string `toml:"images"`
}

type acliAccount struct {
	site  string
	email string
}

func Resolve(ctx context.Context, flags Settings, path string, command CommandFunc) (Settings, error) {
	file, err := readFile(path)

	if err != nil {
		return Settings{}, err
	}

	settings := Settings{
		Site:   firstNonEmpty(normalizeSite(flags.Site), normalizeSite(file.Site)),
		Email:  firstNonEmpty(strings.TrimSpace(flags.Email), strings.TrimSpace(file.Email)),
		Images: firstNonEmpty(strings.TrimSpace(flags.Images), file.Images, defaultImages),
	}

	if settings.Site == "" || settings.Email == "" {
		account := readAcliAccount(ctx, command)
		settings.Site = firstNonEmpty(settings.Site, account.site)
		settings.Email = firstNonEmpty(settings.Email, account.email)
	}

	if settings.Site == "" || settings.Email == "" {
		return settings, ErrNotConfigured
	}

	return settings, nil
}

func FilePath(getenv func(string) string, userConfigDir func() (string, error)) string {
	if dir := strings.TrimSpace(getenv(configDirEnv)); dir != "" {
		return filepath.Join(dir, configFile)
	}

	dir, err := userConfigDir()

	if err != nil || dir == "" {
		return ""
	}

	return filepath.Join(dir, herdr.PluginID, configFile)
}

func readFile(path string) (Settings, error) {
	var file Settings

	if path == "" {
		return file, nil
	}

	_, err := toml.DecodeFile(path, &file)

	if errors.Is(err, fs.ErrNotExist) {
		return Settings{}, nil
	}

	if err != nil {
		return Settings{}, fmt.Errorf("read %s: %w", path, err)
	}

	file.Images = strings.TrimSpace(file.Images)

	if file.Images != "" && !slices.Contains(ImageModes, file.Images) {
		return Settings{}, fmt.Errorf("invalid images %q in %s: want one of %s", file.Images, path, strings.Join(ImageModes, ", "))
	}

	return file, nil
}

func readAcliAccount(ctx context.Context, command CommandFunc) acliAccount {
	runCtx, cancel := context.WithTimeout(ctx, acliTimeout)
	defer cancel()

	var stdout bytes.Buffer

	cmd := command(runCtx, acliBinary, "jira", "auth", "status")
	cmd.Stdout = &stdout
	cmd.WaitDelay = acliWaitDelay

	if err := cmd.Run(); err != nil {
		return acliAccount{}
	}

	return parseAcliStatus(stdout.String())
}

func parseAcliStatus(output string) acliAccount {
	var account acliAccount

	scanner := bufio.NewScanner(strings.NewReader(output))

	for scanner.Scan() {
		key, value, found := strings.Cut(strings.TrimSpace(scanner.Text()), ":")

		if !found {
			continue
		}

		switch key {
		case "Site":
			account.site = normalizeSite(value)
		case "Email":
			account.email = strings.TrimSpace(value)
		}
	}

	return account
}

func normalizeSite(site string) string {
	site = strings.TrimSpace(site)

	if site == "" {
		return ""
	}

	if !strings.Contains(site, "://") {
		site = "https://" + site
	}

	parsed, err := url.Parse(site)

	if err != nil {
		return ""
	}

	return strings.ToLower(parsed.Host)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}

	return ""
}
