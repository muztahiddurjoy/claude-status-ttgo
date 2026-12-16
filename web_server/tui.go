package main

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

type mode int

const (
	modeMain mode = iota
	modeSettings
	modePorts // choosing a board to pair
	modeForm
	modeBusy
)

// field is one line of a form.
type field struct {
	label  string
	hint   string
	input  textinput.Model
	secret bool
}

// form asks a few questions, then calls submit with the answers.
type form struct {
	title  string
	note   string
	fields []field
	at     int
	submit func(values []string) (tea.Cmd, error)
	back   mode
}

type tui struct {
	width, height int
	mode          mode
	now           time.Time

	state State
	err   error // why there is no state

	notice    string // last result, shown in the footer
	noticeBad bool
	busy      string

	cfg      Config
	accounts []accountInfo // of cfg, read again only when something changes, so the cursor stays put
	cursor   int
	ports    []string
	form     *form
	pair     *pairing
}

type (
	tickMsg  time.Time
	stateMsg struct {
		state State
		err   error
	}
	resultMsg struct { // a finished action
		text string
		err  error
	}
	pairReadyMsg struct {
		pair *pairing
		err  error
	}
)

func runTUI() error {
	m := &tui{now: time.Now()}
	_, err := tea.NewProgram(m, tea.WithAltScreen()).Run()
	if m.pair != nil {
		m.pair.close()
	}
	return err
}

func tick() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func fetchState() tea.Msg {
	var s State
	err := callDaemon("GET", "/api/state", nil, &s)
	return stateMsg{s, err}
}

// act runs something slow and reports the result in the footer.
func act(text string, fn func() error) tea.Cmd {
	return func() tea.Msg { return resultMsg{text, fn()} }
}

func (m *tui) Init() tea.Cmd { return tea.Batch(fetchState, tick()) }

func (m *tui) say(text string, err error) {
	m.notice, m.noticeBad = text, err != nil
	if err != nil {
		m.notice = err.Error()
	}
}

func (m *tui) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tickMsg:
		m.now = time.Time(msg)
		return m, tea.Batch(fetchState, tick())
	case stateMsg:
		if msg.err == nil {
			m.state = msg.state
		}
		m.err = msg.err
	case resultMsg:
		m.say(msg.text, msg.err)
		switch m.mode {
		case modeBusy:
			m.mode = modeMain
		case modeSettings: // back from signing in
			m.accounts = m.cfg.allAccounts()
		}
		return m, fetchState
	case pairReadyMsg:
		if msg.err != nil {
			_ = callDaemon("POST", "/api/resume", nil, nil)
			m.say("", msg.err)
			m.mode = modeMain
			return m, nil
		}
		m.pair = msg.pair
		return m, m.openForm(m.wifiForm())
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		switch m.mode {
		case modeMain:
			return m, m.mainKey(msg.String())
		case modeSettings:
			return m, m.settingsKey(msg.String())
		case modePorts:
			return m, m.portsKey(msg.String())
		case modeForm:
			return m, m.formKey(msg)
		}
	}
	return m, nil
}

// ---- main screen ----

func (m *tui) mainKey(key string) tea.Cmd {
	m.notice = ""
	switch key {
	case "q", "esc":
		return tea.Quit
	case "s":
		if m.err == nil {
			m.startBusy("Stopping the background service")
			return act("Stopped. It no longer starts at login.", stopService)
		}
		m.startBusy("Starting the background service")
		return act("Running in the background, now and at every login.", startService)
	case "p":
		return m.openPorts()
	case "c":
		return m.openSettings()
	case " ":
		return act("Checking the limits now", func() error { return callDaemon("POST", "/api/poll", nil, nil) })
	case "f", "F", "r", "[", "]", "-", "+", "=":
		return m.boardKey(key)
	}
	return nil
}

func (m *tui) startBusy(text string) { m.mode, m.busy = modeBusy, text }

func (m *tui) boardKey(key string) tea.Cmd {
	b := m.state.Board
	if m.err != nil || m.state.Via == "" {
		m.say("", errors.New("the board is not connected"))
		return nil
	}
	if len(b.Faces) == 0 {
		m.say("", errors.New("this board has older firmware: flash version 0.2 to change faces from here"))
		return nil
	}
	change := map[string]int{}
	text := ""
	switch key {
	case "f":
		change["face"] = (b.Face + 1) % len(b.Faces)
	case "F":
		change["face"] = (b.Face + len(b.Faces) - 1) % len(b.Faces)
	case "r":
		change["rotation"] = (b.Rotation + 1) % 4
		text = fmt.Sprintf("Rotated to %d°", change["rotation"]*90)
	default:
		step := 25
		if key == "[" || key == "-" {
			step = -25
		}
		change["brightness"] = clamp(b.Brightness+step, 5, 255)
		text = fmt.Sprintf("Brightness %d%%", change["brightness"]*100/255)
	}
	if face, ok := change["face"]; ok {
		text = "Face: " + b.Faces[face]
		m.state.Board.Face = face // answers quickly to repeated keys
	}
	return act(text, func() error { return callDaemon("POST", "/api/board", change, nil) })
}

func clamp(v, low, high int) int {
	if v < low {
		return low
	}
	if v > high {
		return high
	}
	return v
}

// ---- pairing ----

func (m *tui) openPorts() tea.Cmd {
	ports, err := listPorts()
	if err != nil {
		m.say("", err)
		return nil
	}
	m.ports, m.cursor, m.mode = ports, 0, modePorts
	return nil
}

func (m *tui) portsKey(key string) tea.Cmd {
	switch key {
	case "esc", "q":
		m.mode = modeMain
	case "up", "k":
		m.cursor = clamp(m.cursor-1, 0, len(m.ports)-1)
	case "down", "j":
		m.cursor = clamp(m.cursor+1, 0, len(m.ports)-1)
	case "r":
		return m.openPorts()
	case "enter":
		if len(m.ports) == 0 {
			return m.openPorts()
		}
		port := m.ports[m.cursor]
		m.startBusy("Looking for a Claude Status board")
		return func() tea.Msg {
			p, err := beginPairing(port)
			return pairReadyMsg{p, err}
		}
	}
	return nil
}

func (m *tui) wifiForm() *form {
	p := m.pair
	return &form{
		title: "Pair " + p.info.Host,
		note:  "Found firmware " + p.info.FW + ". Leave the name empty to use USB only.",
		fields: []field{
			newField("Wi-Fi name", "2.4 GHz networks only", "", false),
			newField("Password", "sent over the USB cable", "", true),
		},
		submit: func(v []string) (tea.Cmd, error) {
			m.pair = nil // the command below closes it
			m.startBusy("Connecting the board, up to 20 seconds")
			return func() tea.Msg {
				dev, err := p.finish(v[0], v[1])
				p.close()
				text := "Paired over USB"
				if dev.Host != "" {
					text = "Paired. The board is " + dev.Host
				}
				return resultMsg{text, err}
			}, nil
		},
	}
}

// ---- forms ----

func newField(label, hint, value string, secret bool) field {
	in := textinput.New()
	in.Prompt = ""
	in.Width = 40
	in.SetValue(value)
	if secret {
		in.EchoMode = textinput.EchoPassword
	}
	return field{label: label, hint: hint, input: in, secret: secret}
}

func (m *tui) openForm(f *form) tea.Cmd {
	m.form, m.mode, m.notice = f, modeForm, ""
	return f.fields[0].input.Focus()
}

func (m *tui) formKey(msg tea.KeyMsg) tea.Cmd {
	f := m.form
	move := func(step int) tea.Cmd {
		f.fields[f.at].input.Blur()
		f.at = clamp(f.at+step, 0, len(f.fields)-1)
		return f.fields[f.at].input.Focus()
	}
	switch msg.String() {
	case "esc":
		if m.pair != nil {
			m.pair.close()
			m.pair = nil
		}
		m.mode, m.notice = f.back, ""
		return nil
	case "up", "shift+tab":
		return move(-1)
	case "down", "tab":
		return move(1)
	case "enter":
		if f.at < len(f.fields)-1 {
			return move(1)
		}
		values := make([]string, len(f.fields))
		for i, fd := range f.fields {
			values[i] = fd.input.Value()
			if !fd.secret {
				values[i] = strings.TrimSpace(values[i])
			}
		}
		m.mode = f.back
		cmd, err := f.submit(values)
		if err != nil {
			m.mode = modeForm
			m.say("", err)
		}
		return cmd
	}
	var cmd tea.Cmd
	f.fields[f.at].input, cmd = f.fields[f.at].input.Update(msg)
	return cmd
}

// ---- settings ----

// item is one line of the settings list.
type item struct {
	kind  string // "poll", "account", "add-account", "credit" or "add-credit"
	index int
}

func (m *tui) items() []item {
	list := []item{{"poll", 0}}
	shown := 0
	for i, a := range m.accounts {
		list = append(list, item{"account", i})
		if a.Shown {
			shown++
		}
	}
	if shown < maxAccounts {
		list = append(list, item{"add-account", 0})
	}
	for i := range m.cfg.Credits {
		list = append(list, item{"credit", i})
	}
	if len(m.cfg.Credits) < maxCredits {
		list = append(list, item{"add-credit", 0})
	}
	return list
}

func (m *tui) openSettings() tea.Cmd {
	cfg, err := loadConfig()
	if err != nil {
		m.say("", err)
		return nil
	}
	m.cfg, m.accounts, m.cursor, m.mode = cfg, cfg.allAccounts(), 0, modeSettings
	return nil
}

// saveConfig writes the file. The daemon notices and reloads by itself.
func (m *tui) saveConfig(next Config, text string) error {
	if err := next.save(); err != nil {
		return err
	}
	m.cfg, m.accounts = next, next.allAccounts()
	m.cursor = clamp(m.cursor, 0, len(m.items())-1)
	m.say(text, nil)
	return nil
}

func (m *tui) settingsKey(key string) tea.Cmd {
	items := m.items()
	it := items[m.cursor]
	switch key {
	case "esc", "q", "c":
		m.mode, m.notice = modeMain, ""
	case "up", "k":
		m.cursor = clamp(m.cursor-1, 0, len(items)-1)
	case "down", "j":
		m.cursor = clamp(m.cursor+1, 0, len(items)-1)
	case "left", "right", "h", "l":
		if it.kind != "poll" {
			return nil
		}
		step := 5
		if key == "left" || key == "h" {
			step = -5
		}
		next := m.cfg
		next.PollSeconds = clamp(next.PollSeconds+step, minPollSeconds, 3600)
		if err := m.saveConfig(next, fmt.Sprintf("Checking every %d seconds", next.PollSeconds)); err != nil {
			m.say("", err)
		}
	case "enter":
		switch it.kind {
		case "account":
			return m.openForm(m.accountForm(it.index))
		case "add-account":
			return m.openForm(m.accountForm(-1))
		case "credit":
			return m.openForm(m.creditForm(it.index))
		case "add-credit":
			return m.openForm(m.creditForm(-1))
		}
	case "d", "delete":
		m.remove(it)
	case "i":
		if it.kind == "account" {
			return m.signIn(m.accounts[it.index].AccountConfig)
		}
	}
	return nil
}

// accountsToSave is the list for config.json when account `index` is edited. It
// also gets the others on the board, so that the order there does not change.
func (m *tui) accountsToSave(index int) (list []AccountConfig, at int) {
	for i, a := range m.accounts {
		if i == index {
			at = len(list)
		}
		if a.Saved || a.Shown || i == index {
			list = append(list, a.AccountConfig)
		}
	}
	return list, at
}

// follow puts the cursor on an account, which may have moved in the list.
func (m *tui) follow(configDir string) {
	for i, it := range m.items() {
		if it.kind == "account" && claudeDir(m.accounts[it.index].ConfigDir) == claudeDir(configDir) {
			m.cursor = i
		}
	}
}

func (m *tui) remove(it item) {
	next := m.cfg
	var err error
	switch it.kind {
	case "account":
		a := m.accounts[it.index]
		if others := len(m.cfg.activeAccounts()) - 1; a.Shown && others == 0 {
			m.say("", errors.New("keep at least one account"))
			return
		}
		list, at := m.accountsToSave(it.index)
		text := ""
		switch {
		case !a.Found:
			list = append(list[:at], list[at+1:]...)
			text = "Removed " + a.Name + ". Its login is untouched."
		case a.Hidden:
			list[at].Hidden = false
			text = a.Name + " is shown on the board again"
		default:
			list[at].Hidden = true
			text = "Hid " + a.Name + ". Press d again to show it."
		}
		next.Accounts = list
		if err = m.saveConfig(next, text); err == nil {
			m.follow(a.ConfigDir)
		}
	case "credit":
		next.Credits = append(append([]ProviderConfig{}, next.Credits[:it.index]...), next.Credits[it.index+1:]...)
		err = m.saveConfig(next, "Removed. The key file is kept in "+filepath.Dir(m.cfg.Credits[it.index].KeyFile))
	}
	if err != nil {
		m.say("", err)
	}
}

func (m *tui) accountForm(index int) *form {
	var a AccountConfig
	title := "Add a Claude account"
	if index >= 0 {
		a, title = m.accounts[index].AccountConfig, "Edit account"
	}
	return &form{
		title: title,
		note:  "Folders named like ~/.claude-work are found by themselves. Add one here to keep it elsewhere.",
		back:  modeSettings,
		fields: []field{
			newField("Name", "shown on the board", a.Name, false),
			newField("Claude folder", "empty for the normal one, else for example ~/.claude-work", a.ConfigDir, false),
		},
		submit: func(v []string) (tea.Cmd, error) {
			edited := AccountConfig{Name: v[0], ConfigDir: expandHome(v[1]), Hidden: a.Hidden}
			if edited.Name == "" {
				return nil, errors.New("the account needs a name")
			}
			for i, other := range m.accounts {
				if i != index && (other.Saved || other.Shown) && claudeDir(other.ConfigDir) == claudeDir(edited.ConfigDir) {
					return nil, fmt.Errorf("that folder is already in the list, as %s", other.Name)
				}
			}
			next := m.cfg
			list, at := m.accountsToSave(index)
			if index >= 0 {
				list[at] = edited
			} else {
				list = append(list, edited)
			}
			next.Accounts = list
			if err := m.saveConfig(next, "Saved "+edited.Name); err != nil {
				return nil, err
			}
			m.follow(edited.ConfigDir)
			return nil, nil
		},
	}
}

func (m *tui) creditForm(index int) *form {
	p := ProviderConfig{Type: "openrouter"}
	title, hint := "Add API credit", "stored in a file only you can read"
	if index >= 0 {
		p, title, hint = m.cfg.Credits[index], "Edit API credit", "empty keeps the current key"
	}
	budget := ""
	if p.Budget > 0 {
		budget = strconv.FormatFloat(p.Budget, 'f', -1, 64)
	}
	return &form{
		title: title,
		note:  "anthropic needs an organization Admin key, openrouter a management key.",
		back:  modeSettings,
		fields: []field{
			newField("Platform", "anthropic or openrouter", p.Type, false),
			newField("Name", "shown on the board, may be empty", p.Name, false),
			newField("API key", hint, "", true),
			newField("Monthly budget", "US dollars, anthropic only, may be empty", budget, false),
		},
		submit: func(v []string) (tea.Cmd, error) {
			next := p
			next.Type, next.Name, next.Budget = strings.ToLower(v[0]), v[1], 0
			if v[3] != "" {
				amount, err := strconv.ParseFloat(strings.TrimPrefix(v[3], "$"), 64)
				if err != nil || amount < 0 {
					return nil, errors.New("the budget must be a number")
				}
				next.Budget = amount
			}
			if next.Type != "anthropic" && next.Type != "openrouter" {
				return nil, errors.New("the platform must be anthropic or openrouter")
			}
			key := strings.TrimSpace(v[2])
			if key == "" && next.KeyFile == "" {
				return nil, errors.New("the API key is missing")
			}
			if key != "" {
				dir, err := configDir()
				if err != nil {
					return nil, err
				}
				if next.KeyFile == "" {
					next.KeyFile = filepath.Join(dir, fmt.Sprintf("%s-%d.key", next.Type, time.Now().Unix()))
				}
				if err := writeFileAtomic(next.KeyFile, []byte(key+"\n")); err != nil {
					return nil, err
				}
			}
			cfg := m.cfg
			cfg.Credits = append([]ProviderConfig{}, cfg.Credits...)
			if index >= 0 {
				cfg.Credits[index] = next
			} else {
				cfg.Credits = append(cfg.Credits, next)
			}
			return nil, m.saveConfig(cfg, "Saved "+nameOr(next.Name, next.Type))
		},
	}
}

// signIn hands the terminal to Claude Code's own login for that account.
func (m *tui) signIn(a AccountConfig) tea.Cmd {
	path := m.cfg.ClaudePath
	if path == "" {
		path = findClaude()
	}
	if path == "" {
		m.say("", errors.New("claude not found"))
		return nil
	}
	cmd := exec.Command(path, "auth", "login")
	cmd.Env = accountEnv(a.ConfigDir)
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		_ = callDaemon("POST", "/api/poll", nil, nil) // no service is fine: it reads everything when it starts
		return resultMsg{"Signed in to " + a.Name, err}
	})
}
