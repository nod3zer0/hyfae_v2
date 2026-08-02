package tui

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"nod3zer0/hyfae-v2/backend/pkg/testbench/actions"
	"nod3zer0/hyfae-v2/backend/pkg/testbench/engine"
	"nod3zer0/hyfae-v2/backend/pkg/testbench/inspect"
	"nod3zer0/hyfae-v2/backend/pkg/testbench/users"
)

type view int

const (
	viewMain view = iota
	viewUsers
	viewFeed
	viewActions
	viewSwarm
	viewHelp
)

type inputMode int

const (
	inputNone inputMode = iota
	inputPostContent
	inputReplyContent
	inputTrustWeight
	inputSwarmConnect
	inputSwarmPort
)

type Model struct {
	eng        *engine.Engine
	userMgr    *users.Manager
	actionExec *actions.Executor
	inspector  *inspect.Inspector

	currentView  view
	cursor       int
	users        []*users.TestUser
	feedItems    []inspect.FeedItem
	width        int
	height       int
	message      string
	messageTime  time.Time

	// Input handling
	textInput    textinput.Model
	inputMode    inputMode
	selectedPost *inspect.FeedItem
	selectedUser *users.TestUser

	// Swarm state
	swarmStatus map[string]any
	swarmStats  map[string]any
}

type clearMessageMsg struct{}

func clearMessageAfter(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(t time.Time) tea.Msg {
		return clearMessageMsg{}
	})
}

func NewModel(eng *engine.Engine, userMgr *users.Manager, actionExec *actions.Executor, inspector *inspect.Inspector) Model {
	ti := textinput.New()
	ti.Placeholder = "Enter text..."
	ti.CharLimit = 280
	ti.Width = 60

	return Model{
		eng:         eng,
		userMgr:     userMgr,
		actionExec:  actionExec,
		inspector:   inspector,
		currentView: viewMain,
		users:       userMgr.ListUsers(),
		textInput:   ti,
		inputMode:   inputNone,
	}
}

func (m Model) Init() tea.Cmd {
	return nil
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// Handle message clearing
	switch msg.(type) {
	case clearMessageMsg:
		m.message = ""
		return m, nil
	}

	// If in input mode, handle text input first
	if m.inputMode != inputNone {
		switch msg := msg.(type) {
		case tea.KeyMsg:
			switch msg.String() {
			case "ctrl+c":
				return m, tea.Quit

			case "esc":
				m.inputMode = inputNone
				m.textInput.Blur()
				m.textInput.SetValue("")
				m.selectedPost = nil
				m.selectedUser = nil
				m.message = "Cancelled"
				return m, clearMessageAfter(2 * time.Second)

			case "enter":
				return m.handleInputSubmit()

			default:
				var cmd tea.Cmd
				m.textInput, cmd = m.textInput.Update(msg)
				return m, cmd
			}
		}
		return m, nil
	}

	// Normal navigation mode
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit

		case "h":
			m.currentView = viewHelp
			m.cursor = 0

		case "m":
			m.currentView = viewMain
			m.cursor = 0

		case "u":
			m.currentView = viewUsers
			m.users = m.userMgr.ListUsers()
			m.cursor = 0

		case "f":
			m.currentView = viewFeed
			m.cursor = 0
			// Load feed for active user
			if m.userMgr.ActiveUser() != nil {
				items, err := m.inspector.GetFeed(m.userMgr.ActiveUser().NostrPub, 20)
				if err != nil {
					m.message = fmt.Sprintf("Error loading feed: %v", err)
				} else {
					m.feedItems = items
				}
			}

		case "a":
			m.currentView = viewActions
			m.cursor = 0

		case "s":
			m.currentView = viewSwarm
			m.cursor = 0
			m.refreshSwarmState()

		case "R":
			if m.currentView == viewSwarm {
				m.refreshSwarmState()
				m.message = "Swarm state refreshed"
				return m, clearMessageAfter(2 * time.Second)
			}

		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}

		case "down", "j":
			maxCursor := 0
			switch m.currentView {
			case viewMain:
				maxCursor = 5
			case viewUsers:
				maxCursor = len(m.users) - 1
			case viewFeed:
				maxCursor = len(m.feedItems) - 1
			case viewActions:
				maxCursor = 4
			case viewSwarm:
				maxCursor = 6
			}
			if m.cursor < maxCursor {
				m.cursor++
			}

		case "enter":
			return m.handleEnter()

		// Quick actions in feed view
		case "r":
			if m.currentView == viewFeed && m.cursor < len(m.feedItems) && m.userMgr.ActiveUser() != nil {
				m.selectedPost = &m.feedItems[m.cursor]
				m.inputMode = inputReplyContent
				m.textInput.Placeholder = "Reply content..."
				m.textInput.SetValue("")
				m.textInput.Focus()
				m.message = "Type your reply (ESC to cancel)"
				return m, textinput.Blink
			}

		case "l":
			if m.currentView == viewFeed && m.cursor < len(m.feedItems) && m.userMgr.ActiveUser() != nil {
				item := &m.feedItems[m.cursor]
				action := actions.NewLikeAction(m.actionExec, item.EventID, "+")
				_, err := m.actionExec.Execute(m.eng.Context(), m.userMgr.ActiveUser(), action)
				if err != nil {
					m.message = fmt.Sprintf("Error: %v", err)
				} else {
					m.message = "✓ Post liked!"
				}
				return m, clearMessageAfter(2 * time.Second)
			}
		}

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
	}

	return m, nil
}

func (m *Model) handleEnter() (tea.Model, tea.Cmd) {
	switch m.currentView {
	case viewMain:
		switch m.cursor {
		case 0:
			m.currentView = viewUsers
			m.users = m.userMgr.ListUsers()
		case 1:
			m.currentView = viewFeed
			if m.userMgr.ActiveUser() != nil {
				items, _ := m.inspector.GetFeed(m.userMgr.ActiveUser().NostrPub, 20)
				m.feedItems = items
			}
		case 2:
			m.currentView = viewActions
		case 3:
			m.currentView = viewSwarm
			m.cursor = 0
			m.refreshSwarmState()
		case 4:
			m.currentView = viewHelp
		case 5:
			return *m, tea.Quit
		}

	case viewUsers:
		if m.cursor < len(m.users) {
			user := m.users[m.cursor]
			err := m.userMgr.SwitchActiveUser(user.Nickname)
			if err != nil {
				m.message = fmt.Sprintf("Error switching user: %v", err)
			} else {
				m.message = fmt.Sprintf("✓ Switched to user: %s", user.Nickname)
			}
			return *m, clearMessageAfter(2 * time.Second)
		}

	case viewActions:
		if m.userMgr.ActiveUser() == nil {
			m.message = "No active user! Press 'u' to select a user first"
			return *m, clearMessageAfter(3 * time.Second)
		}

		switch m.cursor {
		case 0: // Create Post
			m.inputMode = inputPostContent
			m.textInput.Placeholder = "Post content (max 280 chars)..."
			m.textInput.SetValue("")
			m.textInput.Focus()
			m.message = "Type your post (ESC to cancel)"
			return *m, textinput.Blink

		case 1: // Reply to Post
			m.message = "Go to Feed (f) and select a post, then press 'r' to reply"
			return *m, clearMessageAfter(3 * time.Second)

		case 2: // Like Post
			m.message = "Go to Feed (f) and select a post, then press 'l' to like"
			return *m, clearMessageAfter(3 * time.Second)

		case 3: // Evaluate Trust
			if len(m.users) < 2 {
				m.message = "Need at least 2 users. Create more users first!"
				return *m, clearMessageAfter(3 * time.Second)
			}
			m.currentView = viewUsers
			m.message = "Select a user to evaluate trust for (Enter to select)"
			// Remember we're in trust mode by setting a flag
			m.selectedUser = nil
			return *m, nil

		case 4: // Add Friend
			if len(m.users) < 2 {
				m.message = "Need at least 2 users. Create more users first!"
				return *m, clearMessageAfter(3 * time.Second)
			}
			m.currentView = viewUsers
			m.message = "Select a user to add as friend (Enter to select)"
			// Remember we're in friend mode
			m.selectedUser = m.userMgr.ActiveUser()
			return *m, nil
		}

	case viewSwarm:
		return m.handleSwarmAction()

	case viewFeed:
		if m.cursor < len(m.feedItems) {
			m.message = "Press 'r' to reply, 'l' to like this post"
			return *m, clearMessageAfter(3 * time.Second)
		}
	}

	return *m, nil
}

func (m *Model) handleInputSubmit() (tea.Model, tea.Cmd) {
	value := strings.TrimSpace(m.textInput.Value())

	if value == "" {
		m.message = "Cannot submit empty input"
		return *m, clearMessageAfter(2 * time.Second)
	}

	switch m.inputMode {
	case inputPostContent:
		// Execute post action
		action := actions.NewPostAction(m.actionExec, value, []string{})
		result, err := m.actionExec.Execute(m.eng.Context(), m.userMgr.ActiveUser(), action)

		if err != nil {
			m.message = fmt.Sprintf("Error creating post: %v", err)
		} else {
			m.message = fmt.Sprintf("✓ Post created: %s", result.EventID[:8])
			// Refresh feed
			items, _ := m.inspector.GetFeed(m.userMgr.ActiveUser().NostrPub, 20)
			m.feedItems = items
		}

	case inputReplyContent:
		if m.selectedPost != nil {
			action := actions.NewReplyAction(m.actionExec, m.selectedPost.EventID, value)
			result, err := m.actionExec.Execute(m.eng.Context(), m.userMgr.ActiveUser(), action)

			if err != nil {
				m.message = fmt.Sprintf("Error posting reply: %v", err)
			} else {
				m.message = fmt.Sprintf("✓ Reply posted: %s", result.EventID[:8])
				// Refresh feed
				items, _ := m.inspector.GetFeed(m.userMgr.ActiveUser().NostrPub, 20)
				m.feedItems = items
			}
		}
		m.selectedPost = nil

	case inputTrustWeight:
		// Parse weight (should be 0-5, convert to 0-1)
		var weight float64
		_, err := fmt.Sscanf(value, "%f", &weight)
		if err != nil || weight < 0 || weight > 5 {
			m.message = "Invalid weight. Enter a number between 0-5"
			return *m, clearMessageAfter(3 * time.Second)
		}

		// Convert to 0-1 scale
		weight = weight / 5.0

		if m.selectedUser != nil {
			action := actions.NewTrustEvaluateAction(
				m.actionExec,
				m.selectedUser.Npub,
				"general",
				weight,
				"manual",
				"Set via TUI",
			)
			_, err := m.actionExec.Execute(m.eng.Context(), m.userMgr.ActiveUser(), action)

			if err != nil {
				m.message = fmt.Sprintf("Error setting trust: %v", err)
			} else {
				m.message = fmt.Sprintf("✓ Trust for %s set to %.1f", m.selectedUser.Nickname, weight*5.0)
			}
		}
		m.selectedUser = nil

	case inputSwarmConnect:
		_, err := m.swarmCall("peers.connect", map[string]string{"multiaddr": value})
		if err != nil {
			m.message = fmt.Sprintf("Connect failed: %v", err)
		} else {
			m.message = "Connected to peer"
			m.refreshSwarmState()
		}

	case inputSwarmPort:
		var port int
		fmt.Sscanf(value, "%d", &port)
		if port <= 0 || port > 65535 {
			m.message = "Invalid port number"
			return *m, clearMessageAfter(2 * time.Second)
		}
		_, err := m.swarmCall("start", map[string]any{"port": port})
		if err != nil {
			m.message = fmt.Sprintf("Start failed: %v", err)
		} else {
			m.message = fmt.Sprintf("Swarm started on port %d", port)
			m.refreshSwarmState()
		}
	}

	// Reset input state
	m.inputMode = inputNone
	m.textInput.Blur()
	m.textInput.SetValue("")
	m.textInput.CharLimit = 280

	return *m, clearMessageAfter(3 * time.Second)
}

func (m Model) View() string {
	var s strings.Builder

	// Header
	headerStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("99")).
		Background(lipgloss.Color("235")).
		Padding(0, 1)

	header := headerStyle.Render("Hyfae V2 Testbench - Interactive TUI")
	s.WriteString(header + "\n\n")

	// Active user indicator
	if m.userMgr.ActiveUser() != nil {
		activeStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color("42")).
			Bold(true)
		s.WriteString(activeStyle.Render(fmt.Sprintf("Active User: %s (%s)",
			m.userMgr.ActiveUser().Nickname,
			m.userMgr.ActiveUser().Archetype)))
		s.WriteString("\n\n")
	} else {
		warningStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color("196")).
			Bold(true)
		s.WriteString(warningStyle.Render("No active user - press 'u' to select one"))
		s.WriteString("\n\n")
	}

	// If in input mode, show input prompt
	if m.inputMode != inputNone {
		promptStyle := lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("99"))

		var promptText string
		switch m.inputMode {
		case inputPostContent:
			promptText = "Create Post"
		case inputReplyContent:
			promptText = "Reply to Post"
		case inputTrustWeight:
			promptText = "Set Trust Score (0-5)"
		case inputSwarmConnect:
			promptText = "Connect to Peer"
		case inputSwarmPort:
			promptText = "Start Swarm"
		}

		s.WriteString(promptStyle.Render(promptText) + "\n\n")
		s.WriteString(m.textInput.View())
		s.WriteString("\n\n")

		hintStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color("242")).
			Italic(true)
		s.WriteString(hintStyle.Render("Press Enter to submit | ESC to cancel"))
	} else {
		// Render current view
		switch m.currentView {
		case viewMain:
			s.WriteString(m.renderMain())
		case viewUsers:
			s.WriteString(m.renderUsers())
		case viewFeed:
			s.WriteString(m.renderFeed())
		case viewActions:
			s.WriteString(m.renderActions())
		case viewSwarm:
			s.WriteString(m.renderSwarm())
		case viewHelp:
			s.WriteString(m.renderHelp())
		}
	}

	// Message bar
	if m.message != "" {
		s.WriteString("\n\n")
		msgStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color("226")).
			Bold(true)
		s.WriteString(msgStyle.Render("→ " + m.message))
	}

	// Footer
	s.WriteString("\n\n")
	footerStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("241"))

	switch m.currentView {
	case viewFeed:
		s.WriteString(footerStyle.Render("q: quit | h: help | m: menu | ↑/↓: navigate | r: reply | l: like | enter: info"))
	case viewSwarm:
		s.WriteString(footerStyle.Render("q: quit | m: menu | ↑/↓: navigate | enter: select action | R: refresh"))
	default:
		s.WriteString(footerStyle.Render("q: quit | h: help | m: menu | u: users | f: feed | a: actions | s: swarm | ↑/↓: navigate"))
	}

	return s.String()
}

func (m Model) renderMain() string {
	titleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("99"))

	var s strings.Builder
	s.WriteString(titleStyle.Render("Main Menu") + "\n\n")

	options := []string{
		"👥 Users - View and switch users",
		"📰 Feed - View posts and interact",
		"⚡ Actions - Create posts, evaluate trust",
		"🌐 Swarm - P2P node management",
		"❓ Help - Keyboard shortcuts",
		"🚪 Quit",
	}

	for i, opt := range options {
		cursor := "  "
		if m.cursor == i {
			cursor = "› "
		}
		style := lipgloss.NewStyle()
		if m.cursor == i {
			style = style.Foreground(lipgloss.Color("42")).Bold(true)
		}
		s.WriteString(fmt.Sprintf("%s%s\n", cursor, style.Render(opt)))
	}

	return s.String()
}

func (m Model) renderUsers() string {
	titleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("99"))

	var s strings.Builder
	s.WriteString(titleStyle.Render("Users") + "\n\n")

	if len(m.users) == 0 {
		s.WriteString("  No users created yet.\n")
		s.WriteString("  Use CLI: testbench user create <nickname>\n")
		return s.String()
	}

	headerStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("242"))
	s.WriteString(headerStyle.Render("  Nickname        Archetype       Status") + "\n")

	for i, user := range m.users {
		cursor := "  "
		if m.cursor == i {
			cursor = "› "
		}

		status := ""
		if m.userMgr.ActiveUser() != nil && m.userMgr.ActiveUser().Nickname == user.Nickname {
			status = "★ ACTIVE"
		}

		style := lipgloss.NewStyle()
		if m.cursor == i {
			style = style.Foreground(lipgloss.Color("42")).Bold(true)
		}

		line := fmt.Sprintf("%s%-15s %-15s %s",
			cursor,
			user.Nickname,
			user.Archetype,
			status)
		s.WriteString(style.Render(line) + "\n")
	}

	s.WriteString("\n  Press Enter to switch to selected user\n")

	return s.String()
}

func (m Model) renderFeed() string {
	titleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("99"))

	var s strings.Builder
	s.WriteString(titleStyle.Render("Feed") + "\n\n")

	if m.userMgr.ActiveUser() == nil {
		s.WriteString("  No active user. Switch to a user first (press 'u').\n")
		return s.String()
	}

	if len(m.feedItems) == 0 {
		s.WriteString("  Feed is empty.\n")
		s.WriteString("  Create posts using Actions menu (press 'a').\n")
		return s.String()
	}

	for i, item := range m.feedItems {
		cursor := "  "
		if m.cursor == i {
			cursor = "› "
		}

		style := lipgloss.NewStyle()
		if m.cursor == i {
			style = style.Background(lipgloss.Color("236"))
		}

		authorStyle := lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("99"))

		wotStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color("42"))
		if item.WoTScore < 2.5 {
			wotStyle = wotStyle.Foreground(lipgloss.Color("196"))
		}

		timeStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color("242"))

		content := item.Content
		if len(content) > 60 {
			content = content[:57] + "..."
		}

		author := item.Author
		if author == "" {
			author = item.AuthorPub[:8]
		}

		line := fmt.Sprintf("%s%s %s\n   %s\n   WoT: %s | 💬 %d 👍 %d 🔁 %d | %s",
			cursor,
			authorStyle.Render(author),
			timeStyle.Render(item.Timestamp.Format("15:04")),
			content,
			wotStyle.Render(fmt.Sprintf("%.1f", item.WoTScore)),
			item.Replies,
			item.Likes,
			item.Reposts,
			item.EventID[:8]+"...",
		)

		s.WriteString(style.Render(line) + "\n\n")
	}

	return s.String()
}

func (m Model) renderActions() string {
	titleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("99"))

	var s strings.Builder
	s.WriteString(titleStyle.Render("Actions") + "\n\n")

	if m.userMgr.ActiveUser() == nil {
		s.WriteString("  No active user. Switch to a user first (press 'u').\n")
		return s.String()
	}

	s.WriteString("  Select an action to perform:\n\n")

	actions := []string{
		"📝 Create Post - Write a new post",
		"💬 Reply to Post - Reply from feed (shortcut: f → r)",
		"👍 Like Post - Like from feed (shortcut: f → l)",
		"⭐ Evaluate Trust - Set trust score for a user",
		"👥 Add Friend - Add user as friend",
	}

	for i, action := range actions {
		cursor := "  "
		if m.cursor == i {
			cursor = "› "
		}
		style := lipgloss.NewStyle()
		if m.cursor == i {
			style = style.Foreground(lipgloss.Color("42")).Bold(true)
		}
		s.WriteString(fmt.Sprintf("%s%s\n", cursor, style.Render(action)))
	}

	return s.String()
}

func (m Model) renderHelp() string {
	titleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("99"))

	helpStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("242"))

	var s strings.Builder
	s.WriteString(titleStyle.Render("Help - Interactive TUI") + "\n\n")

	s.WriteString(helpStyle.Render("Navigation:") + "\n")
	s.WriteString("  ↑/↓ or k/j  Navigate\n")
	s.WriteString("  Enter       Select\n")
	s.WriteString("  ESC         Cancel input\n")
	s.WriteString("  q           Quit\n\n")

	s.WriteString(helpStyle.Render("Views:") + "\n")
	s.WriteString("  m           Main menu\n")
	s.WriteString("  u           Users\n")
	s.WriteString("  f           Feed\n")
	s.WriteString("  a           Actions\n")
	s.WriteString("  s           Swarm (P2P)\n")
	s.WriteString("  h           Help\n\n")

	s.WriteString(helpStyle.Render("Feed Quick Actions:") + "\n")
	s.WriteString("  r           Reply to selected post\n")
	s.WriteString("  l           Like selected post\n\n")

	s.WriteString(helpStyle.Render("Swarm Quick Actions:") + "\n")
	s.WriteString("  R           Refresh swarm state\n\n")

	s.WriteString(helpStyle.Render("How To Use:") + "\n")
	s.WriteString("  1. Press 'u' to select and activate a user\n")
	s.WriteString("  2. Press 'a' to create posts or evaluate trust\n")
	s.WriteString("  3. Press 'f' to view feed and interact with posts\n")
	s.WriteString("  4. Use 'r' and 'l' in feed for quick reply/like\n")

	return s.String()
}

func (m *Model) swarmCall(operation string, payload any) (map[string]any, error) {
	var raw json.RawMessage
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		raw = b
	} else {
		raw = json.RawMessage(`{}`)
	}
	result, err := m.eng.SwarmService().Handle(operation, raw)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	json.Unmarshal(result, &out)
	return out, nil
}

func (m *Model) refreshSwarmState() {
	status, _ := m.swarmCall("status", nil)
	if status != nil {
		m.swarmStatus = status
	}
	stats, _ := m.swarmCall("stats.local", nil)
	if stats != nil {
		m.swarmStats = stats
	}
}

func (m *Model) handleSwarmAction() (tea.Model, tea.Cmd) {
	switch m.cursor {
	case 0: // Start
		m.inputMode = inputSwarmPort
		m.textInput.Placeholder = "Port (e.g. 4001)..."
		m.textInput.SetValue("4001")
		m.textInput.Focus()
		m.message = "Enter listen port (ESC to cancel)"
		return *m, textinput.Blink

	case 1: // Stop
		_, err := m.swarmCall("stop", nil)
		if err != nil {
			m.message = fmt.Sprintf("Stop failed: %v", err)
		} else {
			m.message = "Swarm stopped"
			m.refreshSwarmState()
		}
		return *m, clearMessageAfter(3 * time.Second)

	case 2: // Connect
		m.inputMode = inputSwarmConnect
		m.textInput.Placeholder = "/ip4/.../tcp/.../p2p/12D3KooW..."
		m.textInput.SetValue("")
		m.textInput.CharLimit = 512
		m.textInput.Focus()
		m.message = "Enter peer multiaddr (ESC to cancel)"
		return *m, textinput.Blink

	case 3: // Volunteer Start
		_, err := m.swarmCall("volunteer.start", nil)
		if err != nil {
			m.message = fmt.Sprintf("Volunteer failed: %v", err)
		} else {
			m.message = "Volunteering started"
		}
		return *m, clearMessageAfter(3 * time.Second)

	case 4: // Config
		config, err := m.swarmCall("config.get", nil)
		if err != nil {
			m.message = fmt.Sprintf("Config error: %v", err)
		} else {
			m.message = fmt.Sprintf("port=%v role=%v enabled=%v", config["port"], config["role"], config["enabled"])
		}
		return *m, clearMessageAfter(5 * time.Second)

	case 5: // Community Stats
		result, _ := m.eng.SwarmService().Handle("stats.community", json.RawMessage(`{}`))
		m.message = string(result)
		return *m, clearMessageAfter(5 * time.Second)

	case 6: // Refresh
		m.refreshSwarmState()
		m.message = "Refreshed"
		return *m, clearMessageAfter(2 * time.Second)
	}

	return *m, nil
}

func (m Model) renderSwarm() string {
	titleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("99"))

	dimStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("242"))

	valStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("42")).
		Bold(true)

	var s strings.Builder
	s.WriteString(titleStyle.Render("P2P Swarm") + "\n\n")

	// Status panel
	s.WriteString(dimStyle.Render("Status:") + "\n")
	if m.swarmStatus != nil {
		running := m.swarmStatus["running"] == true
		p2p := m.swarmStatus["p2p"] == true

		if running {
			s.WriteString("  State:   " + valStyle.Render("RUNNING") + "\n")
		} else {
			offStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("196")).Bold(true)
			s.WriteString("  State:   " + offStyle.Render("STOPPED") + "\n")
		}
		s.WriteString(fmt.Sprintf("  P2P:     %v\n", p2p))

		if peerID, ok := m.swarmStatus["peerId"]; ok && peerID != nil {
			id := fmt.Sprintf("%v", peerID)
			if len(id) > 20 {
				id = id[:12] + "..." + id[len(id)-6:]
			}
			s.WriteString("  PeerID:  " + valStyle.Render(id) + "\n")
		}
		if peers, ok := m.swarmStatus["connectedPeers"]; ok {
			s.WriteString(fmt.Sprintf("  Peers:   %v\n", peers))
		}
		if addrs, ok := m.swarmStatus["listenAddrs"]; ok {
			if addrList, ok := addrs.([]any); ok {
				for _, a := range addrList {
					s.WriteString(fmt.Sprintf("  Listen:  %v\n", a))
				}
			}
		}
	} else {
		s.WriteString("  (no data - press R to refresh)\n")
	}

	// Stats panel
	s.WriteString("\n" + dimStyle.Render("Local Stats:") + "\n")
	if m.swarmStats != nil {
		s.WriteString(fmt.Sprintf("  Sent:     %v bytes / %v blocks\n",
			m.swarmStats["bytesSent"], m.swarmStats["blocksSent"]))
		s.WriteString(fmt.Sprintf("  Received: %v bytes / %v blocks\n",
			m.swarmStats["bytesReceived"], m.swarmStats["blocksReceived"]))
		s.WriteString(fmt.Sprintf("  Local:    %v blocks stored\n",
			m.swarmStats["localBlocks"]))
	}

	// Actions
	s.WriteString("\n" + dimStyle.Render("Actions:") + "\n")

	swarmActions := []string{
		"Start swarm node",
		"Stop swarm node",
		"Connect to peer",
		"Start volunteering",
		"Show config",
		"Community leaderboard",
		"Refresh",
	}

	for i, a := range swarmActions {
		cursor := "  "
		if m.cursor == i {
			cursor = "> "
		}
		style := lipgloss.NewStyle()
		if m.cursor == i {
			style = style.Foreground(lipgloss.Color("42")).Bold(true)
		}
		s.WriteString(fmt.Sprintf("%s%s\n", cursor, style.Render(a)))
	}

	return s.String()
}

// Run starts the TUI application
func Run(eng *engine.Engine, userMgr *users.Manager, actionExec *actions.Executor, inspector *inspect.Inspector) error {
	p := tea.NewProgram(
		NewModel(eng, userMgr, actionExec, inspector),
		tea.WithAltScreen(),
	)
	_, err := p.Run()
	return err
}