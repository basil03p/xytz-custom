package player

import (
	"os/exec"
	"syscall"
	"testing"
)

func TestPlayerManagerInitialState(t *testing.T) {
	pm := NewPlayerManager()

	if pm.IsRunning() {
		t.Error("New PlayerManager should not report running")
	}
}

func TestPlayerManagerKillWhenIdle(t *testing.T) {
	pm := NewPlayerManager()

	// Should not panic when killing with no process
	pm.Kill()

	if pm.IsRunning() {
		t.Error("Player should still not be running after Kill")
	}
}

func TestPlayerManagerNilState(t *testing.T) {
	pm := NewPlayerManager()

	// Verify initial state is nil
	if pm.current != nil {
		t.Error("Initial current state should be nil")
	}
}

func TestPlayerManagerMultipleKills(t *testing.T) {
	pm := NewPlayerManager()

	// Multiple kills should not panic
	pm.Kill()
	pm.Kill()
	pm.Kill()

	if pm.IsRunning() {
		t.Error("Player should not be running after multiple kills")
	}
}

func TestResolveBackendExplicitFFplay(t *testing.T) {
	if got := resolveBackend("ffplay"); got != "ffplay" {
		t.Errorf("resolveBackend(%q) = %q, want ffplay", "ffplay", got)
	}
}

func TestResolveBackendExplicitFFplayCaseInsensitive(t *testing.T) {
	if got := resolveBackend(" FFplay "); got != "ffplay" {
		t.Errorf("resolveBackend(%q) = %q, want ffplay", " FFplay ", got)
	}
}

func TestResolveBackendMPVFallsBackWhenMissing(t *testing.T) {
	// mpv is not expected to be installed in the test environment, so a
	// preference of "mpv" (or empty) should fall back to ffplay.
	if mpvAvailable() {
		t.Skip("mpv is installed in this environment; fallback path not exercised")
	}

	if got := resolveBackend("mpv"); got != "ffplay" {
		t.Errorf("resolveBackend(%q) = %q, want ffplay (mpv unavailable)", "mpv", got)
	}

	if got := resolveBackend(""); got != "ffplay" {
		t.Errorf("resolveBackend(%q) = %q, want ffplay (mpv unavailable)", "", got)
	}
}

func TestPlayerManagerKillTerminatesLivePlayer(t *testing.T) {
	pm := NewPlayerManager()
	cmd := exec.Command("sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Skipf("cannot start sleep process: %v", err)
	}
	pm.current = &PlayerState{Process: cmd}

	pm.Kill()

	if pm.current != nil {
		t.Fatal("current should be nil after Kill")
	}
	_ = cmd.Wait()
	if err := cmd.Process.Signal(syscall.Signal(0)); err == nil {
		t.Fatal("player process still alive after Kill")
	}
}

func TestPlayerManagerKillFinishedPlayerStaysIntentional(t *testing.T) {
	pm := NewPlayerManager()
	cmd := exec.Command("true")
	if err := cmd.Start(); err != nil {
		t.Skipf("cannot start true process: %v", err)
	}
	_ = cmd.Wait()

	state := &PlayerState{Process: cmd}
	pm.current = state

	pm.Kill()

	if !state.KilledIntentionally {
		t.Fatal("killing an already-finished player was treated as a failure")
	}
}

func TestResolveBackendSupportsOtherAndCustomPlayers(t *testing.T) {
	if got := resolveBackend("VLC"); got != "vlc" {
		t.Errorf("resolveBackend(%q) = %q, want vlc", "VLC", got)
	}

	custom := `"/usr/local/bin/My Player" --fs`
	if got := resolveBackend(custom); got != custom {
		t.Errorf("resolveBackend(%q) = %q, want %q", custom, got, custom)
	}
}

func TestSplitCommand(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    []string
		wantErr bool
	}{
		{
			name:  "simple player",
			input: "vlc",
			want:  []string{"vlc"},
		},
		{
			name:  "quoted path with flags",
			input: `"C:\Program Files\VideoLAN\VLC\vlc.exe" --fullscreen --rate=1.5`,
			want:  []string{`C:\Program Files\VideoLAN\VLC\vlc.exe`, "--fullscreen", "--rate=1.5"},
		},
		{
			name:  "single quoted args",
			input: `myplayer '--flag=hello world' {url}`,
			want:  []string{"myplayer", "--flag=hello world", "{url}"},
		},
		{
			name:    "unterminated quote",
			input:   `"unclosed`,
			wantErr: true,
		},
		{
			name:    "empty",
			input:   "   ",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := SplitCommand(tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("SplitCommand(%q) err = %v, wantErr=%v", tt.input, err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if len(got) != len(tt.want) {
				t.Fatalf("SplitCommand(%q) = %#v, want %#v", tt.input, got, tt.want)
			}
			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Errorf("arg[%d] = %q, want %q", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestNormalizePlayerKind(t *testing.T) {
	cases := map[string]string{
		"mpv":                       "mpv",
		"/usr/bin/mpv":              "mpv",
		`C:\tools\mpv.exe`:          "mpv",
		"ffplay":                    "ffplay",
		"cvlc":                      "vlc",
		"VLC.EXE":                   "vlc",
		"iina-cli":                  "iina",
		"celluloid":                 "celluloid",
		"smplayer":                  "smplayer",
		"mplayer":                   "mplayer",
		"mpc-hc64.exe":              "mpc-hc",
		"mpc-be64.exe":              "mpc-be",
		"PotPlayerMini64.exe":       "potplayer",
		"/opt/custom/watch-it-here": "generic",
	}

	for input, want := range cases {
		if got := NormalizePlayerKind(input); got != want {
			t.Errorf("NormalizePlayerKind(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestBuildArgsHelpers(t *testing.T) {
	mpvArgs := buildMPVArgs([]string{"--fs"}, "--ytdl-format=", "137+140", "https://youtu.be/abc")
	wantMPV := []string{"--fs", "--ytdl-format=137+140", "https://youtu.be/abc"}
	if len(mpvArgs) != len(wantMPV) {
		t.Fatalf("buildMPVArgs = %#v, want %#v", mpvArgs, wantMPV)
	}
	for i := range wantMPV {
		if mpvArgs[i] != wantMPV[i] {
			t.Errorf("mpvArgs[%d] = %q, want %q", i, mpvArgs[i], wantMPV[i])
		}
	}

	simple := buildSimpleURLArgs([]string{"--play", "{url}", "--loop"}, "https://stream")
	wantSimple := []string{"--play", "https://stream", "--loop"}
	if len(simple) != len(wantSimple) {
		t.Fatalf("buildSimpleURLArgs = %#v, want %#v", simple, wantSimple)
	}
	for i := range wantSimple {
		if simple[i] != wantSimple[i] {
			t.Errorf("simple[%d] = %q, want %q", i, simple[i], wantSimple[i])
		}
	}

	vlcSplit := buildSplitStreamArgs("vlc", nil, "https://v", "https://a", "My Video")
	wantVLC := []string{"https://v", "--input-slave=https://a", "--meta-title=My Video"}
	if len(vlcSplit) != len(wantVLC) {
		t.Fatalf("buildSplitStreamArgs(vlc) = %#v, want %#v", vlcSplit, wantVLC)
	}
	for i := range wantVLC {
		if vlcSplit[i] != wantVLC[i] {
			t.Errorf("vlcSplit[%d] = %q, want %q", i, vlcSplit[i], wantVLC[i])
		}
	}

	if got := muxedFallbackFormat(720); got != "b[height<=720]/b" {
		t.Errorf("muxedFallbackFormat(720) = %q, want b[height<=720]/b", got)
	}
	if got := muxedFallbackFormat(0); got != "b" {
		t.Errorf("muxedFallbackFormat(0) = %q, want b", got)
	}
}

func TestDiscoverPlayersIncludesCustomConfigured(t *testing.T) {
	players := DiscoverPlayers("/opt/custom/myplayer --fs")
	if len(players) == 0 {
		t.Fatal("expected discovered players list to be non-empty")
	}
	if !players[0].IsCustom || players[0].Command != "/opt/custom/myplayer --fs" {
		t.Fatalf("first player = %+v, want configured custom player", players[0])
	}
}
