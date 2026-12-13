package main

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/tbuddy/la-famille/internal/config"
)

func (p *performance) handleKey(key string) bool {
	switch key {
	case "left":
		p.act = (p.act + act(len(acts)) - 1) % act(len(acts))
	case "right":
		p.act = (p.act + 1) % act(len(acts))
	case " ":
		if !p.paused {
			p.trick = trickFrames
		}
		return true
	default:
		return false
	}
	p.frame, p.trick = 0, 0
	return true
}

func (p performance) art(width, height int) string {
	if height < 6 || width < 8 {
		return ""
	}
	switch lipgloss.ColorProfile().Name() {
	case "TrueColor", "ANSI256":
		if width >= spriteWidth*2 && height >= spriteHeight {
			return p.pixelArt(2)
		}
		if width >= spriteWidth && height >= spriteHeight/2 {
			return p.pixelArt(1)
		}
	}
	return lipgloss.PlaceHorizontal(min(width, spriteWidth), lipgloss.Center, animatedRaoul(p.frame/2))
}

func (p performance) pauseHint() string {
	if p.paused {
		return warningBadge.Render("p: Resume")
	}
	return "p: Pause"
}

func (m model) terminalSize() (int, int) {
	w, h := m.width, m.height
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 24
	}
	return w, h
}

func (m model) stageView() string {
	w, h := m.terminalSize()
	p := m.show
	var lines []string
	if m.screen == screenServe {
		p.act = skater
		port := m.cfg.Port
		if port == 0 {
			port = config.DefaultConfig().Port
		}
		lines = append(lines, titleStyle.Render(fmt.Sprintf("http://127.0.0.1:%d", port)))
		watch := "Watch Mode: DISABLED"
		if m.cfg.WatchMode {
			watch = "Watch Mode: ENABLED"
			if w >= 40 {
				watch += " (Live Reload active)"
			}
		}
		lines = append(lines, watch, successBadge.Render("Server Status: RUNNING")+" "+pulseDots(p.frame))
		switch {
		case m.rebuildFailed:
			p.act = janitor
			lines = append(lines, errorBadge.Render("Rebuild failed (d)"))
		case m.stats != nil && m.stats.ErrorCount > 0:
			p.act = janitor
			lines = append(lines, warningBadge.Render(fmt.Sprintf("%d build errors (d)", m.stats.ErrorCount)))
		case m.stats != nil:
			lines = append(lines, fmt.Sprintf("%d pages in %d ms", m.stats.PageCount, m.stats.Duration.Milliseconds()))
		}
		lines = append(lines, "Esc/q: Stop    "+p.pauseHint())
	} else {
		a := acts[p.act]
		name := fmt.Sprintf("Just Raoul  /  %s", a.name)
		trick := "Space: " + a.trick
		if p.paused {
			trick = "Paused"
		} else if p.trick > 0 {
			trick = headerStyle.Render("✦ " + a.trick + "! ✦")
		}
		lines = append(lines, titleStyle.Render(name), "←/→ Act   "+trick, "Esc/q: Menu   "+p.pauseHint())
	}
	if w >= 44 {
		lines = append(lines, subtleStyle.Render("d for diagnostics   ·   ?/h for help"))
	}
	art := p.art(w, h-len(lines))
	if art != "" {
		if h >= lipgloss.Height(art)+len(lines)+2 {
			art += "\n"
		}
		lines = append([]string{art}, lines...)
	}
	block := lipgloss.NewStyle().MaxWidth(w).MaxHeight(h).Render(lipgloss.JoinVertical(lipgloss.Center, lines...))
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, block)
}

var focusStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("212")).
	Bold(true).Underline(true).Background(lipgloss.Color("236"))

func marquee(w, h int) string {
	if h < 30 || w < 74 {
		return titleStyle.Render("✦  L A   F A M I L L E  ✦")
	}
	rows := []string{
		"██     ▄███▄     █████  ▄███▄  ██▄ ▄██  ████  ██     ██     █████",
		"██     ██ ██     ██     ██ ██  ███████   ██   ██     ██     ██   ",
		"██     █████     ████   █████  ██ ▀ ██   ██   ██     ██     ████ ",
		"██     ██ ██     ██     ██ ██  ██   ██   ██   ██     ██     ██   ",
		"█████  ██ ██     ██     ██ ██  ██   ██  ████  █████  █████  █████",
	}
	for i, color := range []string{"229", "215", "205", "177", "105"} {
		rows[i] = lipgloss.NewStyle().Foreground(lipgloss.Color(color)).Render(rows[i])
	}
	return strings.Join(rows, "\n")
}

func (m model) menuKeys(w int) string {
	nav := "↑/k ↓/j   Enter/Space: Select   m: Menu"
	keys := "d: Diagnostics   w: Watch   ?: Help   q: Quit"
	if w < 52 {
		keys = "d: Logs   w: Watch   ?: Help   q: Quit"
		nav = "↑/k ↓/j  Enter: Go  m: Menu"
	}
	if w >= 104 {
		return nav + "   " + keys + "   " + m.show.pauseHint()
	}
	return nav + "   " + m.show.pauseHint() + "\n" + keys
}

func (m model) menuView() string {
	w, h := m.terminalSize()
	p := m.show
	choice := m.choices[m.cursor]
	p.act, p.trick = choice.act, 0
	menu := []string{headerStyle.Render("🍔 OCTOBURGER MENU")}
	if !m.menuOpen {
		menu = append(menu, "Press m to open")
	} else {
		for i, option := range m.choices {
			line := "  " + option.label
			if i == m.cursor {
				line = titleStyle.Render("✦ ") + focusStyle.Render(option.label)
			}
			menu = append(menu, line)
		}
		if h >= 19 && w >= 40 {
			menu = append(menu, "", accentStyle.Render(choice.hint))
		}
	}
	if w < 40 || h < 16 {
		if h < len(menu)+1 && m.menuOpen {
			count := max(1, h-2)
			first := min(m.cursor, len(m.choices)-count)
			menu = append(menu[:1], menu[first+1:first+count+1]...)
		}
		return lipgloss.NewStyle().MaxWidth(w).MaxHeight(h).Render(strings.Join(menu, "\n") + "\n↑/↓ Enter  m: Menu  ?: Help  q")
	}

	title, keys := marquee(w, h), m.menuKeys(w)
	available := h - lipgloss.Height(title) - lipgloss.Height(keys)
	status := m.statusLines()
	heading := headerStyle.Render("DASHBOARD STATUS")
	items := lipgloss.NewStyle().Width(22).Render(strings.Join(menu, "\n"))
	var body string
	if w >= 108 && h >= 21 {
		panel := panelBorder.Width(32).Render(heading + "\n\n" + strings.Join(status, "\n"))
		body = lipgloss.JoinHorizontal(lipgloss.Center, p.art(spriteWidth, 16), "  ", items, "  ", panel)
	} else {
		// Keep the commands and shortcuts in view before spending rows on art.
		rows := []string{heading}
		for i := 0; i < len(status); i += 2 {
			line := status[i]
			if i+1 < len(status) {
				line = lipgloss.PlaceHorizontal(min(26, w/2), lipgloss.Left, line) + status[i+1]
			}
			rows = append(rows, line)
		}
		space := available - lipgloss.Height(items)
		rows = rows[:min(len(rows), max(0, space))]
		for i, row := range rows {
			rows[i] = lipgloss.NewStyle().MaxWidth(w).Render(row)
		}
		art := p.art(w-24, available-len(rows))
		body = lipgloss.JoinHorizontal(lipgloss.Center, art, "  ", items)
		if len(rows) > 0 {
			dashboard := lipgloss.JoinVertical(lipgloss.Center, rows[0], strings.Join(rows[1:], "\n"))
			body = lipgloss.JoinVertical(lipgloss.Center, body, dashboard)
		}
	}
	gap := ""
	if available >= lipgloss.Height(body)+2 {
		gap = "\n"
	}
	block := lipgloss.JoinVertical(lipgloss.Center, title+gap, body, gap+keys)
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, block)
}
