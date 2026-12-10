package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

const clockInterval = time.Second

type clockTickMsg struct{}

func (m *Model) clockTick() tea.Cmd {
	return m.after(clockInterval, func(time.Time) tea.Msg {
		return clockTickMsg{}
	})
}
