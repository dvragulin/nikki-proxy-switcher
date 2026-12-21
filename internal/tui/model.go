package tui

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"nikki-proxy-switcher/internal/app"
	hc "nikki-proxy-switcher/internal/healthcheck"
	"nikki-proxy-switcher/internal/nikki"
	"nikki-proxy-switcher/internal/proxy"
)

type sortOrder uint8

const (
	subscriptionOrder sortOrder = iota
	delayOrder
	nameOrder
)

type model struct {
	ctx                                 context.Context
	a                                   *app.App
	version                             string
	catalog                             proxy.Catalog
	results                             app.Results
	status                              nikki.Status
	search                              textinput.Model
	width, height, cursor, backupCursor int
	order                               sortOrder
	editing, help                       bool
	backups                             []string
	confirm, chosen                     string
	selected                            proxy.Proxy
	busy, notice                        string
	cancel                              context.CancelFunc
	done, total                         int
}

func newModel(ctx context.Context, a *app.App, version string) *model {
	m := &model{ctx: ctx, a: a, version: version, width: 86, height: 24, search: textinput.New()}
	m.search.Prompt = "Search  "
	m.search.Placeholder = "name, server or type"
	m.search.CharLimit = 120
	m.reload()
	return m
}
func Run(ctx context.Context, a *app.App, version string) error {
	child, cancel := context.WithCancel(ctx)
	defer cancel()
	_, err := tea.NewProgram(newModel(child, a, version), tea.WithAltScreen(), tea.WithContext(child), tea.WithoutSignalHandler()).Run()
	if errors.Is(err, tea.ErrProgramKilled) && ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}
func (m *model) reload() {
	c, err := m.a.Catalog()
	if err != nil {
		m.notice = "No usable subscription · r to fetch"
		return
	}
	m.catalog = c
	m.results = m.a.Results(c)
	if m.status.Fingerprint != "" {
		m.status.Matches = c.Matches(m.status.Fingerprint)
	}
}
func (m *model) rows() []proxy.Proxy {
	q := strings.ToLower(m.search.Value())
	var items []proxy.Proxy
	for _, p := range m.catalog.Items {
		if strings.Contains(strings.ToLower(p.Name+" "+p.Type+" "+p.Server), q) {
			items = append(items, p)
		}
	}
	if m.order == subscriptionOrder {
		return items
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i].Name, items[j].Name
		if m.order == delayOrder {
			x, y := m.results[a], m.results[b]
			if (x.Status == hc.StatusSuccess) != (y.Status == hc.StatusSuccess) {
				return x.Status == hc.StatusSuccess
			}
			if x.Delay != y.Delay {
				return x.Delay < y.Delay
			}
		}
		return strings.ToLower(a) < strings.ToLower(b)
	})
	return items
}

type complete struct {
	message string
	err     error
	status  *nikki.Status
	backups []string
}
type progress struct {
	r      hc.TestResult
	stream <-chan tea.Msg
}

func receive(stream <-chan tea.Msg) tea.Cmd { return func() tea.Msg { return <-stream } }
func (m *model) start(op string) tea.Cmd {
	a, c, name, p := m.a, m.catalog, m.chosen, m.selected
	parent := m.ctx
	ctx, cancel := context.WithCancel(parent)
	m.busy = op
	m.cancel = cancel
	m.done = 0
	m.total = 0
	if op == "test" {
		m.total = len(c.Items)
		if name != "" {
			m.total = 1
		}
	}
	stream := make(chan tea.Msg, 16)
	// The worker never touches the UI model. Each message schedules the next read.
	return func() tea.Msg {
		go func() {
			defer cancel()
			var msg complete
			switch op {
			case "status":
				st, err := a.Nikki().Status(ctx, c)
				msg.status = &st
				msg.err = err
			case "fetch":
				d, e := a.Refresh(ctx, "")
				msg.err = e
				msg.message = fmt.Sprintf("Updated · %d added, %d changed, %d removed", d.Added, d.Changed, d.Removed)
			case "test":
				msg.err = a.Test(ctx, c, name, func(r hc.TestResult) {
					select {
					case stream <- progress{r, stream}:
					case <-ctx.Done():
					}
				})
				msg.message = "Checks finished"
			case "apply":
				msg.message, msg.err = a.Nikki().Apply(ctx, p, false)
			case "restore":
				msg.message, msg.err = a.Nikki().Rollback(ctx, name)
			case "backups":
				msg.backups, msg.err = a.Nikki().Backups(ctx)
			}
			select {
			case stream <- msg:
			case <-parent.Done():
			}
		}()
		select {
		case v := <-stream:
			return v
		case <-parent.Done():
			return nil
		}
	}
}
func (m *model) Init() tea.Cmd {
	if m.a.Cfg.Router.Host != "" {
		return m.start("status")
	}
	return nil
}
func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch v := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = v.Width
		m.height = v.Height
		m.search.Width = max(5, m.width-16)
	case progress:
		m.results[v.r.ProxyName] = v.r
		if v.r.Final() {
			m.done++
		}
		return m, receive(v.stream)
	case complete:
		op := m.busy
		m.busy = ""
		m.cancel = nil
		if v.status != nil {
			m.status = *v.status
		}
		if v.err != nil {
			m.notice = v.err.Error()
			if op == "test" {
				m.results = m.a.Results(m.catalog)
			}
			return m, nil
		}
		if v.message != "" {
			m.notice = v.message
		}
		switch op {
		case "fetch":
			m.order = subscriptionOrder
			m.reload()
			m.cursor = 0
			return m, m.Init()
		case "apply", "restore":
			return m, m.Init()
		case "backups":
			if len(v.backups) == 0 {
				m.notice = "No backups"
			} else {
				m.backups = v.backups
				m.backupCursor = 0
			}
		}
	case tea.KeyMsg:
		key := v.String()
		if key == "ctrl+c" {
			if m.cancel != nil {
				m.cancel()
			}
			return m, tea.Quit
		}
		if m.editing {
			if key == "enter" || key == "esc" {
				m.editing = false
				m.search.Blur()
				if key == "esc" {
					m.search.Reset()
				}
				return m, nil
			}
			m.cursor = 0
			var cmd tea.Cmd
			m.search, cmd = m.search.Update(msg)
			return m, cmd
		}
		if m.confirm != "" {
			op := m.confirm
			m.confirm = ""
			if key == "y" {
				m.backups = nil
				return m, m.start(op)
			}
			return m, nil
		}
		if m.help {
			m.help = false
			return m, nil
		}
		if m.backups != nil {
			switch key {
			case "esc", "q", "b":
				m.backups = nil
			case "up":
				m.backupCursor = max(0, m.backupCursor-1)
			case "down":
				m.backupCursor = min(len(m.backups)-1, m.backupCursor+1)
			case "enter":
				m.chosen = m.backups[m.backupCursor]
				m.confirm = "restore"
			}
			return m, nil
		}
		rows := m.rows()
		m.cursor = min(m.cursor, max(0, len(rows)-1))
		switch key {
		case "q":
			if m.cancel != nil {
				m.cancel()
			}
			return m, tea.Quit
		case "esc":
			if m.cancel != nil {
				m.cancel()
				m.notice = "Canceling…"
			} else {
				m.search.Reset()
				m.cursor = 0
			}
		case "?":
			m.help = true
		case "/":
			m.editing = true
			return m, m.search.Focus()
		case "up", "k":
			m.cursor = max(0, m.cursor-1)
		case "down", "j":
			m.cursor = max(0, min(len(rows)-1, m.cursor+1))
		case "s":
			if m.order == delayOrder {
				m.order = nameOrder
			} else {
				m.order = delayOrder
			}
			m.cursor = 0
		default:
			if m.busy != "" {
				return m, nil
			}
			switch key {
			case "r":
				// Reset immediately, including when the network is down and we keep the old cache.
				m.order = subscriptionOrder
				m.cursor = 0
				return m, m.start("fetch")
			case "u":
				return m, m.start("status")
			case "b":
				return m, m.start("backups")
			case "T":
				if len(m.catalog.Items) > 0 {
					m.chosen = ""
					return m, m.start("test")
				}
			case "t", "enter":
				if len(rows) > 0 {
					m.selected = rows[m.cursor]
					m.chosen = m.selected.Name
					if key == "t" {
						return m, m.start("test")
					}
					if m.a.Cfg.Router.Host == "" {
						m.notice = "Set router.host first"
					} else {
						m.confirm = "apply"
					}
				}
			}
		}
	default:
		if m.editing {
			var cmd tea.Cmd
			m.search, cmd = m.search.Update(msg)
			return m, cmd
		}
	}
	return m, nil
}
