package tui

import (
	"fmt"
	"strings"
	"unicode"

	l "github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	hc "nikki-proxy-switcher/internal/healthcheck"
)

func style(light, dark string) l.Style {
	return l.NewStyle().Foreground(l.AdaptiveColor{Light: light, Dark: dark})
}

var (
	accent   = style("#006A60", "#5FE2C5").Bold(true)
	muted    = style("#566474", "#96A4BB")
	warning  = style("#A34600", "#FFC46D")
	failure  = style("#B2243E", "#FF8195")
	selected = l.NewStyle().Background(l.AdaptiveColor{Light: "#C8EDE6", Dark: "#164C49"}).Bold(true)
)

func fit(s string, w int) string {
	s = ansi.Truncate(s, max(0, w), "…")
	return s + strings.Repeat(" ", max(0, w-l.Width(s)))
}
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
}
func (m *model) View() string {
	if m.width < 38 || m.height < 13 {
		return "Nikki · enlarge terminal (38×13) · q quit"
	}
	w := m.width - 2
	lines := []string{}
	line := func(s string) { lines = append(lines, " "+ansi.Truncate(s, w, "…")) }
	line(accent.Render(fit("NIKKI PROXY SWITCHER", w-l.Width(m.version))) + muted.Render(m.version))
	host := m.a.Cfg.Router.Host
	if host == "" {
		line(muted.Render("Router not configured · local mode"))
	} else {
		line(clean(host) + "  " + m.status.String())
	}
	date := "not downloaded"
	if !m.catalog.Updated.IsZero() {
		date = m.catalog.Updated.Local().Format("02 Jan 2006 15:04")
	}
	line(muted.Render(fmt.Sprintf("Subscription · %d proxies · %s", len(m.catalog.Items), date)))
	line("")
	line(m.search.View())
	count := m.height - 10
	rows := m.rows()
	switch {
	case m.confirm != "":
		line(warning.Render("Confirm " + m.confirm + " on " + clean(host) + "?"))
		line(clean(m.chosen))
		line("Replace profile data and restart Nikki?")
		line(accent.Render("y confirm") + "   any other key cancels")
	case m.help:
		for _, s := range []string{"↑ ↓   select       /   search by name, address or type", "s     sort         u   read router status", "t     test one     T   test all (local)", "r     fetch + reset order   b   backups", "Enter apply or restore after confirmation", "Esc   cancel       q   quit"} {
			line(s)
		}
	case m.backups != nil:
		line(accent.Render("BACKUPS · Enter restore · Esc close"))
		start := max(0, m.backupCursor-count+1)
		for i := start; i < min(start+count, len(m.backups)); i++ {
			text := fit(m.backups[i], w)
			if i == m.backupCursor {
				text = selected.Render(text)
			}
			line(text)
		}
	default:
		width := w - 3 - 10 - 12
		title, delay := "NAME", "DELAY"
		switch m.order {
		case delayOrder:
			delay += " ↑"
		case nameOrder:
			title += " ↑"
		}
		line(muted.Render("   " + fit(title, width) + fit("TYPE", 10) + delay))
		line(muted.Render(strings.Repeat("─", w)))
		start := max(0, min(m.cursor-count/2, len(rows)-count))
		for i := start; i < min(len(rows), start+count); i++ {
			p := rows[i]
			r := m.results[p.Name]
			mark := "   "
			if i == m.cursor {
				mark = "›  "
			}
			if p.Fingerprint == m.status.Fingerprint {
				mark = accent.Render("●  ")
				if i == m.cursor {
					mark = accent.Render("›● ")
				}
			}
			d := muted.Render("—")
			switch r.Status {
			case hc.StatusSuccess:
				d = accent.Render(r.Delay.String())
			case hc.StatusTimeout:
				d = warning.Render("Timeout")
			case hc.StatusError:
				d = failure.Render("Error")
			case hc.StatusPending, hc.StatusTesting, hc.StatusCanceled:
				d = muted.Render(string(r.Status))
			}
			row := mark + fit(clean(p.Name), width) + fit(strings.ToUpper(p.Type), 10) + fit(d, 12)
			if i == m.cursor {
				row = selected.Render(row)
			}
			line(row)
		}
		if len(rows) == 0 {
			line(muted.Render("No matches · Esc clear search · r fetch"))
		}
	}
	for len(lines) < m.height-3 {
		line("")
	}
	note := m.notice
	if m.busy != "" {
		note = m.busy + "…  Esc cancel"
		if m.total > 0 {
			note = fmt.Sprintf("Testing %d/%d  ·  Esc cancel", m.done, m.total)
		}
	}
	if len(rows) > m.cursor && m.busy == "" && m.results[rows[m.cursor].Name].Error != "" {
		note = note + " · " + m.results[rows[m.cursor].Name].Error
	}
	line(warning.Render(clean(note)))
	line(accent.Render("Enter apply  t test  T all  r refresh  / search  s sort"))
	line(muted.Render("b backups  u status  ? help  q quit"))
	return strings.Join(lines, "\n")
}
