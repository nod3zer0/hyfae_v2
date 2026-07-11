package tui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"nod3zer0/hyfae-v2/backend/pkg/testbench/sim"
)

type simView int

const (
	simViewUsers simView = iota
	simViewLog
	simViewHelp
)

type simInputMode int

const (
	simInputNone simInputMode = iota
	simInputSendTarget
	simInputAcceptSelect
)

type tickMsg struct{}

func tickEvery(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg { return tickMsg{} })
}

type SimModel struct {
	coord       *sim.Coordinator
	currentView simView
	cursor      int
	selected    int // selected user index for detail panel
	width       int
	height      int
	message     string
	messageTime time.Time

	inputMode   simInputMode
	inputSource int // source user index for send action
}

func NewSimModel(coord *sim.Coordinator) SimModel {
	return SimModel{
		coord:    coord,
		selected: 0,
	}
}

func (m SimModel) Init() tea.Cmd {
	return tickEvery(500 * time.Millisecond)
}

func (m SimModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tickMsg:
		return m, tickEvery(500 * time.Millisecond)

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tea.KeyMsg:
		if m.inputMode != simInputNone {
			return m.handleInput(msg)
		}
		return m.handleNav(msg)
	}

	return m, nil
}

func (m SimModel) handleNav(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	users := m.coord.Users()
	maxIdx := len(users) - 1

	switch msg.String() {
	case "ctrl+c", "q":
		return m, tea.Quit

	case "u":
		m.currentView = simViewUsers
		m.cursor = 0
	case "e":
		m.currentView = simViewLog
		m.cursor = 0
	case "h":
		m.currentView = simViewHelp

	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j":
		max := 0
		switch m.currentView {
		case simViewUsers:
			max = maxIdx
		case simViewLog:
			max = m.totalLogEntries() - 1
		}
		if m.cursor < max {
			m.cursor++
		}

	case "enter":
		if m.currentView == simViewUsers && m.cursor <= maxIdx {
			m.selected = m.cursor
		}

	case "1", "2", "3", "4", "5", "6", "7", "8", "9":
		idx := int(msg.String()[0]-'0') - 1
		if idx <= maxIdx {
			m.selected = idx
		}

	case "s":
		if len(users) < 2 {
			m.message = "Need at least 2 users"
			return m, nil
		}
		m.inputMode = simInputSendTarget
		m.inputSource = m.selected
		m.message = fmt.Sprintf("Send request FROM %s — pick target (1-%d):", users[m.selected].Nickname, len(users))

	case "a":
		user := m.coord.GetUserByIndex(m.selected)
		if user == nil {
			return m, nil
		}
		pending := user.GetPendingRequests()
		var incoming []string
		for _, r := range pending {
			if r.Direction == "received" {
				incoming = append(incoming, r.CounterpartPub)
			}
		}
		if len(incoming) == 0 {
			m.message = fmt.Sprintf("%s has no pending incoming requests", user.Nickname)
			return m, nil
		}
		counterpart := incoming[0]
		if err := user.AcceptFriendRequest(counterpart); err != nil {
			m.message = fmt.Sprintf("Error: %v", err)
		} else {
			m.message = fmt.Sprintf("%s accepted request from %s", user.Nickname, shortKey(counterpart))
		}

	case "r":
		user := m.coord.GetUserByIndex(m.selected)
		if user == nil {
			return m, nil
		}
		pending := user.GetPendingRequests()
		var incoming []string
		for _, r := range pending {
			if r.Direction == "received" {
				incoming = append(incoming, r.CounterpartPub)
			}
		}
		if len(incoming) == 0 {
			m.message = fmt.Sprintf("%s has no pending incoming requests", user.Nickname)
			return m, nil
		}
		counterpart := incoming[0]
		if err := user.RejectFriendRequest(counterpart); err != nil {
			m.message = fmt.Sprintf("Error: %v", err)
		} else {
			m.message = fmt.Sprintf("%s rejected request from %s", user.Nickname, shortKey(counterpart))
		}
	}

	return m, nil
}

func (m SimModel) handleInput(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	users := m.coord.Users()

	switch msg.String() {
	case "esc":
		m.inputMode = simInputNone
		m.message = "Cancelled"
		return m, nil

	case "1", "2", "3", "4", "5", "6", "7", "8", "9":
		idx := int(msg.String()[0]-'0') - 1
		if idx >= len(users) {
			m.message = fmt.Sprintf("No user %d", idx+1)
			return m, nil
		}

		if m.inputMode == simInputSendTarget {
			if idx == m.inputSource {
				m.message = "Can't send request to yourself"
				return m, nil
			}
			source := users[m.inputSource]
			target := users[idx]
			if err := source.SendFriendRequest(target.PubKeyHex); err != nil {
				m.message = fmt.Sprintf("Error: %v", err)
			} else {
				m.message = fmt.Sprintf("%s sent friend request to %s", source.Nickname, target.Nickname)
			}
			m.inputMode = simInputNone
		}
	}

	return m, nil
}

func (m SimModel) View() string {
	var s strings.Builder

	headerStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("99")).
		Background(lipgloss.Color("235")).
		Padding(0, 1)

	relayList := strings.Join(m.coord.RelayURLs(), ", ")
	s.WriteString(headerStyle.Render(fmt.Sprintf("Hyfae Friendship Sim — relays: %s", relayList)))
	s.WriteString("\n\n")

	switch m.currentView {
	case simViewUsers:
		s.WriteString(m.renderUsers())
	case simViewLog:
		s.WriteString(m.renderLog())
	case simViewHelp:
		s.WriteString(m.renderSimHelp())
	}

	if m.message != "" {
		s.WriteString("\n")
		msgStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color("226")).
			Bold(true)
		s.WriteString(msgStyle.Render("  > " + m.message))
	}

	s.WriteString("\n\n")
	footerStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	s.WriteString(footerStyle.Render("  u:users e:log h:help | 1-9:select s:send a:accept r:reject q:quit"))

	return s.String()
}

func (m SimModel) renderUsers() string {
	users := m.coord.Users()
	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("99"))
	dimStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("242"))
	activeStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("42")).Bold(true)

	var left, right strings.Builder

	left.WriteString(titleStyle.Render("Users") + "\n\n")

	for i, u := range users {
		cursor := "  "
		if m.cursor == i && m.currentView == simViewUsers {
			cursor = "> "
		}

		marker := " "
		if i == m.selected {
			marker = "*"
		}

		friends := u.GetFriends()
		pending := u.GetPendingRequests()
		var pendingIn, pendingOut int
		for _, r := range pending {
			if r.Direction == "received" {
				pendingIn++
			} else {
				pendingOut++
			}
		}

		style := lipgloss.NewStyle()
		if i == m.selected {
			style = activeStyle
		}

		line := fmt.Sprintf("%s%s %d. %-8s  F:%d  in:%d  out:%d",
			cursor, marker, i+1, u.Nickname, len(friends), pendingIn, pendingOut)
		left.WriteString(style.Render(line) + "\n")
	}

	left.WriteString("\n")
	left.WriteString(dimStyle.Render("  F=friends in=pending-in out=pending-out"))

	// Right panel: selected user detail
	if m.selected < len(users) {
		u := users[m.selected]
		right.WriteString(titleStyle.Render(fmt.Sprintf("  %s", u.Nickname)) + "\n")
		right.WriteString(dimStyle.Render(fmt.Sprintf("  pub: %s", u.PubKeyHex)) + "\n\n")

		friends := u.GetFriends()
		if len(friends) > 0 {
			right.WriteString(activeStyle.Render("  Friends:") + "\n")
			for _, f := range friends {
				name := m.resolveNickname(f)
				right.WriteString(fmt.Sprintf("    %s (%s)\n", name, shortKey(f)))
			}
			right.WriteString("\n")
		}

		pending := u.GetPendingRequests()
		var incoming, outgoing []string
		for _, r := range pending {
			name := m.resolveNickname(r.CounterpartPub)
			label := fmt.Sprintf("%s (%s)", name, shortKey(r.CounterpartPub))
			if r.Direction == "received" {
				incoming = append(incoming, label)
			} else {
				outgoing = append(outgoing, label)
			}
		}

		if len(incoming) > 0 {
			inStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Bold(true)
			right.WriteString(inStyle.Render("  Incoming requests:") + "\n")
			for _, r := range incoming {
				right.WriteString(fmt.Sprintf("    %s\n", r))
			}
			right.WriteString("\n")
		}

		if len(outgoing) > 0 {
			right.WriteString(dimStyle.Render("  Sent requests:") + "\n")
			for _, r := range outgoing {
				right.WriteString(fmt.Sprintf("    %s\n", r))
			}
			right.WriteString("\n")
		}

		logs := u.GetEventLog()
		if len(logs) > 0 {
			right.WriteString(dimStyle.Render("  Recent events:") + "\n")
			start := 0
			if len(logs) > 5 {
				start = len(logs) - 5
			}
			for _, e := range logs[start:] {
				dir := "<<"
				if e.Direction == "sent" {
					dir = ">>"
				}
				right.WriteString(fmt.Sprintf("    %s %s %s\n",
					e.Time.Format("15:04:05"), dir, e.Detail))
			}
		}
	}

	leftStr := left.String()
	rightStr := right.String()

	leftLines := strings.Split(leftStr, "\n")
	rightLines := strings.Split(rightStr, "\n")

	maxLines := len(leftLines)
	if len(rightLines) > maxLines {
		maxLines = len(rightLines)
	}

	var result strings.Builder
	leftWidth := 38
	for i := 0; i < maxLines; i++ {
		l := ""
		if i < len(leftLines) {
			l = leftLines[i]
		}
		r := ""
		if i < len(rightLines) {
			r = rightLines[i]
		}

		padded := l
		visible := visibleLen(l)
		if visible < leftWidth {
			padded = l + strings.Repeat(" ", leftWidth-visible)
		}
		result.WriteString(padded + " | " + r + "\n")
	}

	return result.String()
}

func (m SimModel) renderLog() string {
	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("99"))
	dimStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("242"))

	var s strings.Builder
	s.WriteString(titleStyle.Render("Event Log") + "\n\n")

	users := m.coord.Users()
	type logWithUser struct {
		user  string
		entry sim.EventLogEntry
	}

	var all []logWithUser
	for _, u := range users {
		for _, e := range u.GetEventLog() {
			all = append(all, logWithUser{user: u.Nickname, entry: e})
		}
	}

	if len(all) == 0 {
		s.WriteString(dimStyle.Render("  No events yet. Use 's' to send a friend request.") + "\n")
		return s.String()
	}

	// Sort by time (simple insertion sort — small lists)
	for i := 1; i < len(all); i++ {
		for j := i; j > 0 && all[j].entry.Time.Before(all[j-1].entry.Time); j-- {
			all[j], all[j-1] = all[j-1], all[j]
		}
	}

	// Show last 20
	start := 0
	if len(all) > 20 {
		start = len(all) - 20
	}

	for i, item := range all[start:] {
		dir := "<<"
		dirStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
		if item.entry.Direction == "sent" {
			dir = ">>"
			dirStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("99"))
		}

		cursor := "  "
		if m.cursor == i {
			cursor = "> "
		}

		line := fmt.Sprintf("%s%s %-8s %s %s",
			cursor,
			item.entry.Time.Format("15:04:05"),
			item.user,
			dirStyle.Render(dir),
			item.entry.Detail,
		)
		s.WriteString(line + "\n")
	}

	return s.String()
}

func (m SimModel) renderSimHelp() string {
	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("99"))
	dimStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("242"))

	var s strings.Builder
	s.WriteString(titleStyle.Render("Help — Friendship Sim") + "\n\n")

	s.WriteString(dimStyle.Render("Views:") + "\n")
	s.WriteString("  u     Users + friendship state\n")
	s.WriteString("  e     Event log\n")
	s.WriteString("  h     This help\n\n")

	s.WriteString(dimStyle.Render("Actions:") + "\n")
	s.WriteString("  1-9   Select user by number\n")
	s.WriteString("  s     Send friend request (from selected user)\n")
	s.WriteString("  a     Accept first pending request (for selected user)\n")
	s.WriteString("  r     Reject first pending request (for selected user)\n\n")

	s.WriteString(dimStyle.Render("Navigation:") + "\n")
	s.WriteString("  j/k   Move cursor up/down\n")
	s.WriteString("  Enter Select user in list\n")
	s.WriteString("  q     Quit\n\n")

	s.WriteString(dimStyle.Render("Flutter Connection:") + "\n")
	s.WriteString("  Add these relays in Settings:\n")
	for _, url := range m.coord.RelayURLs() {
		s.WriteString(fmt.Sprintf("    %s\n", url))
	}

	return s.String()
}

func (m SimModel) totalLogEntries() int {
	total := 0
	for _, u := range m.coord.Users() {
		total += len(u.GetEventLog())
	}
	if total > 20 {
		return 20
	}
	return total
}

func (m SimModel) resolveNickname(pub string) string {
	for _, u := range m.coord.Users() {
		if u.PubKeyHex == pub {
			return u.Nickname
		}
	}
	return shortKey(pub)
}

func shortKey(pub string) string {
	if len(pub) > 8 {
		return pub[:8]
	}
	return pub
}

// visibleLen estimates visible character count (strips ANSI escape codes)
func visibleLen(s string) int {
	n := 0
	inEsc := false
	for _, r := range s {
		if r == '\x1b' {
			inEsc = true
			continue
		}
		if inEsc {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
				inEsc = false
			}
			continue
		}
		n++
	}
	return n
}

func RunSim(coord *sim.Coordinator) error {
	p := tea.NewProgram(
		NewSimModel(coord),
		tea.WithAltScreen(),
	)
	_, err := p.Run()
	return err
}
