package ui

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/Ribas160/herdr-jira/internal/config"
	"github.com/Ribas160/herdr-jira/internal/jira"
	"github.com/Ribas160/herdr-jira/internal/theme"
)

var rateLimitErr = &jira.APIError{Status: 429}

func withoutEmail(h *harness, connectErr error) {
	client := h.client

	h.model.connect = func(context.Context) (Session, error) {
		if connectErr != nil {
			return Session{Site: testSite}, connectErr
		}

		return Session{Client: client, Site: testSite}, nil
	}
}

func startLoading(h *harness) {
	msgs := runCmd(h.model.Init())
	msgs = h.deliver(msgs)
	h.deliver(msgs)
}

func startWithPreview(h *harness) {
	h.startLoaded()
	h.firePreview()
}

func failRefresh(err error, after time.Duration) func(*harness) {
	return func(h *harness) {
		startWithPreview(h)
		h.clock.advance(after)
		h.client.searchErr = err
		h.settle(h.press("r"))
	}
}

func TestStatesGolden(t *testing.T) {
	tests := []struct {
		name  string
		rows  []sampleRow
		setup func(h *harness)
	}{
		{name: "loading", setup: startLoading},
		{
			name: "empty",
			setup: func(h *harness) {
				h.startLoaded()
				h.client.pages = []jira.Page{pageOf("")}
				h.settle(runCmd(h.model.setSearchText("invoice pdf")))
			},
		},
		{name: "refresh_failed", rows: sampleRows, setup: failRefresh(jira.ErrTimeout, 3*time.Minute)},
		{name: "rate_limited_refresh", rows: sampleRows, setup: failRefresh(rateLimitErr, time.Minute)},
		{
			name: "rate_limited",
			rows: sampleRows,
			setup: func(h *harness) {
				startWithPreview(h)
				h.press("r")
				h.model.noteRateLimit(8 * time.Second)
			},
		},
		{
			name: "rate_limited_first_load",
			setup: func(h *harness) {
				h.client.meErr = rateLimitErr
				h.start()
			},
		},
		{
			name: "first_load_error",
			setup: func(h *harness) {
				h.client.meErr = jira.ErrTimeout
				h.start()
			},
		},
		{
			name: "token_missing",
			setup: func(h *harness) {
				withoutEmail(h, jira.ErrNoToken)
				h.start()
			},
		},
		{
			name: "token_rejected",
			setup: func(h *harness) {
				withoutEmail(h, nil)
				h.client.meErr = &jira.APIError{Status: 401}
				h.start()
			},
		},
		{
			name: "not_configured",
			setup: func(h *harness) {
				h.model.connect = func(context.Context) (Session, error) {
					return Session{}, config.ErrNotConfigured
				}
				h.start()
			},
		},
		{
			name:  "already_running",
			setup: useAlreadyRunning,
		},
		{
			name: "setup_failed",
			setup: func(h *harness) {
				withoutEmail(h, errors.New("read jira token from the system keyring: no Secret Service on the session bus"))
				h.start()
			},
		},
		{
			name: "startup_warning",
			setup: func(h *harness) {
				h.model.toast = warningToast([]error{errors.New("parse herdr config ~/.config/herdr/config.toml: toml: line 3: expected '='")})
				startWithPreview(h)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := loadedClient(pageOf("", ticket("SHOP-1")))

			if tt.rows != nil {
				client = sampleClient(tt.rows)
			}

			h := newSizedHarness(t, client, 140, 40)
			tt.setup(h)

			teatest.RequireEqualOutput(t, []byte(h.model.View().Content))
		})
	}
}

func TestLoadingShowsSkeletonRows(t *testing.T) {
	h := newHarness(t, loadedClient(pageOf("", ticket("SHOP-1"))))
	startLoading(h)

	text := viewText(h.model)
	requireContains(t, text, "loading…", "Loading tickets · assignee me · project all · status not done")

	if got := strings.Count(h.model.View().Content, "48;2;49;50;68m"); got != len(skeletonWidths) {
		t.Fatalf("solid skeleton bars = %d, want %d:\n%s", got, len(skeletonWidths), text)
	}

	if got := strings.Count(h.model.View().Content, "48;2;"+fadedRGB()+"m"); got != len(skeletonWidths) {
		t.Fatalf("faded skeleton bars = %d, want %d", got, len(skeletonWidths))
	}
}

func fadedRGB() string {
	faded := blend(color.RGBA{0x1e, 0x1e, 0x2e, 0xff}, color.RGBA{0x31, 0x32, 0x44, 0xff}, skeletonFadeAlpha).(color.RGBA)

	return fmt.Sprintf("%d;%d;%d", faded.R, faded.G, faded.B)
}

func TestSkeletonWidthsFollowTheListWidth(t *testing.T) {
	h := newHarness(t, loadedClient())

	tests := []struct {
		width   int
		percent int
		want    int
	}{
		{width: 141, percent: 62, want: 86},
		{width: 141, percent: 30, want: 42},
		{width: 1, percent: 50, want: 1},
	}

	for _, tt := range tests {
		h.model.width = tt.width

		if got := h.model.skeletonWidth(tt.percent); got != tt.want {
			t.Errorf("skeletonWidth(%d) at width %d = %d, want %d", tt.percent, tt.width, got, tt.want)
		}
	}
}

func TestBlend(t *testing.T) {
	black := color.RGBA{0, 0, 0, 0xff}
	white := color.RGBA{0xff, 0xff, 0xff, 0xff}

	tests := []struct {
		alpha float64
		want  color.RGBA
	}{
		{alpha: 0, want: black},
		{alpha: 1, want: white},
		{alpha: 0.6, want: color.RGBA{153, 153, 153, 0xff}},
	}

	for _, tt := range tests {
		if got := blend(black, white, tt.alpha); got != tt.want {
			t.Errorf("blend(%v) = %v, want %v", tt.alpha, got, tt.want)
		}
	}
}

func TestRateLimitStatusCountsDown(t *testing.T) {
	h := newHarness(t, loadedClient(pageOf("", ticket("SHOP-1"))))
	h.startLoaded()
	h.press("r")
	h.model.noteRateLimit(8 * time.Second)

	requireContains(t, viewText(h.model), "Jira rate limit · retrying in 8s")

	h.clock.advance(2500 * time.Millisecond)
	requireContains(t, viewText(h.model), "Jira rate limit · retrying in 6s")

	h.clock.advance(6 * time.Second)

	if text := viewText(h.model); strings.Contains(text, "rate limit") {
		t.Fatalf("rate limit status kept after the wait:\n%s", text)
	}
}

func TestRateLimitNoticeFromJiraReachesHeader(t *testing.T) {
	client := loadedClient(pageOf("", ticket("SHOP-1")))
	h := newHarness(t, client)
	h.startLoaded()
	client.retryWait = 8 * time.Second

	msgs := h.press("r")

	requireContains(t, viewText(h.model), "Jira rate limit · retrying in 8s")

	h.settle(msgs)

	if text := viewText(h.model); strings.Contains(text, "rate limit") {
		t.Fatalf("rate limit status kept after the list arrived:\n%s", text)
	}
}

func TestRateLimitStatusClearsWhenTheListArrives(t *testing.T) {
	h := newHarness(t, loadedClient(pageOf("", ticket("SHOP-1"))))
	h.startLoaded()
	msgs := h.press("r")
	h.model.noteRateLimit(8 * time.Second)
	h.settle(msgs)

	text := viewText(h.model)

	if strings.Contains(text, "rate limit") {
		t.Fatalf("rate limit status kept after the list arrived:\n%s", text)
	}

	requireContains(t, text, "↻ updated 0s ago · every 60s")
}

func TestRateLimitStillLimitedShowsBanner(t *testing.T) {
	client := loadedClient(pageOf("", ticket("SHOP-1")))
	h := newHarness(t, client)
	h.startLoaded()
	h.clock.advance(time.Minute)
	client.searchErr = rateLimitErr
	msgs := h.press("r")
	h.model.noteRateLimit(8 * time.Second)
	h.clock.advance(8 * time.Second)
	h.settle(msgs)

	requireContains(t, viewText(h.model),
		"✗ refresh failed · data from 1m ago",
		"✗ Refresh failed: Jira rate limit (429 Too Many Requests). Showing the list from 1 min ago.",
		"SHOP-1",
	)
}

func useAlreadyRunning(h *harness) {
	after := h.model.after
	h.model = New(Config{Connect: h.connector.connect, Palette: theme.Mocha(), Now: h.clock.Now, AlreadyRunning: true})
	h.model.after = after
	h.model.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
}

func TestAlreadyRunningScreen(t *testing.T) {
	h := newHarness(t, loadedClient(pageOf("", ticket("SHOP-1"))))
	useAlreadyRunning(h)
	h.settle(runCmd(h.model.Init()))

	if h.model.screen != screenRunning {
		t.Fatalf("screen %v, want already running", h.model.screen)
	}

	text := viewText(h.model)
	requireContains(t, text,
		"herdr-jira is already running",
		"Another herdr-jira pane is open in this workspace.",
		"any key closes this pane",
		"any key close",
	)

	if len(h.client.calls) != 0 || strings.Contains(text, "loading") {
		t.Fatalf("jira called after already running: %v\n%s", h.client.calls, text)
	}
}

func TestAlreadyRunningAnyKeyQuits(t *testing.T) {
	for _, key := range []string{"x", "r", "/", "esc", "enter"} {
		t.Run(key, func(t *testing.T) {
			h := newHarness(t, loadedClient(pageOf("", ticket("SHOP-1"))))
			useAlreadyRunning(h)

			if msgs := h.press(key); !hasMsg[tea.QuitMsg](msgs) {
				t.Fatalf("key %q returned %v, want quit", key, msgs)
			}
		})
	}
}

func TestAlreadyRunningSkipsAutoRefresh(t *testing.T) {
	h := newHarness(t, loadedClient(pageOf("", ticket("SHOP-1"))))
	useAlreadyRunning(h)
	searches := len(h.client.searches)
	h.clock.advance(2 * refreshInterval)

	h.settle(h.send(clockTickMsg{}))

	if len(h.client.searches) != searches {
		t.Fatalf("refreshed on the already running screen: %d searches", len(h.client.searches))
	}
}

func TestAlreadyRunningFromConfig(t *testing.T) {
	connector := &fakeConnector{client: loadedClient(pageOf("", ticket("SHOP-1")))}
	model := New(Config{Connect: connector.connect, Palette: theme.Mocha(), AlreadyRunning: true})
	model.Update(tea.WindowSizeMsg{Width: 140, Height: 40})

	if cmd := model.Init(); cmd != nil {
		t.Fatalf("Init returned %v, want nothing to start", runCmd(cmd))
	}

	if model.screen != screenRunning || connector.attempts != 0 {
		t.Fatalf("screen %v, connect attempts %d", model.screen, connector.attempts)
	}

	requireContains(t, viewText(model), "herdr-jira is already running", "any key close")

	_, cmd := model.Update(keyPress("x"))

	if !hasMsg[tea.QuitMsg](runCmd(cmd)) {
		t.Fatal("a key must quit the already running pane")
	}
}
