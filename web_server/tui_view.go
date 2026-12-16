package main

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

const minWidth, minHeight = 64, 20

func (m *tui) View() string {
	if m.width == 0 {
		return ""
	}
	if m.width < minWidth || m.height < minHeight {
		return fmt.Sprintf("Please make the terminal at least %d by %d.", minWidth, minHeight)
	}
	body := m.height - 2
	var content string
	switch m.mode {
	case modeSettings:
		content = panel("settings", m.settingsView(), m.width, body, colAccent)
	case modePorts:
		content = panel("pair a board", m.portsView(), m.width, body, colBoard)
	case modeForm:
		content = panel(m.form.title, m.formView(), m.width, body, colAccent)
	case modeBusy:
		dots := strings.Repeat(".", int(m.now.Unix()%4))
		content = panel("please wait", "\n"+styText.Render(m.busy+dots), m.width, body, colAccent)
	default:
		content = m.mainView(m.width, body)
	}
	return m.titleLine() + "\n" + content + "\n" + m.footer()
}

func (m *tui) titleLine() string {
	left := " " + styAccent.Render("limitd") + " " + styMuted.Render(version)
	right := styMuted.Render(m.now.Format("Mon 3:04:05pm")) + " "
	if m.err == nil {
		right = styMuted.Render(fmt.Sprintf("checks every %ds   ", m.state.PollSeconds)) + right
	}
	return spread(left, right, m.width)
}

func (m *tui) footer() string {
	if m.notice != "" {
		style := styGood
		if m.noticeBad {
			style = styBad
		}
		return " " + lipgloss.NewStyle().MaxWidth(m.width-2).Render(style.Render(firstLine(m.notice)))
	}
	var keys []string
	switch m.mode {
	case modeMain:
		service := "stop service"
		if m.err != nil {
			service = "start service"
		}
		keys = []string{"p", "pair", "c", "settings", "f", "face", "r", "rotate", "[ ]", "light", "space", "check now", "s", service, "q", "quit"}
	case modeSettings:
		keys = []string{"↑↓", "choose", "←→", "change", "enter", "edit", "i", "sign in", "d", "hide or remove", "esc", "back"}
	case modePorts:
		keys = []string{"↑↓", "choose", "enter", "pair", "r", "look again", "esc", "back"}
	case modeForm:
		keys = []string{"enter", "next", "↑↓", "move", "esc", "cancel"}
	}
	var b strings.Builder
	for i := 0; i+1 < len(keys); i += 2 {
		b.WriteString(" " + styAccent.Render(keys[i]) + " " + styMuted.Render(keys[i+1]) + " ")
	}
	return lipgloss.NewStyle().MaxWidth(m.width).Render(b.String())
}

func (m *tui) mainView(w, h int) string {
	if m.err != nil {
		return panel("limits", m.problemView(), w, h, colWarn)
	}
	events := 7
	if h < 26 {
		events = 4
	}
	top := h - events
	log := panel("events", m.eventsView(events-2, w-4), w, events, colMuted)
	if w < 96 { // narrow: limits above the board
		board := 8
		return panel("limits", m.limitsView(w-4, top-board-2), w, top-board, colGood) + "\n" +
			panel("board", m.boardView(w-4), w, board, colBoard) + "\n" + log
	}
	side := 40
	credits := 0
	if n := len(m.state.Snapshot.Credits); n > 0 {
		credits = 2 + 3*n - 1
	}
	right := panel("board", m.boardView(side-4), side, top-credits, colBoard)
	if credits > 0 {
		right += "\n" + panel("api credit", m.creditsView(side-4), side, credits, colCredit)
	}
	left := panel("limits", m.limitsView(w-side-4, top-2), w-side, top, colGood)
	return lipgloss.JoinHorizontal(lipgloss.Top, left, right) + "\n" + log
}

func (m *tui) problemView() string {
	if errors.Is(m.err, errNotRunning) {
		return "\n" + styBold.Render("The background service is not running.") + "\n\n" +
			styText.Render("Press ") + styAccent.Render("s") + styText.Render(" to start it now and at every login.") + "\n" +
			styMuted.Render("It needs no administrator rights, and s stops it again.")
	}
	return "\n" + styBad.Render(m.err.Error())
}

func (m *tui) limitsView(w, h int) string {
	now := m.now.Unix()
	var lines []string
	accounts := m.state.Snapshot.Accounts
	used := 0
	for _, a := range accounts {
		used += 2 + 3*len(a.Limits)
	}
	if used-2 > h { // the last two lines are empty
		return m.limitsTable(w, h)
	}
	graphHeight := 0
	if len(accounts) > 0 {
		graphHeight = clamp((h-used)/len(accounts)-1, 0, 16)
	}
	for _, a := range accounts {
		age := "no reading yet"
		if a.AsOf > 0 {
			age = duration(now-a.AsOf) + " ago"
		}
		lines = append(lines, spread(styBold.Render(a.Name)+" "+styAccent.Render(a.Plan), styMuted.Render(age), w))
		for _, l := range a.Limits {
			left := percentLeft(l, now)
			name := styText.Render(fmt.Sprintf("%-10s", l.Label))
			percent := levelStyle(left).Bold(true).Render(fmt.Sprintf("%3.0f%% left", left))
			lines = append(lines, spread(name+percent, styMuted.Render(resetText(l, now)), w), meter(left, w), "")
		}
		if len(a.Limits) > 0 && graphHeight >= 3 {
			l := a.Limits[0]
			lines = append(lines, styMuted.Render(l.Label+" use, last 5 hours"))
			lines = append(lines, graph(m.state.History[historyKey(a.Name, l.Label)], now-sessionWindow, now, w, graphHeight-1)...)
		}
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

const oldAfter = 20 * 60 // seconds, kOldAfter in the firmware

// limitsTable shows one account per line, when there is no room for more.
func (m *tui) limitsTable(w, h int) string {
	now := m.now.Unix()
	accounts := m.state.Snapshot.Accounts
	more := 0
	if len(accounts) > h {
		more = len(accounts) - (h - 1)
		accounts = accounts[:h-1]
	}
	first := 0
	titles := make([]string, len(accounts))
	for i, a := range accounts {
		tag := styAccent.Render(a.Plan)
		if a.AsOf > 0 && now-a.AsOf > oldAfter {
			tag = styWarn.Render(duration(now-a.AsOf) + " old")
		}
		titles[i] = styBold.Render(a.Name) + " " + tag
		if n := lipgloss.Width(titles[i]); n > first {
			first = n
		}
	}
	first = clamp(first, 8, w*2/5)
	column := (w - first) / 2 // two spaces, then the cell
	left := lipgloss.NewStyle().Width(first).MaxWidth(first).MaxHeight(1)

	var lines []string
	if h > len(accounts) && more == 0 {
		lines = append(lines, styMuted.Render(fmt.Sprintf("%-*s  %-*s  %s", first, "", column-2, "Session left", "Week left")))
	}
	gap := h >= len(lines)+2*len(accounts)-1
	for i, a := range accounts {
		line := left.Render(titles[i])
		if len(a.Limits) == 0 {
			line += "  " + styMuted.Render("no reading yet")
		}
		for j := 0; j < 2 && j < len(a.Limits); j++ {
			line += "  " + limitCell(a.Limits[j], now, column-2)
		}
		if gap && i > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, line)
	}
	if more > 0 {
		lines = append(lines, styMuted.Render(fmt.Sprintf("%d more, make the terminal taller to see them", more)))
	}
	return strings.Join(lines, "\n")
}

// limitCell is a short bar, what is left, and the time until the reset.
func limitCell(l Limit, now int64, w int) string {
	left := percentLeft(l, now)
	reset := "--"
	if l.Resets != 0 && now >= l.Resets {
		reset = "reset"
	} else if l.Resets != 0 {
		reset = duration(l.Resets - now)
	}
	numbers := levelStyle(left).Bold(true).Render(fmt.Sprintf("%4.0f%%", left)) + styMuted.Render(fmt.Sprintf(" %7s", reset))
	return meter(left, clamp(w-lipgloss.Width(numbers), 0, 40)) + numbers
}

func (m *tui) boardView(w int) string {
	s := m.state
	if !s.Paired {
		return styText.Render("No board yet.") + "\n" + styText.Render("Plug it in and press ") + styAccent.Render("p") + styText.Render(".")
	}
	b := s.Board
	status := styBad.Render("● not reachable")
	if s.Via != "" {
		status = styGood.Render("● " + s.Via)
	}
	lines := []string{spread(status, styMuted.Render(b.Host), w)}
	if s.Via == "" {
		return strings.Join(append(lines, "", lipgloss.NewStyle().Width(w).Render(styMuted.Render(s.Link))), "\n")
	}
	row := func(name, value string) {
		lines = append(lines, spread(styMuted.Render(name), styText.Render(value), w))
	}
	if len(b.Faces) == 0 {
		return strings.Join(append(lines, "", styWarn.Render("Older firmware."), styMuted.Render("Flash version 0.2 for faces.")), "\n")
	}
	row("Face", fmt.Sprintf("%s  %d/%d", b.Faces[b.Face%len(b.Faces)], b.Face+1, len(b.Faces)))
	row("Rotation", fmt.Sprintf("%d°", b.Rotation*90))
	row("Light", fmt.Sprintf("%d%%", b.Brightness*100/255))
	if b.IP != "" {
		row("Network", fmt.Sprintf("%s  %d dBm", b.IP, b.RSSI))
	}
	row("Firmware", b.FW)
	row("Frame", fmt.Sprintf("%d ms, %d KB free", b.DrawMS, b.Heap/1024))
	lines = append(lines, "")
	for i, name := range b.Faces {
		if i == b.Face {
			lines = append(lines, styAccent.Render("▸ "+name))
		} else {
			lines = append(lines, styMuted.Render("  "+name))
		}
	}
	return strings.Join(lines, "\n")
}

func (m *tui) creditsView(w int) string {
	var lines []string
	for i, c := range m.state.Snapshot.Credits {
		if i > 0 {
			lines = append(lines, "")
		}
		if c.Total <= 0 {
			lines = append(lines, spread(styText.Render(c.Name), styText.Render(fmt.Sprintf("$%.2f spent", c.Used)), w), "")
			continue
		}
		left := c.Total - c.Used
		if left < 0 {
			left = 0
		}
		lines = append(lines, spread(styText.Render(c.Name), styText.Render(fmt.Sprintf("$%.2f left", left)), w), meter(left/c.Total*100, w))
	}
	return strings.Join(lines, "\n")
}

func (m *tui) eventsView(rows, w int) string {
	events := m.state.Events
	if len(events) > rows {
		events = events[len(events)-rows:]
	}
	var lines []string
	for _, e := range events {
		lines = append(lines, styMuted.Render(time.Unix(e.T, 0).Format("15:04:05")+"  ")+styText.Render(firstLine(e.Text)))
	}
	return strings.Join(lines, "\n")
}

func (m *tui) settingsView() string {
	var lines []string
	for i, it := range m.items() {
		name, value, note, folder := "", "", "", ""
		switch it.kind {
		case "poll":
			name, value = "Check every", fmt.Sprintf("‹ %d seconds ›", m.cfg.PollSeconds)
		case "account":
			a := m.accounts[it.index]
			name, value = "Account", fmt.Sprintf("%-16s", a.Name)
			folder = "  " + shortPath(claudeDir(a.ConfigDir))
			switch {
			case a.Hidden:
				note = "  hidden"
			case !a.SignedIn:
				note = "  not signed in, press i"
			case !a.Shown:
				note = fmt.Sprintf("  the board has room for %d", maxAccounts)
			}
		case "credit":
			p := m.cfg.Credits[it.index]
			name, value = "API credit", nameOr(p.Name, p.Type)+"  "+p.Type
		case "add-account":
			name = "+ Add a Claude account"
		case "add-credit":
			name = "+ Add API credit"
		}
		if it.kind == "account" && it.index == 0 || it.kind == "credit" && it.index == 0 || it.kind == "add-credit" && len(m.cfg.Credits) == 0 {
			lines = append(lines, "")
		}
		cursor, style := "  ", styText
		if i == m.cursor {
			cursor, style = styAccent.Render("▸ "), styBold
		}
		lines = append(lines, cursor+style.Render(fmt.Sprintf("%-14s", name))+" "+styText.Render(value)+styWarn.Render(note)+styMuted.Render(folder))
	}
	if path, err := configPath(); err == nil {
		lines = append(lines, "", "", styMuted.Render("Saved at once in "+path))
	}
	return strings.Join(lines, "\n")
}

func (m *tui) portsView() string {
	if len(m.ports) == 0 {
		return "\n" + styBold.Render("No USB serial device found.") + "\n\n" +
			styText.Render("Plug in the board with a data cable and press ") + styAccent.Render("r") + styText.Render(".")
	}
	lines := []string{"", styText.Render("Which device is the board? Choosing one may restart it."), ""}
	for i, p := range m.ports {
		if i == m.cursor {
			lines = append(lines, styAccent.Render("▸ ")+styBold.Render(p))
		} else {
			lines = append(lines, "  "+styText.Render(p))
		}
	}
	return strings.Join(lines, "\n")
}

func (m *tui) formView() string {
	lines := []string{"", styMuted.Render(m.form.note), ""}
	for i, f := range m.form.fields {
		label, cursor := styText, "  "
		if i == m.form.at {
			label, cursor = styBold, styAccent.Render("▸ ")
		}
		lines = append(lines, cursor+label.Render(fmt.Sprintf("%-16s", f.label))+f.input.View(), "    "+styMuted.Render(f.hint), "")
	}
	return strings.Join(lines, "\n")
}
