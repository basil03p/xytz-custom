package slash

import (
	"strings"

	"github.com/sahilm/fuzzy"
	"github.com/xdagiz/xytz/internal/player"
	"github.com/xdagiz/xytz/internal/theme"
)

type Command struct {
	Name        string
	Description string
	Usage       string
}

var AllCommands = []Command{
	{
		Name:        "channel",
		Description: "List videos from a specific channel using @username",
		Usage:       "/channel <username>",
	},
	{
		Name:        "channels",
		Description: "Search for YouTube channels",
		Usage:       "/channels <query>",
	},
	{
		Name:        "playlist",
		Description: "List videos of a playlist",
		Usage:       "/playlist <id>",
	},
	{
		Name:        "playlists",
		Description: "Search for YouTube playlists",
		Usage:       "/playlists <query>",
	},
	{
		Name:        "play",
		Description: "Play a video with url",
		Usage:       "/play <url>",
	},
	{
		Name:        "player",
		Description: "Set default video player (mpv, vlc, ffplay, or custom)",
		Usage:       "/player <name>",
	},
	{
		Name:        "resume",
		Description: "Resume unfinished download",
		Usage:       "/resume",
	},
	{
		Name:        "later",
		Description: "Browse and download videos saved for later",
		Usage:       "/later",
	},
	{
		Name:        "theme",
		Description: "Switch to a preset theme",
		Usage:       "/theme <name>",
	},
	{
		Name:        "now",
		Description: "Go to Now Playing",
		Usage:       "/now",
	},
	{
		Name:        "help",
		Description: "Show available commands",
		Usage:       "/help",
	},
	{
		Name:        "spotify",
		Description: "Fetch and download a Spotify track or album",
		Usage:       "/spotify <url>",
	},
}

type MatchResult struct {
	Command Command
	Score   float64
}

func ParseCommand(input string) (cmd string, args string, isSlash bool) {
	input = strings.TrimSpace(input)
	if !strings.HasPrefix(input, "/") {
		return "", "", false
	}

	rest := strings.TrimPrefix(input, "/")

	spaceIdx := strings.Index(rest, " ")
	if spaceIdx == -1 {
		return rest, "", true
	}

	cmd = rest[:spaceIdx]
	args = strings.TrimSpace(rest[spaceIdx:])
	return cmd, args, true
}

func FuzzyMatch(query string) []MatchResult {
	query = strings.TrimPrefix(query, "/")

	if query == "" {
		results := make([]MatchResult, len(AllCommands))
		for i, cmd := range AllCommands {
			results[i] = MatchResult{Command: cmd, Score: 0}
		}
		return results
	}

	patterns := make([]string, len(AllCommands))
	for i, cmd := range AllCommands {
		patterns[i] = cmd.Name
	}

	matches := fuzzy.Find(query, patterns)

	var results []MatchResult
	for _, match := range matches {
		if match.Score > 0 {
			results = append(results, MatchResult{
				Command: AllCommands[match.Index],
				Score:   float64(match.Score),
			})
		}
	}

	return results
}

type ThemeMatchResult struct {
	Name  string
	Score float64
}

func FuzzyMatchThemes(query string) []ThemeMatchResult {
	knownThemes := theme.KnownThemes()

	if query == "" {
		results := make([]ThemeMatchResult, len(knownThemes))
		for i, t := range knownThemes {
			results[i] = ThemeMatchResult{Name: t, Score: 1000}
		}
		return results
	}

	matches := fuzzy.Find(query, knownThemes)

	var results []ThemeMatchResult
	for _, match := range matches {
		if match.Score > 0 {
			results = append(results, ThemeMatchResult{
				Name:  knownThemes[match.Index],
				Score: float64(match.Score),
			})
		}
	}

	if len(results) == 0 {
		for i, t := range knownThemes {
			if strings.Contains(strings.ToLower(t), strings.ToLower(query)) {
				results = append(results, ThemeMatchResult{
					Name:  knownThemes[i],
					Score: 500,
				})
			}
		}
	}

	return results
}

type PlayerMatchResult struct {
	Info  player.PlayerInfo
	Score float64
}

func FuzzyMatchPlayers(query string, configured string) []PlayerMatchResult {
	players := player.DiscoverPlayers(configured)
	query = strings.TrimSpace(query)

	if query == "" {
		results := make([]PlayerMatchResult, len(players))
		for i, p := range players {
			results[i] = PlayerMatchResult{Info: p, Score: 1000}
		}
		return results
	}

	patterns := make([]string, len(players))
	for i, p := range players {
		patterns[i] = p.Name + " " + p.DisplayName
	}

	matches := fuzzy.Find(query, patterns)

	var results []PlayerMatchResult
	for _, match := range matches {
		if match.Score > 0 {
			results = append(results, PlayerMatchResult{
				Info:  players[match.Index],
				Score: float64(match.Score),
			})
		}
	}

	if len(results) == 0 {
		lowerQ := strings.ToLower(query)
		for _, p := range players {
			if strings.Contains(strings.ToLower(p.Name), lowerQ) || strings.Contains(strings.ToLower(p.DisplayName), lowerQ) {
				results = append(results, PlayerMatchResult{
					Info:  p,
					Score: 500,
				})
			}
		}
	}

	return results
}
