package player

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unicode"
)

type PlayerInfo struct {
	Name        string
	DisplayName string
	Description string
	Command     string
	Available   bool
	IsCustom    bool
}

type playerSpec struct {
	name        string
	displayName string
	description string
	binaries    []string
	windowsDirs []string
	macPaths    []string
	osFilter    string // "", "windows", "darwin", "linux"
}

var knownPlayerSpecs = []playerSpec{
	{
		name:        "mpv",
		displayName: "MPV",
		description: "Native yt-dlp playback (supports all resolutions)",
		binaries:    []string{"mpv"},
	},
	{
		name:        "vlc",
		displayName: "VLC",
		description: "VLC Media Player",
		binaries:    []string{"vlc"},
		windowsDirs: []string{
			`VideoLAN\VLC\vlc.exe`,
		},
		macPaths: []string{
			"/Applications/VLC.app/Contents/MacOS/VLC",
		},
	},
	{
		name:        "ffplay",
		displayName: "FFplay",
		description: "FFmpeg stream player",
		binaries:    []string{"ffplay"},
	},
	{
		name:        "iina",
		displayName: "IINA",
		description: "Modern macOS player (mpv-based)",
		binaries:    []string{"iina-cli", "iina"},
		macPaths: []string{
			"/Applications/IINA.app/Contents/MacOS/iina-cli",
			"/Applications/IINA.app/Contents/MacOS/IINA",
		},
		osFilter: "darwin",
	},
	{
		name:        "celluloid",
		displayName: "Celluloid",
		description: "GTK frontend for mpv",
		binaries:    []string{"celluloid"},
		osFilter:    "linux",
	},
	{
		name:        "smplayer",
		displayName: "SMPlayer",
		description: "Qt media player",
		binaries:    []string{"smplayer"},
		windowsDirs: []string{
			`SMPlayer\smplayer.exe`,
		},
	},
	{
		name:        "mplayer",
		displayName: "MPlayer",
		description: "Classic CLI media player",
		binaries:    []string{"mplayer"},
	},
	{
		name:        "mpc-hc",
		displayName: "MPC-HC",
		description: "Media Player Classic - Home Cinema",
		binaries:    []string{"mpc-hc64", "mpc-hc"},
		windowsDirs: []string{
			`MPC-HC\mpc-hc64.exe`,
			`MPC-HC\mpc-hc.exe`,
		},
		osFilter: "windows",
	},
	{
		name:        "mpc-be",
		displayName: "MPC-BE",
		description: "Media Player Classic - Black Edition",
		binaries:    []string{"mpc-be64", "mpc-be"},
		windowsDirs: []string{
			`MPC-BE x64\mpc-be64.exe`,
			`MPC-BE\mpc-be.exe`,
		},
		osFilter: "windows",
	},
	{
		name:        "potplayer",
		displayName: "PotPlayer",
		description: "Daum PotPlayer",
		binaries:    []string{"potplayermini64", "potplayermini", "potplayer"},
		windowsDirs: []string{
			`DAUM\PotPlayer\PotPlayerMini64.exe`,
			`DAUM\PotPlayer\PotPlayerMini.exe`,
		},
		osFilter: "windows",
	},
}

func KnownPlayerNames() []string {
	names := make([]string, 0, len(knownPlayerSpecs))
	for _, spec := range knownPlayerSpecs {
		names = append(names, spec.name)
	}
	return names
}

func IsKnownPlayerName(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	for _, spec := range knownPlayerSpecs {
		if spec.name == lower {
			return true
		}
	}
	return false
}

func findSpecByName(name string) (playerSpec, bool) {
	lower := strings.ToLower(strings.TrimSpace(name))
	for _, spec := range knownPlayerSpecs {
		if spec.name == lower {
			return spec, true
		}
	}
	return playerSpec{}, false
}

func resolveSpecExecutable(spec playerSpec) (string, bool) {
	for _, bin := range spec.binaries {
		if p, err := exec.LookPath(bin); err == nil && p != "" {
			return p, true
		}
	}

	if runtime.GOOS == "windows" {
		roots := []string{
			os.Getenv("ProgramFiles"),
			os.Getenv("ProgramFiles(x86)"),
			os.Getenv("LocalAppData"),
		}
		for _, root := range roots {
			if root == "" {
				continue
			}
			for _, rel := range spec.windowsDirs {
				candidate := filepath.Join(root, rel)
				if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
					return candidate, true
				}
			}
		}
	}

	if runtime.GOOS == "darwin" {
		for _, candidate := range spec.macPaths {
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
				return candidate, true
			}
		}
	}

	return "", false
}

func DiscoverPlayers(configured string) []PlayerInfo {
	var available []PlayerInfo
	var unavailable []PlayerInfo

	for _, spec := range knownPlayerSpecs {
		cmdPath, ok := resolveSpecExecutable(spec)
		if !ok && spec.osFilter != "" && spec.osFilter != runtime.GOOS {
			continue
		}

		info := PlayerInfo{
			Name:        spec.name,
			DisplayName: spec.displayName,
			Description: spec.description,
			Command:     spec.name,
			Available:   ok,
		}
		if ok && cmdPath != "" {
			info.Command = spec.name
		}

		if ok {
			available = append(available, info)
		} else {
			unavailable = append(unavailable, info)
		}
	}

	result := make([]PlayerInfo, 0, len(available)+len(unavailable)+1)

	configured = strings.TrimSpace(configured)
	if configured != "" && !IsKnownPlayerName(configured) {
		parts, err := SplitCommand(configured)
		customAvailable := false
		if err == nil && len(parts) > 0 {
			if _, lookErr := exec.LookPath(parts[0]); lookErr == nil {
				customAvailable = true
			} else if stat, statErr := os.Stat(parts[0]); statErr == nil && !stat.IsDir() {
				customAvailable = true
			}
		}
		result = append(result, PlayerInfo{
			Name:        configured,
			DisplayName: configured,
			Description: "Configured custom player",
			Command:     configured,
			Available:   customAvailable,
			IsCustom:    true,
		})
	}

	result = append(result, available...)
	result = append(result, unavailable...)
	return result
}

func SplitCommand(input string) ([]string, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return nil, fmt.Errorf("empty player command")
	}

	var args []string
	var cur strings.Builder
	inToken := false
	var quote rune

	runes := []rune(input)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if quote != 0 {
			if r == quote {
				quote = 0
				continue
			}
			if r == '\\' && quote == '"' && i+1 < len(runes) && (runes[i+1] == '"' || runes[i+1] == '\\') {
				i++
				cur.WriteRune(runes[i])
				continue
			}
			cur.WriteRune(r)
			continue
		}

		if r == '"' || r == '\'' {
			quote = r
			inToken = true
			continue
		}

		if unicode.IsSpace(r) {
			if inToken {
				args = append(args, cur.String())
				cur.Reset()
				inToken = false
			}
			continue
		}

		cur.WriteRune(r)
		inToken = true
	}

	if quote != 0 {
		return nil, fmt.Errorf("unterminated quote in player command")
	}

	if inToken {
		args = append(args, cur.String())
	}

	if len(args) == 0 {
		return nil, fmt.Errorf("empty player command")
	}

	return args, nil
}

func NormalizePlayerKind(exe string) string {
	base := filepath.Base(strings.TrimSpace(exe))
	lower := strings.ToLower(base)
	lower = strings.TrimSuffix(lower, ".exe")

	switch lower {
	case "mpv":
		return "mpv"
	case "ffplay":
		return "ffplay"
	case "vlc", "cvlc":
		return "vlc"
	case "iina", "iina-cli":
		return "iina"
	case "celluloid":
		return "celluloid"
	case "smplayer":
		return "smplayer"
	case "mplayer":
		return "mplayer"
	case "mpc-hc", "mpc-hc64":
		return "mpc-hc"
	case "mpc-be", "mpc-be64":
		return "mpc-be"
	case "potplayer", "potplayermini", "potplayermini64":
		return "potplayer"
	default:
		return "generic"
	}
}

func resolveCommandExecutable(exe string) string {
	if p, err := exec.LookPath(exe); err == nil && p != "" {
		return p
	}
	if spec, ok := findSpecByName(exe); ok {
		if resolved, found := resolveSpecExecutable(spec); found {
			return resolved
		}
		if len(spec.binaries) > 0 {
			return spec.binaries[0]
		}
	}
	return exe
}

func containsURLPlaceholder(args []string) bool {
	return slices.ContainsFunc(args, func(a string) bool {
		return strings.Contains(a, "{url}")
	})
}
