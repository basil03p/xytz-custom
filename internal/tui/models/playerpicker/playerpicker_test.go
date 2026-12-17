package playerpicker

import (
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	zone "github.com/lrstanley/bubblezone/v2"
	"github.com/xdagiz/xytz/internal/config"
	appctx "github.com/xdagiz/xytz/internal/tui/context"
	"github.com/xdagiz/xytz/internal/types"
)

func setupPickerTest(t *testing.T) *appctx.AppContext {
	t.Helper()
	zone.NewGlobal()
	t.Cleanup(zone.Close)

	cfg := config.GetDefault()
	return appctx.New(cfg, filepath.Join(t.TempDir(), "config.yaml"), config.ResolveRuntimeOptions(cfg, nil))
}

func batchMsgs(t *testing.T, cmd tea.Cmd) []tea.Msg {
	t.Helper()
	if cmd == nil {
		t.Fatal("expected non-nil cmd")
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, c := range batch {
			if c != nil {
				out = append(out, c())
			}
		}
		return out
	}
	return []tea.Msg{msg}
}

func TestPlayerPickerSelectPresetEmitsPlayVideoMsg(t *testing.T) {
	ctx := setupPickerTest(t)
	m := NewModel(ctx)
	m.Open(types.OpenPlayerPickerMsg{
		SelectedVideo: types.VideoItem{ID: "vid1", VideoTitle: "Demo Video"},
		URL:           "https://www.youtube.com/watch?v=vid1",
		FormatID:      "137+140",
		FormatLabel:   "1080p60 mp4",
		FormatHeight:  1080,
		Origin:        types.StateFormatList,
	})

	if len(m.Players) == 0 {
		t.Fatal("expected at least one player preset")
	}

	m.setSelectedIdx(0)
	wantPlayer := m.Players[0].Command

	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	msgs := batchMsgs(t, cmd)
	if len(msgs) != 1 {
		t.Fatalf("got %d msgs, want 1", len(msgs))
	}
	play, ok := msgs[0].(types.PlayVideoMsg)
	if !ok {
		t.Fatalf("msg type = %T, want types.PlayVideoMsg", msgs[0])
	}
	if play.Player != wantPlayer {
		t.Fatalf("Player = %q, want %q", play.Player, wantPlayer)
	}
	if play.FormatID != "137+140" || play.FormatLabel != "1080p60 mp4" || play.FormatHeight != 1080 {
		t.Fatalf("unexpected format fields: %+v", play)
	}
}

func TestPlayerPickerSaveDefaultEmitsSetPlayerAndPlayVideo(t *testing.T) {
	ctx := setupPickerTest(t)
	m := NewModel(ctx)
	m.Open(types.OpenPlayerPickerMsg{
		SelectedVideo: types.VideoItem{ID: "vid1", VideoTitle: "Demo Video"},
		Origin:        types.StateVideoList,
	})
	m.setSelectedIdx(0)

	updated, _ := m.Update(tea.KeyPressMsg{Code: 's'})
	m = updated
	if !m.SaveAsDefault {
		t.Fatal("expected SaveAsDefault to toggle on")
	}

	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	msgs := batchMsgs(t, cmd)
	if len(msgs) != 2 {
		t.Fatalf("got %d msgs, want 2 (SetPlayerMsg + PlayVideoMsg)", len(msgs))
	}

	var sawSet, sawPlay bool
	for _, msg := range msgs {
		switch msg.(type) {
		case types.SetPlayerMsg:
			sawSet = true
		case types.PlayVideoMsg:
			sawPlay = true
		}
	}
	if !sawSet || !sawPlay {
		t.Fatalf("expected SetPlayerMsg and PlayVideoMsg, got %#v", msgs)
	}
}

func TestPlayerPickerCustomPlayerInput(t *testing.T) {
	ctx := setupPickerTest(t)
	m := NewModel(ctx)
	m.Open(types.OpenPlayerPickerMsg{
		SelectedVideo: types.VideoItem{ID: "vid1", VideoTitle: "Demo Video"},
		FormatID:      "22",
		FormatLabel:   "720p mp4",
		Origin:        types.StateFormatList,
	})

	m.setSelectedIdx(len(m.Players))
	m.CustomInput.SetValue("potplayer --autoplay")

	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	msgs := batchMsgs(t, cmd)
	if len(msgs) != 1 {
		t.Fatalf("got %d msgs, want 1", len(msgs))
	}
	play, ok := msgs[0].(types.PlayVideoMsg)
	if !ok {
		t.Fatalf("msg type = %T, want types.PlayVideoMsg", msgs[0])
	}
	if play.Player != "potplayer --autoplay" {
		t.Fatalf("Player = %q, want %q", play.Player, "potplayer --autoplay")
	}
}

func TestPlayerPickerEscReturnsToOrigin(t *testing.T) {
	ctx := setupPickerTest(t)
	m := NewModel(ctx)
	m.Open(types.OpenPlayerPickerMsg{
		SelectedVideo: types.VideoItem{ID: "vid1", VideoTitle: "Demo Video"},
		Origin:        types.StateFormatList,
	})

	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	msgs := batchMsgs(t, cmd)
	back, ok := msgs[0].(types.GoBackMsg)
	if !ok {
		t.Fatalf("msg type = %T, want types.GoBackMsg", msgs[0])
	}
	if back.From != types.StatePlayerPicker || back.To != types.StateFormatList {
		t.Fatalf("GoBackMsg = %+v, want From=StatePlayerPicker To=StateFormatList", back)
	}
}

func TestPlayerPickerViewShowsFormatAndCustomOption(t *testing.T) {
	ctx := setupPickerTest(t)
	m := NewModel(ctx)
	m.Open(types.OpenPlayerPickerMsg{
		SelectedVideo: types.VideoItem{ID: "vid1", VideoTitle: "Demo Video"},
		FormatID:      "137+140",
		FormatLabel:   "1080p60 mp4",
		Origin:        types.StateFormatList,
	})
	m = m.HandleResize(120, 40)

	view := m.View()
	if !strings.Contains(view, "Select a Player") {
		t.Fatalf("expected 'Select a Player' in view:\n%s", view)
	}
	if !strings.Contains(view, "1080p60 mp4") {
		t.Fatalf("expected format label in view:\n%s", view)
	}
	if !strings.Contains(view, "Custom player") {
		t.Fatalf("expected Custom player option in view:\n%s", view)
	}
}
