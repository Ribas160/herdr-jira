package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/term"

	"github.com/Ribas160/herdr-jira/internal/config"
	"github.com/Ribas160/herdr-jira/internal/herdr"
	"github.com/Ribas160/herdr-jira/internal/images"
	"github.com/Ribas160/herdr-jira/internal/jira"
	"github.com/Ribas160/herdr-jira/internal/opener"
	"github.com/Ribas160/herdr-jira/internal/theme"
	"github.com/Ribas160/herdr-jira/internal/ui"
)

const usage = `usage: herdr-jira [--site SITE] [--email EMAIL] [--images MODE] [command]

commands:
  run             open the Jira ticket browser (default)
  toggle          focus this workspace's Jira tab or open a new one
  open-url [URL]  open a Jira ticket URL (default: $HERDR_PLUGIN_CLICKED_URL)
  login           store your Jira API token in the system keyring (prompts; reads stdin when piped)

flags:
  --site SITE     Jira site host (default: config file, then acli jira auth status)
  --email EMAIL   Atlassian account email (default: config file, then acli jira auth status)
  --images MODE   auto, inline, preview or browser (default: config file, then auto)
`

const (
	clickedURLEnv  = "HERDR_PLUGIN_CLICKED_URL"
	contextJSONEnv = "HERDR_PLUGIN_CONTEXT_JSON"
	stateDirEnv    = "HERDR_PLUGIN_STATE_DIR"
	paneIDEnv      = "HERDR_PANE_ID"
	workspaceIDEnv = "HERDR_WORKSPACE_ID"
	tabIDEnv       = "HERDR_TAB_ID"
	herdrBinEnv    = "HERDR_BIN_PATH"
)

const (
	herdrTimeout  = 10 * time.Second
	linkQueueSize = 8
)

var errNoStateDir = errors.New("no state dir: set " + stateDirEnv + " (no user cache directory)")

type command string

const (
	commandRun     command = "run"
	commandToggle  command = "toggle"
	commandOpenURL command = "open-url"
	commandLogin   command = "login"
)

type options struct {
	site    string
	email   string
	images  string
	command command
	url     string
}

type environment struct {
	getenv        func(string) string
	goos          string
	userConfigDir func() (string, error)
	userCacheDir  func() (string, error)
	command       func(ctx context.Context, name string, args ...string) *exec.Cmd
	now           func() time.Time
	loadTheme     func() (theme.Palette, error)
	runUI         func(ui.Config) error
	runHerdr      herdr.Runner
	tokens        jira.TokenStore
	executable    func() (string, error)
	stdin         io.Reader
	stdout        io.Writer
	isTerminal    func() bool
	readHidden    func() ([]byte, error)
}

type usageError struct {
	message string
}

func (e usageError) Error() string {
	return e.message
}

func main() {
	env := environment{
		getenv:        os.Getenv,
		goos:          runtime.GOOS,
		userConfigDir: os.UserConfigDir,
		userCacheDir:  os.UserCacheDir,
		command:       exec.CommandContext,
		now:           time.Now,
		loadTheme:     func() (theme.Palette, error) { return theme.Load(os.Getenv, os.UserHomeDir) },
		runUI:         runProgram,
		runHerdr:      herdr.ExecRunner,
		tokens:        jira.Keyring{},
		executable:    os.Executable,
		stdin:         os.Stdin,
		stdout:        os.Stdout,
		isTerminal:    func() bool { return term.IsTerminal(os.Stdin.Fd()) },
		readHidden:    func() ([]byte, error) { return term.ReadPassword(os.Stdin.Fd()) },
	}

	os.Exit(runMain(os.Args[1:], os.Stderr, env))
}

func runMain(args []string, stderr io.Writer, env environment) int {
	opts, err := parseOptions(args, env.getenv)

	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(stderr, usage)
		return 0
	}

	var usageErr usageError

	if errors.As(err, &usageErr) {
		fmt.Fprintf(stderr, "herdr-jira: %v\n\n%s", err, usage)
		return 2
	}

	if err := execute(opts, env); err != nil {
		fmt.Fprintf(stderr, "herdr-jira: %v\n", err)
		return 1
	}

	return 0
}

func parseOptions(args []string, getenv func(string) string) (options, error) {
	flags := flag.NewFlagSet(herdr.PluginID, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	site := flags.String("site", "", "Jira site host")
	email := flags.String("email", "", "Atlassian account email")
	images := flags.String("images", "", "image mode")

	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return options{}, err
		}

		return options{}, usageError{message: err.Error()}
	}

	opts, err := parseCommand(flags.Args(), getenv)

	if err != nil {
		return options{}, err
	}

	opts.site = strings.TrimSpace(*site)
	opts.email = strings.TrimSpace(*email)
	opts.images = strings.TrimSpace(*images)

	if opts.images != "" && !slices.Contains(config.ImageModes, opts.images) {
		return options{}, usageError{message: fmt.Sprintf("invalid --images %q: want one of %s", opts.images, strings.Join(config.ImageModes, ", "))}
	}

	return opts, nil
}

func parseCommand(args []string, getenv func(string) string) (options, error) {
	if len(args) == 0 {
		return options{command: commandRun}, nil
	}

	name, rest := command(args[0]), args[1:]

	switch name {
	case commandRun, commandToggle, commandLogin:
		if len(rest) > 0 {
			return options{}, usageError{message: fmt.Sprintf("%s takes no arguments", name)}
		}

		return options{command: name}, nil
	case commandOpenURL:
		return parseOpenURL(rest, getenv)
	default:
		return options{}, usageError{message: fmt.Sprintf("unknown command %q", name)}
	}
}

func parseOpenURL(args []string, getenv func(string) string) (options, error) {
	if len(args) > 1 {
		return options{}, usageError{message: "open-url takes at most one URL"}
	}

	url := strings.TrimSpace(getenv(clickedURLEnv))

	if url == "" && len(args) == 1 {
		url = strings.TrimSpace(args[0])
	}

	if url == "" {
		return options{}, usageError{message: "open-url needs a URL argument or " + clickedURLEnv}
	}

	return options{command: commandOpenURL, url: url}, nil
}

func execute(opts options, env environment) error {
	switch opts.command {
	case commandToggle:
		return toggle(env)
	case commandOpenURL:
		return openURL(opts.url, env)
	case commandLogin:
		return login(opts, env)
	}

	return runBrowser(opts, env)
}

func runBrowser(opts options, env environment) error {
	links := make(chan ui.LinkRequest, linkQueueSize)
	link := startupLink(env.getenv)
	server, err := listenForHandOff(env, queueLink(links))

	var running herdr.AlreadyRunningError

	if errors.As(err, &running) && link.URL != "" {
		err = handOffToRunningBrowser(env, running, link)

		if err == nil {
			return nil
		}
	}

	cfg := newUIConfig(opts, env)
	cfg.Link = link

	if server != nil {
		defer server.Close()
		cfg.Links = links
		cfg.Warnings = appendTabWarning(cfg.Warnings, claimTab(env))
	}

	return env.runUI(withHandOffError(cfg, err))
}

// The manifest pane title does not name the tab and `pane open --focus` does not switch to it.
func claimTab(env environment) error {
	ctx, cancel := context.WithTimeout(context.Background(), herdrTimeout)
	defer cancel()

	paneID := strings.TrimSpace(env.getenv(paneIDEnv))
	focus := strings.TrimSpace(env.getenv(herdr.FocusEnv)) != ""

	return newHerdrCLI(env).ClaimTab(ctx, paneID, env.getenv(tabIDEnv), focus)
}

func appendTabWarning(warnings []error, err error) []error {
	if err == nil {
		return warnings
	}

	return append(warnings, fmt.Errorf("tab: %w", err))
}

func withHandOffError(cfg ui.Config, err error) ui.Config {
	var running herdr.AlreadyRunningError

	switch {
	case errors.As(err, &running):
		cfg.AlreadyRunning = true
	case err != nil:
		cfg.Warnings = append(cfg.Warnings, fmt.Errorf("hand-off: %w", err))
	}

	return cfg
}

func startupLink(getenv func(string) string) ui.LinkRequest {
	return ui.LinkRequest{
		URL:      strings.TrimSpace(getenv(herdr.OpenURLEnv)),
		FromPane: strings.TrimSpace(getenv(herdr.FromPaneEnv)),
	}
}

func queueLink(links chan<- ui.LinkRequest) herdr.OpenHandler {
	return func(req herdr.Request) error {
		select {
		case links <- ui.LinkRequest{URL: req.URL, FromPane: req.FromPane}:
			return nil
		default:
			return errors.New("too many links waiting, try again")
		}
	}
}

func handOffToRunningBrowser(env environment, running herdr.AlreadyRunningError, link ui.LinkRequest) error {
	target, err := paneTarget(env)

	if err != nil {
		return err
	}

	if _, err := herdr.SendLink(target.Socket, link.URL, link.FromPane); err != nil {
		return fmt.Errorf("pane %s answers but did not take the link: %w", running.PaneID, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), herdrTimeout)
	defer cancel()

	if err := newHerdrCLI(env).FocusPane(ctx, running.PaneID); err != nil {
		return fmt.Errorf("pane %s took the link but cannot be focused: %w", running.PaneID, err)
	}

	return nil
}

func listenForHandOff(env environment, onOpen herdr.OpenHandler) (*herdr.Server, error) {
	paneID := strings.TrimSpace(env.getenv(paneIDEnv))

	if paneID == "" {
		return nil, nil
	}

	target, err := paneTarget(env)

	if err != nil {
		return nil, err
	}

	return herdr.Listen(target.Socket, paneID, onOpen)
}

func toggle(env environment) error {
	target, err := invocationTarget(env)

	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), herdrTimeout)
	defer cancel()

	return herdr.Toggle(ctx, newHerdrCLI(env), target)
}

func openURL(link string, env environment) error {
	target, err := invocationTarget(env)

	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), herdrTimeout)
	defer cancel()

	return herdr.OpenURL(ctx, newHerdrCLI(env), target, link, invocation(env.getenv).SourcePane())
}

func invocation(getenv func(string) string) herdr.InvocationContext {
	parsed, err := herdr.ParseInvocationContext(getenv(contextJSONEnv))

	if err != nil {
		return herdr.InvocationContext{}
	}

	return parsed
}

func paneWorkspace(getenv func(string) string) string {
	if workspace := strings.TrimSpace(getenv(workspaceIDEnv)); workspace != "" {
		return workspace
	}

	return herdr.PaneWorkspace(getenv(paneIDEnv))
}

func invocationWorkspace(getenv func(string) string) string {
	if workspace := invocation(getenv).Workspace(); workspace != "" {
		return workspace
	}

	return paneWorkspace(getenv)
}

func newHerdrCLI(env environment) *herdr.CLI {
	return herdr.NewCLI(env.getenv(herdrBinEnv), env.runHerdr)
}

func paneTarget(env environment) (herdr.Target, error) {
	return workspaceTarget(env, paneWorkspace(env.getenv))
}

func invocationTarget(env environment) (herdr.Target, error) {
	return workspaceTarget(env, invocationWorkspace(env.getenv))
}

func workspaceTarget(env environment, workspace string) (herdr.Target, error) {
	dir := stateDir(env)

	if dir == "" {
		return herdr.Target{}, errNoStateDir
	}

	return herdr.NewTarget(dir, workspace), nil
}

func newUIConfig(opts options, env environment) ui.Config {
	palette, themeErr := env.loadTheme()
	cache, cacheErr := imageCache(env)

	return ui.Config{
		Connect:    connector(opts, env),
		ConfigPath: configPath(env),
		Binary:     binaryPath(env.executable),
		Palette:    palette,
		Opener:     opener.New(env.goos, env.command),
		Platform:   env.goos,
		Cache:      cache,
		Warnings:   nonNil(themeErr, cacheErr),
		Now:        env.now,
	}
}

func connector(opts options, env environment) ui.ConnectFunc {
	flags := config.Settings{Site: opts.site, Email: opts.email, Images: opts.images}

	return func(ctx context.Context) (ui.Session, error) {
		settings, err := config.Resolve(ctx, flags, configPath(env), env.command)
		session := ui.Session{Site: settings.Site, Email: settings.Email, Images: images.Resolve(settings.Images)}

		if err != nil {
			return session, err
		}

		token, err := jira.LoadToken(settings.Email, env.tokens)

		if err != nil {
			return session, err
		}

		session.Client = jira.NewClient(settings.Site, settings.Email, token)

		return session, nil
	}
}

func configPath(env environment) string {
	return config.FilePath(env.getenv, env.userConfigDir)
}

func binaryPath(executable func() (string, error)) string {
	path, err := executable()

	if err != nil {
		return ""
	}

	return path
}

func login(opts options, env environment) error {
	email, err := loginEmail(opts, env)

	if err != nil {
		return err
	}

	token, err := readToken(env, email)

	if err != nil {
		return err
	}

	if err := jira.SaveToken(email, token, env.tokens); err != nil {
		return err
	}

	fmt.Fprintf(env.stdout, "stored the Jira API token for %s\n", email)

	return nil
}

func loginEmail(opts options, env environment) (string, error) {
	if opts.email != "" {
		return opts.email, nil
	}

	flags := config.Settings{Site: opts.site}
	settings, err := config.Resolve(context.Background(), flags, configPath(env), env.command)

	if settings.Email != "" {
		return settings.Email, nil
	}

	if errors.Is(err, config.ErrNotConfigured) {
		return "", errors.New("no Atlassian email: pass --email, set email in the config file or log in with acli jira auth login")
	}

	return "", err
}

func readToken(env environment, email string) (string, error) {
	if !env.isTerminal() {
		return readLine(env.stdin)
	}

	fmt.Fprintf(env.stdout, "Jira API token for %s (input hidden): ", email)
	secret, err := env.readHidden()
	fmt.Fprintln(env.stdout)

	if err != nil {
		return "", fmt.Errorf("read token: %w", err)
	}

	return string(secret), nil
}

func readLine(reader io.Reader) (string, error) {
	line, err := bufio.NewReader(reader).ReadString('\n')

	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("read token from stdin: %w", err)
	}

	return line, nil
}

func imageCache(env environment) (images.Cache, error) {
	dir := stateDir(env)

	if dir == "" {
		return images.Cache{}, errNoStateDir
	}

	cache := images.NewCache(dir)

	return cache, cache.Cleanup(env.now())
}

func stateDir(env environment) string {
	if dir := strings.TrimSpace(env.getenv(stateDirEnv)); dir != "" {
		return dir
	}

	dir, err := env.userCacheDir()

	if err != nil || dir == "" {
		return ""
	}

	return filepath.Join(dir, herdr.PluginID)
}

func nonNil(errs ...error) []error {
	var kept []error

	for _, err := range errs {
		if err != nil {
			kept = append(kept, err)
		}
	}

	return kept
}

func runProgram(cfg ui.Config) error {
	_, err := newProgram(ui.New(cfg)).Run()

	return err
}

func newProgram(model tea.Model, options ...tea.ProgramOption) *tea.Program {
	return tea.NewProgram(model, append([]tea.ProgramOption{tea.WithImageProtocol(tea.ImageProtocolKitty)}, options...)...)
}
