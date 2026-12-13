package main

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/tbuddy/la-famille/internal/config"
	"github.com/tbuddy/la-famille/internal/generator"
)

func TestRaoulShow(t *testing.T) {
	m := initialModel(config.Config{})
	send := func(msg tea.Msg) tea.Cmd {
		next, cmd := m.Update(msg)
		m = next.(model)
		return cmd
	}
	key := func(r rune) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}} }
	if send(tea.WindowSizeMsg{Width: 80, Height: 24}) == nil {
		t.Fatal("no menu animation scheduled")
	}
	for range m.choices {
		if m.choices[m.cursor].label == "Just Raoul" {
			break
		}
		send(tea.KeyMsg{Type: tea.KeyDown})
	}
	if send(tea.KeyMsg{Type: tea.KeyEnter}) != nil {
		t.Fatal("entering the show scheduled a second animation clock")
	}
	if m.screen != screenRaoul || !strings.Contains(m.View(), "Space") {
		t.Fatalf("missing performance controls:\n%s", m.View())
	}
	for _, name := range []string{"Skater", "Maestro", "Janitor", "Raoul(s)"} {
		send(tea.KeyMsg{Type: tea.KeyRight})
		if !strings.Contains(m.View(), name) {
			t.Fatalf("missing act %q:\n%s", name, m.View())
		}
	}
	send(tea.KeyMsg{Type: tea.KeyLeft})
	before := m.View()
	send(tea.KeyMsg{Type: tea.KeySpace})
	if !strings.Contains(before, "Janitor") || before == m.View() {
		t.Fatal("expected a visible Janitor trick")
	}
	send(key('p'))
	still := m.View()
	if cmd := send(tickMsg{}); cmd != nil || m.View() != still {
		t.Fatal("paused performance changed or scheduled a tick")
	}
	if send(key('p')) == nil {
		t.Fatal("unpausing did not restart animation")
	}
	for _, drawer := range []rune{'?', 'd'} {
		send(key(drawer))
		if send(tickMsg{}) != nil {
			t.Fatal("hidden stage kept ticking")
		}
		if send(tea.KeyMsg{Type: tea.KeyEsc}) == nil || !strings.Contains(m.View(), "Janitor") {
			t.Fatal("returning from drawer did not resume the act")
		}
	}
	send(tea.KeyMsg{Type: tea.KeyEsc})
	if m.screen != screenMenu || m.choices[m.cursor].label != "Just Raoul" {
		t.Fatal("lost menu position")
	}
}

func TestRaoulWatchReactions(t *testing.T) {
	m := initialModel(config.Config{WatchMode: true})
	m.screen = screenServe
	next, _ := m.Update(statsUpdateMsg{err: errors.New("bad template")})
	m = next.(model)
	if view := m.View(); !strings.Contains(view, "Rebuild failed") || !strings.Contains(view, "RUNNING") {
		t.Fatalf("a rebuild failure is not a server failure:\n%s", view)
	}
	next, _ = m.Update(statsUpdateMsg{res: generator.BuildResult{PageCount: 7}})
	m = next.(model)
	if view := m.View(); strings.Contains(view, "Rebuild failed") || !strings.Contains(view, "7 pages") || m.show.trick == 0 {
		t.Fatalf("missing recovery after rebuild:\n%s", view)
	}
}

func TestRaoulFrames(t *testing.T) {
	for a := range acts {
		p := performance{act: act(a)}
		idle := p.pixels()
		p.trick = trickFrames
		if p.pixels() == idle {
			t.Fatalf("act %d has no trick", a)
		}
		for frame := range 48 {
			p.frame, p.trick = frame, max(0, trickFrames-frame)
			for _, scale := range []int{1, 2} {
				view := p.pixelArt(scale)
				if lipgloss.Width(view) != spriteWidth*scale || lipgloss.Height(view) != spriteHeight*scale/2 {
					t.Fatalf("unstable dimensions for act %d at frame %d", a, frame)
				}
			}
		}
	}
}

func TestRaoulTerminalSizes(t *testing.T) {
	for _, size := range [][2]int{{32, 12}, {40, 16}, {50, 24}, {80, 24}, {108, 21}, {110, 37}, {160, 48}} {
		m := initialModel(config.Config{WatchMode: true})
		m.width, m.height = size[0], size[1]
		for screen, hint := range map[screen]string{
			screenMenu: "Build Site", screenRaoul: "Space", screenServe: "Esc",
		} {
			m.screen = screen
			view := m.View()
			if lipgloss.Width(view) > m.width || lipgloss.Height(view) > m.height || !strings.Contains(view, hint) {
				t.Errorf("screen %d at %dx%d missing %q or overflowing (%dx%d):\n%s",
					screen, m.width, m.height, hint, lipgloss.Width(view), lipgloss.Height(view), view)
			}
		}
	}
}
