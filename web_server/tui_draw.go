package main

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

var (
	colText   = lipgloss.Color("#E8E3DA")
	colMuted  = lipgloss.Color("#8C857B")
	colFaint  = lipgloss.Color("#3A3733")
	colAccent = lipgloss.Color("#DE7A58")
	colGood   = lipgloss.Color("#70BE8E")
	colWarn   = lipgloss.Color("#F0B448")
	colBad    = lipgloss.Color("#EC584C")
	colBoard  = lipgloss.Color("#7FA6D9")
	colCredit = lipgloss.Color("#C49ADB")

	styText   = lipgloss.NewStyle().Foreground(colText)
	styBold   = styText.Bold(true)
	styMuted  = lipgloss.NewStyle().Foreground(colMuted)
	styAccent = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
	styGood   = lipgloss.NewStyle().Foreground(colGood)
	styWarn   = lipgloss.NewStyle().Foreground(colWarn)
	styBad    = lipgloss.NewStyle().Foreground(colBad)
)

// panel draws a rounded box with its title in the border, cut or filled to size.
func panel(title, body string, w, h int, color lipgloss.Color) string {
	if w < 4 || h < 2 {
		return ""
	}
	border := lipgloss.NewStyle().Foreground(color)
	name := ""
	if title != "" {
		name = border.Render("┐") + styBold.Render(title) + border.Render("┌")
	}
	fill := w - 3 - lipgloss.Width(name)
	if fill < 0 {
		name, fill = "", w-3
	}
	var b strings.Builder
	b.WriteString(border.Render("╭─") + name + border.Render(strings.Repeat("─", fill)+"╮") + "\n")
	lines := strings.Split(body, "\n")
	cut := lipgloss.NewStyle().MaxWidth(w - 4)
	for i := 0; i < h-2; i++ {
		line := ""
		if i < len(lines) {
			line = cut.Render(lines[i])
		}
		pad := w - 4 - lipgloss.Width(line)
		b.WriteString(border.Render("│") + " " + line + strings.Repeat(" ", pad) + " " + border.Render("│") + "\n")
	}
	b.WriteString(border.Render("╰" + strings.Repeat("─", w-2) + "╯"))
	return b.String()
}

// spread puts two texts at both ends of a line.
func spread(left, right string, w int) string {
	gap := w - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		gap = 1
	}
	return left + strings.Repeat(" ", gap) + right
}

func levelStyle(left float64) lipgloss.Style {
	switch {
	case left < 15:
		return styBad
	case left < 40:
		return styWarn
	}
	return styGood
}

// meter is a btop-like bar whose colour runs from red (empty) to green (full).
func meter(left float64, w int) string {
	lit := int(math.Round(left / 100 * float64(w)))
	var b strings.Builder
	for i := 0; i < w; i++ {
		if i < lit {
			b.WriteString(lipgloss.NewStyle().Foreground(gradient(float64(i) / float64(w))).Render("■"))
		} else {
			b.WriteString(lipgloss.NewStyle().Foreground(colFaint).Render("■"))
		}
	}
	return b.String()
}

// gradient goes from red through yellow to green for f from 0 to 1.
func gradient(f float64) lipgloss.Color {
	stops := [][3]float64{{236, 88, 76}, {240, 180, 72}, {112, 190, 142}}
	f = math.Max(0, math.Min(1, f)) * 2
	i := int(math.Min(1, math.Floor(f)))
	part := f - float64(i)
	mix := func(c int) int { return int(stops[i][c] + (stops[i+1][c]-stops[i][c])*part) }
	return lipgloss.Color(fmt.Sprintf("#%02X%02X%02X", mix(0), mix(1), mix(2)))
}

// graph draws usage from `from` to `to` as a filled braille area, w by h cells.
func graph(samples []Sample, from, to int64, w, h int) []string {
	if w < 1 || h < 1 || to <= from {
		return nil
	}
	columns := make([]float64, w*2)
	for i := range columns {
		columns[i] = -1
	}
	next := 0
	value := -1.0
	for i := range columns {
		end := from + (to-from)*int64(i+1)/int64(len(columns))
		for next < len(samples) && samples[next].T <= end {
			value = samples[next].Used
			next++
		}
		columns[i] = value // holds until the next sample
	}
	// Braille dots by row from the bottom, for the left and the right column.
	dots := [2][4]rune{{0x40, 0x04, 0x02, 0x01}, {0x80, 0x20, 0x10, 0x08}}
	rows := make([]string, h)
	for row := 0; row < h; row++ {
		base := (h - 1 - row) * 4
		var line strings.Builder
		for x := 0; x < w; x++ {
			cell := rune(0x2800)
			for side := 0; side < 2; side++ {
				v := columns[x*2+side]
				if v < 0 {
					continue
				}
				height := int(math.Ceil(v / 100 * float64(h*4)))
				if height == 0 {
					height = 1 // a baseline, so "no use" differs from "no data"
				}
				for d := 0; d < 4; d++ {
					if height > base+d {
						cell |= dots[side][d]
					}
				}
			}
			line.WriteRune(cell)
		}
		color := gradient(1 - (float64(h-row)-0.5)/float64(h)) // high use is red
		rows[row] = lipgloss.NewStyle().Foreground(color).Render(line.String())
	}
	return rows
}

func duration(seconds int64) string {
	minutes := seconds / 60
	switch {
	case minutes >= 24*60:
		return fmt.Sprintf("%dd %dh", minutes/(24*60), minutes/60%24)
	case minutes >= 60:
		return fmt.Sprintf("%dh %02dm", minutes/60, minutes%60)
	case seconds >= 60:
		return fmt.Sprintf("%dm %02ds", minutes, seconds%60)
	case seconds < 0:
		return "0s"
	}
	return fmt.Sprintf("%ds", seconds)
}

// percentLeft counts a window that has ended as full again.
func percentLeft(l Limit, now int64) float64 {
	if l.Resets != 0 && now >= l.Resets {
		return 100
	}
	return math.Max(0, math.Min(100, 100-l.Used))
}

func resetText(l Limit, now int64) string {
	switch {
	case l.Resets == 0:
		return "no reset time"
	case now >= l.Resets:
		return "has reset"
	}
	layout := "3:04pm"
	if l.Window > 24*60*60 {
		layout = "Mon 3:04pm"
	}
	return fmt.Sprintf("resets in %s · %s", duration(l.Resets-now), time.Unix(l.Resets, 0).Format(layout))
}
