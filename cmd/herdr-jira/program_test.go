package main

import (
	"io"
	"testing"

	tea "charm.land/bubbletea/v2"
)

type imageProbe struct {
	protocol tea.ImageProtocol
}

func (p *imageProbe) Init() tea.Cmd {
	return tea.RequestImageSupport
}

func (p *imageProbe) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if support, ok := msg.(tea.ImageSupportMsg); ok {
		p.protocol = support.Protocol

		return p, tea.Quit
	}

	return p, nil
}

func (p *imageProbe) View() tea.View {
	return tea.NewView("")
}

func TestProgramDrawsImagesWithKittyGraphics(t *testing.T) {
	input, feed := io.Pipe()
	defer feed.Close()

	probe := &imageProbe{}
	program := newProgram(probe, tea.WithInput(input), tea.WithOutput(io.Discard), tea.WithoutSignals())

	if _, err := program.Run(); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if probe.protocol != tea.ImageProtocolKitty {
		t.Fatalf("image protocol %v, want Kitty graphics (herdr answers the query itself)", probe.protocol)
	}
}
