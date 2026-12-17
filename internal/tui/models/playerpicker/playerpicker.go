package playerpicker

import (
	"fmt"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	zone "github.com/lrstanley/bubblezone/v2"
	"github.com/xdagiz/xytz/internal/medialink"
	"github.com/xdagiz/xytz/internal/player"
	appctx "github.com/xdagiz/xytz/internal/tui/context"
	"github.com/xdagiz/xytz/internal/tui/keys"
	"github.com/xdagiz/xytz/internal/tui/models"
	"github.com/xdagiz/xytz/internal/types"
	"github.com/xdagiz/xytz/internal/utils"
)

type Model struct {
	ctx          *appctx.AppContext
	Width        int
	Height       int
	Video        types.VideoItem
	URL          string
	SiteName     string
	FormatID     string
	FormatLabel  string
	FormatHeight int
	Origin       types.State

	Players       []player.PlayerInfo
	SelectedIdx   int
	CustomInput   textinput.Model
	SaveAsDefault bool
	prefix        string
}

func NewModel(ctx *appctx.AppContext) Model {
	ti := textinput.New()
	ti.Placeholder = "Enter player command or path (e.g. vlc, potplayer, mpv --fs)"
	ti.Prompt = "❯ "
	s := textinput.DefaultStyles(true)
	s.Focused.Prompt = ctx.Styles.FormatCustomInputPrompt
	s.Focused.Placeholder = lipgloss.NewStyle().Foreground(ctx.Styles.TextMutedColor)
	s.Focused.Text = lipgloss.NewStyle().Foreground(ctx.Styles.TextPrimaryColor)
	s.Cursor.Color = ctx.Styles.AccentPrimaryColor
	ti.SetStyles(s)

	return Model{
		ctx:         ctx,
		CustomInput: ti,
		prefix:      zone.NewPrefix(),
	}
}

func (m *Model) ApplyTheme() {
	s := textinput.DefaultStyles(true)
	s.Focused.Prompt = m.ctx.Styles.FormatCustomInputPrompt
	s.Focused.Placeholder = lipgloss.NewStyle().Foreground(m.ctx.Styles.TextMutedColor)
	s.Focused.Text = lipgloss.NewStyle().Foreground(m.ctx.Styles.TextPrimaryColor)
	s.Cursor.Color = m.ctx.Styles.AccentPrimaryColor
	m.CustomInput.SetStyles(s)
}

func (m *Model) Open(msg types.OpenPlayerPickerMsg) {
	m.Video = msg.SelectedVideo
	m.URL = msg.URL
	if m.URL == "" && msg.SelectedVideo.ID != "" {
		m.URL = medialink.ResolveVideoItemURL(msg.SelectedVideo)
	}
	m.SiteName = medialink.GetSiteNameFromURL(m.URL)
	m.FormatID = msg.FormatID
	m.FormatLabel = msg.FormatLabel
	m.FormatHeight = msg.FormatHeight
	m.Origin = msg.Origin
	if m.Origin == "" {
		m.Origin = types.StateVideoList
	}

	configured := ""
	if m.ctx != nil && m.ctx.Config != nil {
		configured = strings.TrimSpace(m.ctx.Config.Player)
	}

	m.Players = player.DiscoverPlayers(configured)
	m.SaveAsDefault = false
	m.CustomInput.SetValue("")
	m.CustomInput.Blur()

	m.SelectedIdx = 0
	for i, p := range m.Players {
		if strings.EqualFold(p.Command, configured) || strings.EqualFold(p.Name, configured) {
			m.SelectedIdx = i
			break
		}
	}

	if len(m.Players) > 0 && !m.Players[m.SelectedIdx].Available {
		for i, p := range m.Players {
			if p.Available {
				m.SelectedIdx = i
				break
			}
		}
	}
}

func (m Model) Init() tea.Cmd {
	return nil
}

func (m Model) HandleResize(w, h int) Model {
	m.Width = w
	m.Height = h
	if w > 14 {
		m.CustomInput.SetWidth(w - 14)
	}
	return m
}

func (m Model) customIdx() int {
	return len(m.Players)
}

func (m Model) isCustomSelected() bool {
	return m.SelectedIdx == m.customIdx()
}

func (m *Model) setSelectedIdx(idx int) {
	total := len(m.Players) + 1
	if total <= 0 {
		m.SelectedIdx = 0
		return
	}
	if idx < 0 {
		idx = total - 1
	} else if idx >= total {
		idx = 0
	}
	m.SelectedIdx = idx
	if m.isCustomSelected() {
		m.CustomInput.Focus()
	} else {
		m.CustomInput.Blur()
	}
}

func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.MouseReleaseMsg:
		if msg.Button == tea.MouseLeft {
			if zone.Get(m.prefix + "confirm").InBounds(msg) {
				return m, m.confirmSelection()
			}
			if zone.Get(m.prefix + "default").InBounds(msg) {
				m.SaveAsDefault = !m.SaveAsDefault
				return m, nil
			}
			if zone.Get(m.prefix + "cancel").InBounds(msg) {
				return m, m.goBack()
			}
			for i := 0; i <= len(m.Players); i++ {
				if zone.Get(m.prefix + "player_" + strconv.Itoa(i)).InBounds(msg) {
					if i != m.SelectedIdx {
						m.setSelectedIdx(i)
						return m, nil
					}
					return m, m.confirmSelection()
				}
			}
		}

	case tea.MouseWheelMsg:
		switch msg.Button {
		case tea.MouseWheelUp:
			m.setSelectedIdx(m.SelectedIdx - 1)
		case tea.MouseWheelDown:
			m.setSelectedIdx(m.SelectedIdx + 1)
		}
		return m, nil

	case tea.KeyPressMsg:
		if m.isCustomSelected() {
			switch msg.String() {
			case "esc":
				return m, m.goBack()
			case "up":
				m.setSelectedIdx(m.SelectedIdx - 1)
				return m, nil
			case "down", "tab":
				m.setSelectedIdx(m.SelectedIdx + 1)
				return m, nil
			case "ctrl+s":
				m.SaveAsDefault = !m.SaveAsDefault
				return m, nil
			case "enter":
				return m, m.confirmSelection()
			}

			var inputCmd tea.Cmd
			m.CustomInput, inputCmd = m.CustomInput.Update(msg)
			return m, inputCmd
		}

		switch {
		case key.Matches(msg, keys.Keys.Up):
			m.setSelectedIdx(m.SelectedIdx - 1)
			return m, nil

		case key.Matches(msg, keys.Keys.Down):
			m.setSelectedIdx(m.SelectedIdx + 1)
			return m, nil

		case key.Matches(msg, keys.Keys.TabNext):
			m.setSelectedIdx(m.SelectedIdx + 1)
			return m, nil

		case key.Matches(msg, keys.Keys.TabPrev):
			m.setSelectedIdx(m.SelectedIdx - 1)
			return m, nil

		case key.Matches(msg, keys.Keys.SetDefaultPlayer):
			m.SaveAsDefault = !m.SaveAsDefault
			return m, nil

		case key.Matches(msg, keys.Keys.Back):
			return m, m.goBack()

		case key.Matches(msg, keys.Keys.Enter), key.Matches(msg, keys.Keys.PlayVideo), key.Matches(msg, keys.Keys.WatchWith):
			return m, m.confirmSelection()
		}
	}

	return m, nil
}

func (m Model) goBack() tea.Cmd {
	origin := m.Origin
	if origin == "" {
		origin = types.StateVideoList
	}
	return func() tea.Msg {
		return types.GoBackMsg{From: types.StatePlayerPicker, To: origin}
	}
}

func (m Model) selectedPlayerCommand() (string, bool) {
	if m.isCustomSelected() {
		cmd := strings.TrimSpace(m.CustomInput.Value())
		if cmd == "" {
			return "", false
		}
		return cmd, true
	}

	if m.SelectedIdx >= 0 && m.SelectedIdx < len(m.Players) {
		return m.Players[m.SelectedIdx].Command, true
	}

	return "", false
}

func (m Model) confirmSelection() tea.Cmd {
	chosenPlayer, ok := m.selectedPlayerCommand()
	if !ok {
		return func() tea.Msg {
			return types.ShowToastMsg{Message: "Enter a player command or choose a player"}
		}
	}

	playCmd := func() tea.Msg {
		return types.PlayVideoMsg{
			SelectedVideo: m.Video,
			URL:           m.URL,
			FormatID:      m.FormatID,
			FormatLabel:   m.FormatLabel,
			FormatHeight:  m.FormatHeight,
			Player:        chosenPlayer,
		}
	}

	if m.SaveAsDefault {
		saveCmd := func() tea.Msg {
			return types.SetPlayerMsg{Name: chosenPlayer}
		}
		return tea.Batch(saveCmd, playCmd)
	}

	return playCmd
}

func (m Model) View() string {
	var s strings.Builder

	if m.Video.ID != "" || m.Video.VideoTitle != "" {
		s.WriteString(models.VideoInfoView(
			m.ctx.Styles,
			m.Video.Title(),
			m.Video.Channel,
			m.URL,
			m.Video.UploadDate,
			m.Video.Duration,
			m.Video.Views,
			"",
			m.SiteName,
		))
	} else if m.URL != "" {
		s.WriteString(m.ctx.Styles.SectionHeaderStyle.Render("Watch Video"))
		s.WriteRune('\n')
		s.WriteString(m.ctx.Styles.MutedStyle.Render(utils.Truncate(m.URL, 70)))
		s.WriteRune('\n')
	}

	formatText := m.FormatLabel
	if formatText == "" {
		formatText = m.FormatID
	}
	if formatText == "" && m.ctx != nil && m.ctx.Config != nil {
		formatText = m.ctx.Config.DefaultQuality
	}
	if formatText != "" {
		s.WriteString(m.ctx.Styles.MutedStyle.Render("Format: "))
		s.WriteString(m.ctx.Styles.AccentPrimaryStyle.Render(formatText))
		s.WriteRune('\n')
	}

	s.WriteString(m.ctx.Styles.SectionHeaderStyle.
		Foreground(m.ctx.Styles.AccentPrimaryColor).
		Padding(1, 0).
		Render("Select a Player"))
	s.WriteRune('\n')

	configured := ""
	if m.ctx != nil && m.ctx.Config != nil {
		configured = strings.TrimSpace(m.ctx.Config.Player)
	}

	availableBadge := lipgloss.NewStyle().Foreground(m.ctx.Styles.StatusSuccessColor).Render("[installed]")
	unavailableBadge := m.ctx.Styles.MutedStyle.Render("[not found]")
	defaultBadge := lipgloss.NewStyle().Foreground(m.ctx.Styles.AccentSecondaryColor).Render("[default]")

	for i, p := range m.Players {
		selected := i == m.SelectedIdx
		isDefault := strings.EqualFold(p.Command, configured) || strings.EqualFold(p.Name, configured)

		label := p.DisplayName
		if !p.IsCustom && !strings.EqualFold(p.DisplayName, p.Name) {
			label = fmt.Sprintf("%s (%s)", p.DisplayName, p.Name)
		}

		var line string
		if selected {
			line = m.ctx.Styles.AccentPrimaryStyle.Render("● " + label)
		} else if p.Available {
			line = lipgloss.NewStyle().Foreground(m.ctx.Styles.TextPrimaryColor).Render("○ " + label)
		} else {
			line = m.ctx.Styles.MutedStyle.Render("○ " + label)
		}

		line += " "
		if p.Available {
			line += availableBadge
		} else {
			line += unavailableBadge
		}
		if isDefault {
			line += " " + defaultBadge
		}

		s.WriteString(zone.Mark(m.prefix+"player_"+strconv.Itoa(i), line))
		s.WriteRune('\n')

		if selected && p.Description != "" {
			s.WriteString(m.ctx.Styles.MutedStyle.Render("  └─ " + p.Description))
			s.WriteRune('\n')
		}
	}

	customIdx := len(m.Players)
	customSelected := m.SelectedIdx == customIdx
	var customLine string
	if customSelected {
		customLine = m.ctx.Styles.AccentPrimaryStyle.Render("● Custom player (any command or path)")
	} else {
		customLine = lipgloss.NewStyle().Foreground(m.ctx.Styles.TextPrimaryColor).Render("○ Custom player (any command or path)")
	}
	s.WriteString(zone.Mark(m.prefix+"player_"+strconv.Itoa(customIdx), customLine))
	s.WriteRune('\n')

	if customSelected {
		s.WriteString("  " + m.CustomInput.View())
		s.WriteRune('\n')
	}

	s.WriteRune('\n')
	s.WriteString(zone.Mark(m.prefix+"confirm", m.ctx.Styles.AccentPrimaryStyle.Render("[↵] Watch")))
	s.WriteString("  ")
	defaultState := "Off"
	defaultStyle := m.ctx.Styles.MutedStyle
	if m.SaveAsDefault {
		defaultState = "On"
		defaultStyle = lipgloss.NewStyle().Foreground(m.ctx.Styles.AccentSecondaryColor)
	}
	s.WriteString(zone.Mark(m.prefix+"default", defaultStyle.Render("[s] Save as default: "+defaultState)))
	s.WriteString("  ")
	s.WriteString(zone.Mark(m.prefix+"cancel", m.ctx.Styles.MutedStyle.Render("[x] Cancel")))
	s.WriteRune('\n')

	return lipgloss.NewStyle().Padding(0, 1).Render(s.String())
}
