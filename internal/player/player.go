package player

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"

	log "charm.land/log/v2"
	"github.com/xdagiz/xytz/internal/config"
	"github.com/xdagiz/xytz/internal/types"
	"github.com/xdagiz/xytz/internal/ytdlp"
)

type ExitHandler func(video types.VideoItem, url string, exitErr error)

type PlayerState struct {
	Process             *exec.Cmd
	YTDLPProcess        *exec.Cmd
	CancelResolve       context.CancelFunc
	KilledIntentionally bool
}

type PlayerManager struct {
	mu      sync.Mutex
	current *PlayerState
}

type PlayOptions struct {
	Config             *config.Config
	CookiesFromBrowser string
	Cookies            string
	FormatHeight       int
}

type StartResult struct {
	Started        bool
	ErrMsg         string
	ResolvedPlayer string
}

func NewPlayerManager() *PlayerManager {
	return &PlayerManager{}
}

func (pm *PlayerManager) IsRunning() bool {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	if pm.current == nil || pm.current.Process == nil || pm.current.Process.Process == nil {
		return false
	}

	err := pm.current.Process.Process.Signal(syscall.Signal(0))
	return err == nil
}

func (pm *PlayerManager) Kill() {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	if pm.current == nil {
		return
	}

	pm.current.KilledIntentionally = true

	if pm.current.CancelResolve != nil {
		pm.current.CancelResolve()
	}

	if pm.current.YTDLPProcess != nil && pm.current.YTDLPProcess.Process != nil {
		ytdlp.TerminateProcessAsync(pm.current.YTDLPProcess)
	}

	if pm.current.Process != nil {
		ytdlp.TerminateProcessAsync(pm.current.Process)
	}

	pm.current = nil
}

func mpvAvailable() bool {
	_, err := exec.LookPath("mpv")
	return err == nil
}

func resolveBackend(preference string) string {
	trimmed := strings.TrimSpace(preference)
	lower := strings.ToLower(trimmed)

	switch lower {
	case "ffplay":
		return "ffplay"
	case "", "mpv":
		if mpvAvailable() {
			return "mpv"
		}
		return "ffplay"
	default:
		if IsKnownPlayerName(lower) {
			return lower
		}
		return trimmed
	}
}

func (pm *PlayerManager) Start(url string, ytdlFormat string, playerPreference string, video types.VideoItem, onExit ExitHandler) StartResult {
	return pm.StartWithOptions(url, ytdlFormat, playerPreference, video, PlayOptions{}, onExit)
}

func (pm *PlayerManager) StartWithOptions(url string, ytdlFormat string, playerPreference string, video types.VideoItem, opts PlayOptions, onExit ExitHandler) StartResult {
	pm.Kill()

	backend := resolveBackend(playerPreference)
	parts, err := SplitCommand(backend)
	if err != nil {
		return StartResult{ErrMsg: fmt.Sprintf("Invalid player command: %v", err)}
	}

	exe := resolveCommandExecutable(parts[0])
	baseArgs := parts[1:]
	kind := NormalizePlayerKind(parts[0])

	switch kind {
	case "ffplay":
		res := pm.startWithFFplay(url, ytdlFormat, exe, baseArgs, video, opts, onExit)
		res.ResolvedPlayer = backend
		return res
	case "mpv":
		args := buildMPVArgs(baseArgs, "--ytdl-format=", ytdlFormat, url)
		res := pm.startSingleProcess(exe, args, backend, url, video, onExit)
		res.ResolvedPlayer = backend
		return res
	case "iina":
		extra := append([]string{"--no-stdin"}, baseArgs...)
		args := buildMPVArgs(extra, "--mpv-ytdl-format=", ytdlFormat, url)
		res := pm.startSingleProcess(exe, args, backend, url, video, onExit)
		res.ResolvedPlayer = backend
		return res
	case "celluloid":
		args := buildMPVArgs(baseArgs, "--mpv-ytdl-format=", ytdlFormat, url)
		res := pm.startSingleProcess(exe, args, backend, url, video, onExit)
		res.ResolvedPlayer = backend
		return res
	default:
		res := pm.startWithResolvedStream(kind, backend, exe, baseArgs, url, ytdlFormat, video, opts, onExit)
		res.ResolvedPlayer = backend
		return res
	}
}

func buildMPVArgs(baseArgs []string, formatPrefix, ytdlFormat, url string) []string {
	args := make([]string, 0, len(baseArgs)+2)
	replaced := false
	for _, a := range baseArgs {
		if strings.Contains(a, "{url}") {
			args = append(args, strings.ReplaceAll(a, "{url}", url))
			replaced = true
		} else {
			args = append(args, a)
		}
	}

	if ytdlFormat != "" {
		args = append(args, formatPrefix+ytdlFormat)
	}

	if !replaced {
		args = append(args, url)
	}

	return args
}

func buildSimpleURLArgs(baseArgs []string, targetURL string, extraArgs ...string) []string {
	args := make([]string, 0, len(baseArgs)+len(extraArgs)+1)
	replaced := false
	for _, a := range baseArgs {
		if strings.Contains(a, "{url}") {
			args = append(args, strings.ReplaceAll(a, "{url}", targetURL))
			replaced = true
		} else {
			args = append(args, a)
		}
	}

	if !replaced {
		args = append(args, targetURL)
	}

	args = append(args, extraArgs...)
	return args
}

func (pm *PlayerManager) startSingleProcess(exe string, args []string, displayName string, url string, video types.VideoItem, onExit ExitHandler) StartResult {
	cmd := exec.Command(exe, args...)
	ytdlp.ConfigureProcessGroup(cmd)

	if err := cmd.Start(); err != nil {
		log.Error("failed to play video", "player", displayName, "err", err)
		return StartResult{ErrMsg: fmt.Sprintf("Failed to play video with %s: %v", displayName, err)}
	}

	pm.mu.Lock()
	pm.current = &PlayerState{
		Process:             cmd,
		KilledIntentionally: false,
	}
	current := pm.current
	pm.mu.Unlock()

	go func() {
		err := cmd.Wait()

		pm.mu.Lock()
		sameProcess := pm.current == current
		killed := pm.current != nil && pm.current.KilledIntentionally
		if sameProcess {
			pm.current = nil
		}
		pm.mu.Unlock()

		if sameProcess && !killed {
			if err != nil {
				log.Error("player exited with error", "player", displayName, "err", err)
			}
			if onExit != nil {
				onExit(video, url, err)
			}
		}
	}()

	return StartResult{Started: true}
}

func (pm *PlayerManager) startWithResolvedStream(kind, displayName, exe string, baseArgs []string, url, ytdlFormat string, video types.VideoItem, opts PlayOptions, onExit ExitHandler) StartResult {
	ctx, cancel := context.WithCancel(context.Background())

	state := &PlayerState{
		CancelResolve: cancel,
	}
	pm.mu.Lock()
	pm.current = state
	pm.mu.Unlock()

	streamURLs, errMsg, cancelled := resolveStreamURLs(ctx, url, ytdlFormat, opts)
	cancel()

	pm.mu.Lock()
	killed := pm.current != state || state.KilledIntentionally
	if pm.current == state {
		state.CancelResolve = nil
		if cancelled || errMsg != "" {
			pm.current = nil
		}
	}
	pm.mu.Unlock()

	if killed || cancelled {
		return StartResult{}
	}

	if errMsg != "" {
		return StartResult{ErrMsg: errMsg}
	}

	if len(streamURLs) > 1 && !supportsSplitAudio(kind) {
		ctx2, cancel2 := context.WithCancel(context.Background())
		pm.mu.Lock()
		if pm.current == state {
			state.CancelResolve = cancel2
		}
		pm.mu.Unlock()

		fallbackFmt := muxedFallbackFormat(opts.FormatHeight)
		muxedURLs, muxErr, muxCancelled := resolveStreamURLs(ctx2, url, fallbackFmt, opts)
		cancel2()

		pm.mu.Lock()
		killed = pm.current != state || state.KilledIntentionally
		if pm.current == state {
			state.CancelResolve = nil
			if muxCancelled {
				pm.current = nil
			}
		}
		pm.mu.Unlock()

		if killed || muxCancelled {
			return StartResult{}
		}

		if muxErr == "" && len(muxedURLs) > 0 {
			streamURLs = muxedURLs[:1]
		} else {
			streamURLs = streamURLs[:1]
		}
	}

	var args []string
	switch len(streamURLs) {
	case 0:
		args = buildSimpleURLArgs(baseArgs, url)
	case 1:
		var extra []string
		if kind == "vlc" && video.Title() != "" {
			extra = append(extra, "--meta-title="+video.Title())
		}
		args = buildSimpleURLArgs(baseArgs, streamURLs[0], extra...)
	default:
		args = buildSplitStreamArgs(kind, baseArgs, streamURLs[0], streamURLs[1], video.Title())
	}

	return pm.startSingleProcess(exe, args, displayName, url, video, onExit)
}

func supportsSplitAudio(kind string) bool {
	switch kind {
	case "vlc", "mplayer", "mpc-hc", "mpc-be":
		return true
	default:
		return false
	}
}

func buildSplitStreamArgs(kind string, baseArgs []string, videoURL, audioURL, title string) []string {
	var extra []string
	switch kind {
	case "vlc":
		extra = append(extra, "--input-slave="+audioURL)
		if title != "" {
			extra = append(extra, "--meta-title="+title)
		}
	case "mplayer":
		extra = append(extra, "-audiofile", audioURL)
	case "mpc-hc", "mpc-be":
		extra = append(extra, videoURL, "/dub", audioURL)
		args := make([]string, 0, len(baseArgs)+len(extra))
		args = append(args, baseArgs...)
		args = append(args, extra...)
		return args
	}

	return buildSimpleURLArgs(baseArgs, videoURL, extra...)
}

func muxedFallbackFormat(height int) string {
	if height > 0 {
		return fmt.Sprintf("b[height<=%d]/b", height)
	}
	return "b"
}

func ytdlpExecutable(opts PlayOptions) string {
	if opts.Config != nil && strings.TrimSpace(opts.Config.YTDLPPath) != "" {
		return strings.TrimSpace(opts.Config.YTDLPPath)
	}
	return "yt-dlp"
}

func effectiveConfig(opts PlayOptions) *config.Config {
	if opts.Config != nil {
		return opts.Config
	}
	return &config.Config{}
}

func resolveStreamURLs(ctx context.Context, url, ytdlFormat string, opts PlayOptions) ([]string, string, bool) {
	cfg := effectiveConfig(opts)
	args := []string{"--no-playlist", "-g"}
	if ytdlFormat != "" {
		args = append(args, "-f", ytdlFormat)
	}
	args = ytdlp.AppendCookieArgs(args, cfg, opts.CookiesFromBrowser, opts.Cookies)
	args = ytdlp.AppendJSRuntimeArgs(args, cfg)
	args = append(args, url)

	cmd := exec.CommandContext(ctx, ytdlpExecutable(opts), args...)
	ytdlp.ConfigureProcessGroup(cmd)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil || errors.Is(err, context.Canceled) {
			return nil, "", true
		}

		stderrLines := strings.Split(stderr.String(), "\n")
		if msg := ytdlp.FriendlyYTDLError(stderrLines, url, err); msg != "" {
			return nil, msg, false
		}
		return nil, fmt.Sprintf("Failed to resolve stream URL: %v", err), false
	}

	var urls []string
	for _, line := range strings.Split(stdout.String(), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			urls = append(urls, trimmed)
		}
	}

	if len(urls) == 0 {
		return nil, "No playable stream URLs found", false
	}

	return urls, "", false
}

func (pm *PlayerManager) startWithFFplay(url string, ytdlFormat string, ffplayExe string, baseArgs []string, video types.VideoItem, opts PlayOptions, onExit ExitHandler) StartResult {
	var ytdlpStderr bytes.Buffer
	cfg := effectiveConfig(opts)

	effectiveFormat := ytdlFormat
	if strings.Contains(effectiveFormat, "+") {
		effectiveFormat = muxedFallbackFormat(opts.FormatHeight)
	}

	args := []string{"-o", "-", "--no-part", "--quiet"}
	if effectiveFormat != "" {
		args = append(args, "-f", effectiveFormat)
	}
	args = ytdlp.AppendCookieArgs(args, cfg, opts.CookiesFromBrowser, opts.Cookies)
	args = ytdlp.AppendJSRuntimeArgs(args, cfg)
	args = append(args, url)

	ytdlpCmd := exec.Command(ytdlpExecutable(opts), args...)
	ytdlp.ConfigureProcessGroup(ytdlpCmd)
	ytdlpCmd.Stderr = &ytdlpStderr

	stdoutR, stdoutW, err := os.Pipe()
	if err != nil {
		log.Error("failed to create yt-dlp stdout pipe", "err", err)
		return StartResult{ErrMsg: fmt.Sprintf("Failed to set up stream: %v", err)}
	}

	ffplayArgs := make([]string, 0, len(baseArgs)+5)
	ffplayArgs = append(ffplayArgs, baseArgs...)
	ffplayArgs = append(ffplayArgs, "-autoexit", "-loglevel", "warning", "-i", "pipe:0")

	ffplayCmd := exec.Command(ffplayExe, ffplayArgs...)
	ytdlp.ConfigureProcessGroup(ffplayCmd)
	ytdlpCmd.Stdout = stdoutW
	ffplayCmd.Stdin = stdoutR

	if err := ytdlpCmd.Start(); err != nil {
		log.Error("failed to start yt-dlp", "err", err)
		_ = stdoutR.Close()
		_ = stdoutW.Close()
		return StartResult{ErrMsg: fmt.Sprintf("Failed to start yt-dlp: %v", err)}
	}

	if err := ffplayCmd.Start(); err != nil {
		log.Error("failed to play video with ffplay", "err", err)
		_ = ytdlpCmd.Process.Kill()
		go func() {
			_ = ytdlpCmd.Wait()
		}()
		_ = stdoutR.Close()
		_ = stdoutW.Close()
		return StartResult{ErrMsg: fmt.Sprintf("Failed to play video with ffplay: %v", err)}
	}

	_ = stdoutR.Close()
	_ = stdoutW.Close()

	pm.mu.Lock()
	pm.current = &PlayerState{
		Process:             ffplayCmd,
		YTDLPProcess:        ytdlpCmd,
		KilledIntentionally: false,
	}
	current := pm.current
	pm.mu.Unlock()

	go func() {
		if err := ytdlpCmd.Wait(); err != nil && ytdlpStderr.Len() > 0 {
			log.Error("yt-dlp exited with error", "err", err, "stderr", ytdlpStderr.String())
		}
	}()

	go func() {
		err := ffplayCmd.Wait()

		pm.mu.Lock()
		sameProcess := pm.current == current
		killed := pm.current != nil && pm.current.KilledIntentionally
		if sameProcess {
			pm.current = nil
		}
		pm.mu.Unlock()

		if sameProcess && ytdlpCmd.Process != nil {
			_ = ytdlpCmd.Process.Kill()
		}

		if sameProcess && !killed {
			if err != nil {
				log.Error("ffplay exited with error", "err", err)
			}
			if onExit != nil {
				onExit(video, url, err)
			}
		}
	}()

	return StartResult{Started: true}
}
