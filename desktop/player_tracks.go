package main

import (
	"context"
	"fmt"
	"html"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/divyam234/aether/gen/oas"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type playerCue struct {
	start, end time.Duration
	text       string
}
type playerTrackChoice struct{ key, label, lang string }

func playerTrackLabel(title, lang, codec string, ordinal int) string {
	var parts []string
	for _, part := range []string{title, lang, codec} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	if len(parts) == 0 {
		return fmt.Sprintf("Track %d", ordinal+1)
	}
	return strings.Join(parts, " · ")
}

func playerPreferred(choices []playerTrackChoice, lang string) string {
	if lang == "" {
		return ""
	}
	for _, choice := range choices {
		tag, _, _ := strings.Cut(strings.ToLower(choice.lang), "-")
		want, _, _ := strings.Cut(strings.ToLower(lang), "-")
		if tag == want {
			return choice.key
		}
	}
	return ""
}

func (p *desktopPlayer) audioView(v *ui.VideoPlayer) {
	ui.Show(v.Ready, func() {
		handle := v.NativePlayer()
		tracks, active := playerNativeAudio(handle)
		if len(tracks) == 0 {
			return
		}
		metadata := p.selectedFile().AudioTracks
		choices := make([]playerTrackChoice, 0, len(tracks))
		for i, t := range tracks {
			entry := playerTrackChoice{key: strconv.Itoa(t.index), label: t.label, lang: t.lang}
			if i < len(metadata) && p.stream(p.source.Peek()).Mode != "hls" {
				m := metadata[i]
				if entry.lang == "" {
					entry.lang = m.Language.Value
				}
				if m.Title.Set || m.Language.Set || m.Codec != "" {
					entry.label = playerTrackLabel(m.Title.Value, entry.lang, m.Codec, i)
				}
			}
			if entry.label == "" {
				entry.label = playerTrackLabel("", entry.lang, "", i)
			}
			choices = append(choices, entry)
		}
		initial := active
		if initial < 0 {
			initial = tracks[0].index
		}
		selected := ui.NewSignal(strconv.Itoa(initial))
		if preferred := playerPreferred(choices, p.preferences.PreferredAudioLang.Value); preferred != "" {
			selected.Set(preferred)
		}
		if len(choices) > 1 {
			ui.Text("Audio").Style(s.TextColor(muted))
			p.trackSelect(selected, choices)
		}
		ui.Watch(selected.Get, func(id, _ string) {
			if p.closed || p.now.Peek() != v {
				return
			}
			if ix, err := strconv.Atoi(id); err == nil && ix >= 0 && ix != active && playerSelectNativeAudio(handle, ix) {
				active = ix
			}
		})
	})
}

func (p *desktopPlayer) trackSelect(selected *ui.Signal[string], choices []playerTrackChoice) {
	keys := make([]string, 0, len(choices))
	names := make(map[string]string, len(choices))
	for _, choice := range choices {
		keys = append(keys, choice.key)
		names[choice.key] = choice.label
	}
	ui.SelectNamed(selected, keys, func(id string) string { return names[id] }).Style(s.MaxWidth(250))
}

func (p *desktopPlayer) subtitlesView(v *ui.VideoPlayer) {
	ui.Dynamic(func() {
		all := p.subs.Get()
		file := p.selectedFile()
		choices := []playerTrackChoice{{label: "Off"}}
		seen := make(map[string]bool)
		add := func(tracks []oas.SubtitleTrack, onlyRemote bool) {
			for _, track := range tracks {
				key := track.URL.Value
				if key == "" || seen[key] || onlyRemote && strings.HasPrefix(key, "/stream/subtitles/") {
					continue
				}
				seen[key] = true
				choices = append(choices, playerTrackChoice{key: key, label: playerTrackLabel(track.Title.Value, track.Language.Value, track.Codec, len(choices)-1), lang: track.Language.Value})
			}
		}
		add(file.SubtitleTracks, false)
		add(all, true)
		if text := playerEmbeddedText; text != nil && v.Ready() {
			tracks := text.tracks(v.NativePlayer())
			for i, track := range tracks {
				if track.label == "" {
					track.label = playerTrackLabel("Embedded", track.lang, "", i)
				}
				choices = append(choices, playerTrackChoice{key: "embedded:" + strconv.Itoa(track.index), label: track.label, lang: track.lang})
			}
		}
		if len(choices) < 2 {
			return
		}
		if !p.subtitleChosen && p.subtitle.Peek() == "" {
			if preferred := playerPreferred(choices, p.preferences.PreferredSubtitleLang.Value); preferred != "" {
				p.subtitle.Set(preferred)
			}
		}
		ui.Text("Subtitles").Style(s.TextColor(muted))
		p.trackSelect(p.subtitle, choices)
		ui.Text(p.subtitleStatus).Style(s.TextColor(muted))
	})
	ui.Watch(p.subtitle.Get, func(id, _ string) {
		if p.closed || p.now.Peek() != v {
			return
		}
		if id == "" && p.subtitleLoaded == "" {
			return
		}
		p.subtitleChosen = true
		p.selectSubtitle(id)
	})
}

func (p *desktopPlayer) selectSubtitle(id string) {
	if p.subtitleCancel != nil {
		p.subtitleCancel()
		p.subtitleCancel = nil
	}
	p.subtitleLoaded = id
	p.cues.Set(nil)
	p.subtitleStatus.Set("")
	if v, text := p.now.Peek(), playerEmbeddedText; v != nil && text != nil {
		if raw, ok := strings.CutPrefix(id, "embedded:"); ok {
			ix, err := strconv.Atoi(raw)
			if err != nil || !text.selectTrack(v.NativePlayer(), ix) {
				p.subtitleStatus.Set("Could not select embedded subtitles")
			}
			return
		}
		text.selectTrack(v.NativePlayer(), -1)
	}
	if id == "" {
		return
	}
	p.subtitleStatus.Set("Loading subtitles…")
	ctx, cancel := context.WithTimeout(p.ctx, 15*time.Second)
	p.subtitleCancel = cancel
	go func() {
		defer cancel()
		cues, err := p.readSubtitles(ctx, id)
		mygo.RunOnMain(func() {
			if p.closed || ctx.Err() == context.Canceled || p.subtitle.Peek() != id {
				return
			}
			if err != nil {
				p.subtitleStatus.Set("Could not load subtitles: " + err.Error())
				return
			}
			p.cues.Set(cues)
			p.subtitleStatus.Set("")
		})
	}()
}

func (p *desktopPlayer) readSubtitles(ctx context.Context, id string) ([]playerCue, error) {
	auth, g := p.a.credentials()
	if g != p.generation {
		return nil, context.Canceled
	}
	src, err := playerStreamURL(p.a.base, id, auth.AccessToken)
	if err != nil {
		return nil, fmt.Errorf("invalid URL")
	}
	client := &http.Client{CheckRedirect: func(next *http.Request, prior []*http.Request) error {
		if len(prior) >= 10 || next.URL.Scheme != "https" && next.URL.Scheme != "http" {
			return http.ErrUseLastResponse
		}
		if !playerSameOrigin(p.a.base, next.URL) {
			values := next.URL.Query()
			if values.Get("token") == auth.AccessToken {
				values.Del("token")
				next.URL.RawQuery = values.Encode()
			}
			next.Header.Del("Referer")
		}
		return nil
	}}
	fetch := func(src string) (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
		if err != nil {
			return nil, err
		}
		return client.Do(req)
	}
	res, err := fetch(src)
	if err != nil {
		return nil, fmt.Errorf("network request failed")
	}
	if res.StatusCode == http.StatusUnauthorized && playerSameOrigin(p.a.base, res.Request.URL) && strings.HasPrefix(res.Request.URL.Path, "/stream/") {
		res.Body.Close()
		token, err := p.a.refreshToken(ctx, auth, g)
		if err != nil {
			return nil, fmt.Errorf("subtitle authorization expired")
		}
		src, _ = playerStreamURL(p.a.base, id, token)
		auth.AccessToken = token
		res, err = fetch(src)
		if err != nil {
			return nil, fmt.Errorf("network request failed")
		}
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	const limit = 8 << 20
	raw, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("could not read response")
	}
	if len(raw) > limit {
		return nil, fmt.Errorf("subtitle file is too large")
	}
	cues := parsePlayerSubtitles(string(raw))
	if len(cues) == 0 {
		return nil, fmt.Errorf("no supported subtitle cues")
	}
	return cues, nil
}

var playerCueTags = regexp.MustCompile(`<[^>]*>|\{\\[^}]*\}`)
var playerCueBreak = regexp.MustCompile(`(?i)<br\s*/?>`)

func parsePlayerSubtitles(raw string) []playerCue {
	raw = strings.TrimPrefix(raw, "\ufeff")
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	cues := make([]playerCue, 0)
	add := func(start, end, text string) {
		a, aok := parsePlayerCueTime(start)
		b, bok := parsePlayerCueTime(end)
		text = playerCueBreak.ReplaceAllString(text, "\n")
		text = playerCueTags.ReplaceAllString(text, "")
		text = strings.TrimSpace(html.UnescapeString(text))
		if aok && bok && b > a && text != "" {
			cues = append(cues, playerCue{a, b, text})
		}
	}
	ass := false
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if strings.EqualFold(line, "[Events]") {
			ass = true
			continue
		}
		if ass && strings.HasPrefix(line, "[") {
			ass = false
		}
		if ass {
			if text, ok := strings.CutPrefix(line, "Dialogue:"); ok {
				fields := strings.SplitN(text, ",", 10)
				if len(fields) == 10 {
					add(fields[1], fields[2], strings.NewReplacer(`\N`, "\n", `\n`, "\n", `\h`, " ").Replace(fields[9]))
				}
			}
			continue
		}
		if strings.HasPrefix(line, "NOTE") || line == "STYLE" || line == "REGION" {
			for i+1 < len(lines) && strings.TrimSpace(lines[i+1]) != "" {
				i++
			}
			continue
		}
		start, right, ok := strings.Cut(line, "-->")
		if !ok {
			continue
		}
		end := strings.Fields(right)
		if len(end) == 0 {
			continue
		}
		j := i + 1
		for j < len(lines) && strings.TrimSpace(lines[j]) != "" {
			j++
		}
		add(start, end[0], strings.Join(lines[i+1:j], "\n"))
		i = j - 1
	}
	slices.SortStableFunc(cues, func(a, b playerCue) int {
		if a.start < b.start {
			return -1
		}
		if a.start > b.start {
			return 1
		}
		return 0
	})
	return cues
}

func parsePlayerCueTime(raw string) (time.Duration, bool) {
	parts := strings.Split(strings.TrimSpace(strings.ReplaceAll(raw, ",", ".")), ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, false
	}
	total := 0.0
	for i, part := range parts {
		n, err := strconv.ParseFloat(part, 64)
		if err != nil || !(n >= 0 && n < 360000) || i > 0 && n >= 60 {
			return 0, false
		}
		total = total*60 + n
	}
	return time.Duration(total * float64(time.Second)), true
}

func playerCueAt(cues []playerCue, position time.Duration) string {
	var text string
	for _, cue := range cues {
		if cue.start > position {
			break
		}
		if position >= cue.end {
			continue
		}
		if text == "" {
			text = cue.text
		} else {
			text += "\n" + cue.text
		}
	}
	return text
}

type playerNativeTrack struct {
	index       int
	label, lang string
}

// Only platforms whose native output composites embedded subtitles register
// this capability. Aether-extracted and provider-sidecar captions use the
// native MyGo text overlay on every platform.
type playerTextBackend struct {
	tracks      func(uintptr) []playerNativeTrack
	selectTrack func(uintptr, int) bool
}

var playerEmbeddedText *playerTextBackend
