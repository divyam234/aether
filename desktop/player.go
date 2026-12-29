package main

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/divyam234/aether/gen/oas"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
)

func (a *app) openPlayer(mediaID, episodeID, title string) {
	mygo.RunOnMain(func() {
		q := url.Values{"title": {title}}
		if episodeID != "" {
			q.Set("episode", episodeID)
		}
		a.router.Push("/player/" + url.PathEscape(mediaID) + "?" + q.Encode())
	})
}

func (a *app) playerRoute(r *ui.Route) bool {
	if !r.Match("/player/{media}") {
		return false
	}
	r.KeepAlive(false)
	r.HideTabs(true)
	title := r.Query("title")
	if title == "" {
		title = "Playback"
	}
	titleSignal := ui.NewSignal(title)
	r.Title(titleSignal)
	ctx, cancel := context.WithCancel(context.Background())
	p := &desktopPlayer{
		a: a, route: r, ctx: ctx, cancel: cancel, title: titleSignal, media: r.Param("media"), episode: r.Query("episode"),
		source: ui.NewSignal(""), problem: ui.NewSignal("Resolving streams…"), now: ui.NewSignal[*ui.VideoPlayer](nil),
		volume: ui.NewSignal(1.0), muted: ui.NewSignal(false), speed: ui.NewSignal("1"),
		subtitle: ui.NewSignal(""), subs: ui.NewSignalFunc([]oas.SubtitleTrack(nil), nil), cues: ui.NewSignalFunc([]playerCue(nil), nil), subtitleStatus: ui.NewSignal(""),
		party: ui.NewSignalFunc(playerRoom{}, nil), partyCode: ui.NewSignal(""), partyStatus: ui.NewSignal(""), partyBusy: ui.NewSignal(false), partyOpen: ui.NewSignal(false),
		progressStatus: ui.NewSignal(""),
	}
	p.session, p.generation = a.credentials()
	p.progress = newPlayerProgressWriter(a, p.generation, p.progressStatus)
	ui.OnCleanup(p.close)
	ui.Watch(r.Active, func(active, wasActive bool) {
		if !active && wasActive {
			p.close()
		}
	})
	p.view()
	p.resolve()
	go p.heartbeat()
	return true
}

type desktopPlayer struct {
	a                               *app
	route                           *ui.Route
	ctx                             context.Context
	cancel                          context.CancelFunc
	closed, resolving               bool
	media, episode, resolvedMedia   string
	title                           *ui.Signal[string]
	session                         session
	generation                      uint64
	streams                         []playerStream
	files                           []oas.MediaFile
	segments                        []oas.MediaSegment
	preferences                     oas.ProfilePreferences
	next                            *oas.Episode
	runtime, resume                 float64
	pending                         bool
	desiredPosition                 float64
	desiredPlaying                  bool
	lastPosition                    float64
	lastPlaying                     bool
	streamToken                     string
	source, problem                 *ui.Signal[string]
	now                             *ui.Signal[*ui.VideoPlayer]
	volume                          *ui.Signal[float64]
	muted                           *ui.Signal[bool]
	speed, subtitle, subtitleStatus *ui.Signal[string]
	subs                            *ui.Signal[[]oas.SubtitleTrack]
	cues                            *ui.Signal[[]playerCue]
	subtitleCancel                  context.CancelFunc
	subtitleChosen                  bool
	subtitleLoaded                  string
	progress                        *playerProgressWriter
	progressStatus                  *ui.Signal[string]
	fsWindow                        *mygo.Window
	party                           *ui.Signal[playerRoom]
	partyCode, partyStatus          *ui.Signal[string]
	partyBusy, partyOpen            *ui.Signal[bool]
	partyConn                       *playerPartyConn
	partyLastCommand                time.Time
}

func (p *desktopPlayer) resolve() {
	if p.resolving || p.closed {
		return
	}
	p.resolving = true
	p.problem.Set("Resolving streams…")
	episode := p.episode
	go func() {
		config, err := p.a.playerConfig(p.ctx, p.media, episode, p.session)
		mygo.RunOnMain(func() {
			if p.closed {
				return
			}
			p.resolving = false
			if err != nil {
				p.problem.Set("Could not load streams: " + err.Error())
				return
			}
			p.streams, p.files, p.resolvedMedia = config.streams, config.files, config.media
			p.runtime, p.resume = config.runtime, config.resume
			if p.route.Query("title") == "" && config.title != "" {
				p.title.Set(config.title)
			}
			p.episode, p.segments, p.preferences, p.next = config.episode, config.segments, config.preferences, config.next
			if len(config.streams) == 0 {
				p.problem.Set("No playable local or add-on streams are available for this title.")
				return
			}
			first := config.streams[0]
			for _, stream := range config.streams {
				if stream.Mode != "external" {
					first = stream
					break
				}
			}
			p.source.Set(first.ID)
			p.loadStream(first.ID, true)
			if code := p.route.Query("party"); code != "" {
				p.partyOpen.Set(true)
				p.enterParty(code)
			}
		})
		if err != nil {
			return
		}
		if config.episode != "" {
			// MediaDetail includes movie-level segments; episodes have their own
			// endpoint query keyed by the selected episode UUID.
			segments, err := expect[*oas.SegmentListResponse](p.a.client.ListMediaSegments(p.ctx, oas.ListMediaSegmentsParams{MediaId: p.media, EpisodeId: playerEpisodeID(config.episode)}))
			if err == nil {
				mygo.RunOnMain(func() {
					if !p.closed {
						p.segments = segments.Items
					}
				})
			}
		}
		subs, err := expect[*oas.MediaSubtitleListResponse](p.a.client.ListMediaSubtitles(p.ctx, oas.ListMediaSubtitlesParams{MediaId: p.media, EpisodeId: playerEpisodeID(config.episode)}))
		if err == nil {
			mygo.RunOnMain(func() {
				if !p.closed {
					p.subs.Set(subs.Items)
				}
			})
		}
	}()
}

func (p *desktopPlayer) stream(id string) playerStream {
	for _, stream := range p.streams {
		if stream.ID == id {
			return stream
		}
	}
	return playerStream{}
}

func (p *desktopPlayer) loadStream(id string, initial bool) {
	if p.closed {
		return
	}
	stream := p.stream(id)
	if stream.ID == "" {
		return
	}
	pos, playing := p.resume, true
	if old := p.now.Peek(); old != nil {
		pos, playing = old.Position().Seconds(), old.Playing()
		if old.Err() != nil {
			pos, playing = p.lastPosition, p.lastPlaying
		}
		if p.pending {
			pos, playing = p.desiredPosition, p.desiredPlaying
		}
		p.saveProgress(old, old.Ended())
		old.Close()
		p.now.Set(nil)
	} else if !initial {
		pos, playing = p.desiredPosition, p.desiredPlaying
	}
	p.desiredPosition, p.desiredPlaying = pos, playing
	p.lastPosition, p.lastPlaying = pos, playing
	if room := p.party.Peek(); room.Code != "" {
		p.desiredPosition, p.desiredPlaying = room.target(), room.Playing
	}
	p.subtitle.Set("")
	p.selectSubtitle("")
	p.subtitleChosen = false
	if stream.Mode == "external" {
		p.problem.Set("This source opens in your browser and does not support native playback or progress.")
		return
	}
	p.problem.Set("")
	auth, generation := p.a.credentials()
	if generation != p.generation {
		p.problem.Set("The active profile changed. Reopen playback to continue.")
		return
	}
	src, err := playerStreamURL(p.a.base, stream.URL, auth.AccessToken)
	if err == nil {
		var player *ui.VideoPlayer
		player, err = video.OpenURL(src)
		if err == nil {
			player.Pause()
			if text := playerEmbeddedText; text != nil {
				text.selectTrack(player.NativePlayer(), -1)
			}
			p.streamToken = auth.AccessToken
			player.SetVolume(p.volume.Peek()).SetMuted(p.muted.Peek())
			p.pending = true
			p.now.Set(player)
			return
		}
	}
	p.problem.Set("Could not open this stream with the system media player. Try another source.")
}

func (p *desktopPlayer) ready(v *ui.VideoPlayer) {
	if p.closed || p.now.Peek() != v || !p.pending {
		return
	}
	p.pending = false
	if room := p.party.Peek(); room.Code != "" {
		p.desiredPosition, p.desiredPlaying = room.target(), room.Playing
	}
	if p.desiredPosition > 0 {
		v.Seek(p.seekDuration(v, p.desiredPosition))
	}
	p.setRate(v)
	if p.desiredPlaying {
		v.Play()
	}
}

func (p *desktopPlayer) seekDuration(v *ui.VideoPlayer, pos float64) time.Duration {
	if n := p.duration(v); n > 0 {
		pos = min(n, pos)
	}
	return time.Duration(max(0, pos) * float64(time.Second))
}

func (p *desktopPlayer) duration(v *ui.VideoPlayer) float64 {
	if d := v.Duration().Seconds(); d > 0 {
		return d
	}
	return p.runtime
}

func (p *desktopPlayer) seek(v *ui.VideoPlayer, position float64) {
	to := p.seekDuration(v, position)
	if p.pending {
		p.desiredPosition = to.Seconds()
	} else {
		v.Seek(to)
	}
	p.sendPartyState(to.Seconds(), p.playing(v))
}

func (p *desktopPlayer) playing(v *ui.VideoPlayer) bool {
	if p.pending {
		return p.desiredPlaying
	}
	return v.Playing()
}

func (p *desktopPlayer) rate() float64 {
	rate, _ := strconv.ParseFloat(p.speed.Peek(), 64)
	if rate <= 0 {
		return 1
	}
	return rate
}

func (p *desktopPlayer) setRate(v *ui.VideoPlayer) {
	if rate := p.rate(); v.Rate() != rate {
		v.SetRate(rate)
	}
}

func (p *desktopPlayer) toggle(v *ui.VideoPlayer) {
	playing := !p.playing(v)
	position := v.Position().Seconds()
	if p.pending {
		p.desiredPlaying, position = playing, p.desiredPosition
	} else if playing {
		if v.Ended() {
			position = 0
		}
		v.Play()
	} else {
		v.Pause()
		p.saveProgress(v, false)
	}
	p.sendPartyState(position, playing)
}

func (p *desktopPlayer) saveProgress(v *ui.VideoPlayer, ended bool) {
	if p.pending || !v.Ready() || v.Err() != nil {
		return
	}
	dur := p.duration(v)
	if dur <= 0 {
		return
	}
	pos := min(max(0, v.Position().Seconds()), dur)
	if ended {
		pos = dur
	}
	if !ended && pos == 0 {
		return
	}
	p.resume = pos
	if ended {
		p.resume = 0
	}
	p.progress.offer(oas.UpdatePlaybackProgressRequest{MediaItemId: p.media, EpisodeId: playerEpisodeID(p.episode), PositionSeconds: pos, DurationSeconds: dur, Completed: oas.NewOptBool(ended || pos/dur > .92)})
}

func (p *desktopPlayer) heartbeat() {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	save := false
	for {
		select {
		case <-p.ctx.Done():
			return
		case <-t.C:
			save = !save
			mygo.RunOnMain(func() {
				v := p.now.Peek()
				if p.closed || v == nil {
					return
				}
				if room := p.party.Peek(); room.Code != "" && !v.Buffering() && time.Since(p.partyLastCommand) > time.Second {
					p.applyParty(room, false)
				}
				if save && v.Playing() {
					p.saveProgress(v, false)
				}
			})
		}
	}
}

func (p *desktopPlayer) close() {
	if p.closed {
		return
	}
	p.closed = true
	if v := p.now.Peek(); v != nil {
		p.saveProgress(v, v.Ended())
		v.Close()
	}
	if p.partyConn != nil {
		p.partyConn.stop()
		go p.leaveRoom(p.partyConn.code)
	}
	p.progress.close()
	p.cancel()
	if p.fsWindow != nil {
		p.fsWindow.SetFullScreen(false)
		p.fsWindow = nil
	}
}

func (p *desktopPlayer) back() {
	if p.a.router.CanGoBack() {
		p.a.router.Back()
	} else {
		p.a.router.Replace("/")
	}
}

func (p *desktopPlayer) toggleFullscreen() {
	if w := mygo.FocusedWindow(); w != nil {
		if w.IsFullScreen() {
			w.SetFullScreen(false)
			p.fsWindow = nil
		} else {
			w.SetFullScreen(true)
			p.fsWindow = w
		}
	}
}

func (p *desktopPlayer) view() {
	ui.Shortcut(0, ui.KeyK, func() {
		if v := p.now.Peek(); v != nil && !p.closed {
			p.toggle(v)
		}
	})
	ui.Shortcut(0, ui.KeyM, func() { p.muted.Set(!p.muted.Peek()) })
	ui.Shortcut(0, ui.KeyF, p.toggleFullscreen)
	ui.Shortcut(0, ui.KeyLeft, func() {
		if v := p.now.Peek(); v != nil && !p.closed {
			p.seek(v, v.Position().Seconds()-10)
		}
	})
	ui.Shortcut(0, ui.KeyRight, func() {
		if v := p.now.Peek(); v != nil && !p.closed {
			p.seek(v, v.Position().Seconds()+10)
		}
	})
	ui.Shortcut(0, ui.KeyEscape, func() {
		if w := mygo.FocusedWindow(); w != nil && w.IsFullScreen() {
			w.SetFullScreen(false)
			p.fsWindow = nil
		} else if p.partyOpen.Peek() {
			p.partyOpen.Set(false)
		} else {
			p.back()
		}
	})
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), s.Gap(10), s.Background(canvas)).Children(func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Button("Back").OnClick(p.back)
			ui.Text(p.title).Style(s.Grow(1), s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(ink))
			ui.Button("Watch Party").OnClick(func() { p.partyOpen.Set(!p.partyOpen.Peek()) })
		})
		ui.DynamicOn(p.now.Get, func(v *ui.VideoPlayer) {
			if v == nil {
				p.emptyView()
				return
			}
			p.videoView(v)
		})
		ui.Show(func() bool { return p.source.Get() != "" }, func() {
			options := make([]string, 0, len(p.streams))
			for _, stream := range p.streams {
				options = append(options, stream.ID)
			}
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ui.Text("Source").Style(s.TextColor(muted))
				ui.SelectNamed(p.source, options, func(id string) string { return p.stream(id).label() }).Style(s.MaxWidth(420))
				ui.Text(p.progressStatus).Style(s.TextColor(muted))
			})
		})
		ui.Watch(p.source.Get, func(id, old string) {
			if old != "" && id != old {
				p.loadStream(id, false)
			}
		})
		ui.Show(p.partyOpen.Get, p.partyView)
	})
}

func (p *desktopPlayer) emptyView() {
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Background(surface), s.Gap(10), s.Align(s.Center), s.Justify(s.Center), s.Padding(12)).Children(func() {
		ui.Text(p.problem).Style(s.TextColor(ink))
		ui.Show(func() bool { return p.stream(p.source.Get()).Mode == "external" }, func() {
			ui.Button("Open in browser").OnClick(func() {
				src, err := playerStreamURL(p.a.base, p.stream(p.source.Peek()).URL, "")
				if err == nil {
					err = mygo.Shell.OpenExternal(src)
				}
				if err != nil {
					p.problem.Set("Could not open the external source.")
				}
			})
		})
		ui.Show(func() bool { return p.source.Get() == "" && p.problem.Get() != "Resolving streams…" }, func() { ui.Button("Retry").OnClick(p.resolve) })
		ui.Show(func() bool { st := p.stream(p.source.Get()); return st.ID != "" && st.Mode != "external" }, func() { ui.Button("Retry source").OnClick(func() { p.loadStream(p.source.Peek(), false) }) })
	})
}

func (p *desktopPlayer) videoView(v *ui.VideoPlayer) {
	ui.Watch(v.Ready, func(ready, _ bool) {
		if ready {
			p.ready(v)
		}
	})
	ui.Watch(func() bool { return v.Err() != nil }, func(failed, _ bool) {
		if failed {
			p.recoverStreamAuth(v)
		}
	})
	if v.Ready() {
		p.ready(v)
	}
	ui.Watch(v.Ended, func(ended, _ bool) {
		if ended && !p.closed && p.now.Peek() == v {
			p.saveProgress(v, true)
			p.sendPartyState(p.duration(v), false)
			if p.preferences.AutoPlayNext && p.partyConn == nil {
				p.openNext()
			}
		}
	})
	ui.Watch(func() float64 { return v.Position().Seconds() }, func(pos, _ float64) {
		if p.pending || p.closed || v.Err() != nil {
			return
		}
		p.lastPosition, p.lastPlaying = pos, v.Playing()
		if !p.lastPlaying || p.partyConn != nil {
			return
		}
		if seg := p.activeSegment(pos); seg != nil {
			if p.preferences.AutoSkipIntro && string(seg.Kind) == "intro" || p.preferences.AutoSkipCredits && string(seg.Kind) == "credits" {
				p.seek(v, seg.EndSeconds)
			}
		}
	})
	ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Background(s.RGB(0, 0, 0)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Video(v).Fit(ui.Contain).Label(p.title.Peek()).Style(s.Width(s.Fill), s.Height(s.Fill))
		white := s.RGB(255, 255, 255)
		ui.Text(func() string {
			if v.Err() != nil {
				return "Native playback failed. Try another source or retry."
			}
			if !v.Ready() || v.Buffering() {
				return "Buffering…"
			}
			return ""
		}).Style(s.Position(s.Absolute), s.TextColor(white))
		cue := func() string { return playerCueAt(p.cues.Get(), v.Position()) }
		ui.Show(func() bool { return cue() != "" }, func() {
			ui.Text(cue).Style(s.Position(s.Absolute), s.Bottom(18), s.MaxWidth(s.Percent(90)), s.Padding(6), s.Background(func() s.Color { return s.RGBA(0, 0, 0, float32(p.a.subtitleBackdrop.Get()/100)) }), s.TextColor(white), s.FontSize(p.a.subtitleSize.Get))
		})
	})
	ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.DynamicOn(func() float64 { return p.duration(v) }, func(duration float64) {
			if duration <= 0 {
				return
			}
			seek := ui.NewSignal(v.Position().Seconds())
			// Only the slider writes new targets. Clock updates are marked before
			// updating the signal so a frame tick can't echo a seek to the party.
			fromClock := seek.Peek()
			ui.Watch(func() float64 { return v.Position().Seconds() }, func(pos, _ float64) { fromClock = pos; seek.Set(pos) })
			ui.Watch(seek.Get, func(pos, _ float64) {
				if pos != fromClock && !p.closed {
					p.seek(v, pos)
				}
			})
			ui.Slider(seek, 0, duration).Label("Position").Style(s.Grow(1))
		})
		ui.Text(func() string { return playerClock(v.Position().Seconds()) + " / " + playerClock(p.duration(v)) }).Style(s.TextColor(ink))
	})
	ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
		ui.Button("−10 s").OnClick(func() { p.seek(v, v.Position().Seconds()-10) })
		ui.Button(func() string {
			if v.IsPlaying() {
				return "Pause"
			}
			return "Play"
		}).OnClick(func() { p.toggle(v) })
		ui.Button("+10 s").OnClick(func() { p.seek(v, v.Position().Seconds()+10) })
		ui.Button(func() string {
			if p.muted.Get() {
				return "Unmute"
			}
			return "Mute"
		}).OnClick(func() { p.muted.Set(!p.muted.Peek()) })
		ui.Slider(p.volume, 0, 1).Label("Volume").Style(s.Width(100))
		ui.SelectNamed(p.speed, func() []string {
			choices := []string{"0.5", "0.75", "1", "1.25", "1.5", "1.75", "2"}
			value := p.speed.Get()
			for _, choice := range choices {
				if choice == value {
					return choices
				}
			}
			return append(choices, value)
		}, func(rate string) string { return rate + "×" })
		ui.Button("Fullscreen").OnClick(p.toggleFullscreen)
		ui.Show(func() bool { return v.Err() != nil }, func() { ui.Button("Retry source").OnClick(func() { p.loadStream(p.source.Peek(), false) }) })
	})
	ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
		p.audioView(v)
		p.subtitlesView(v)
		ui.Show(func() bool { return p.next != nil && p.party.Get().Code == "" }, func() { ui.Button("Next episode").OnClick(p.openNext) })
		ui.DynamicOn(func() string {
			if seg := p.activeSegment(v.Position().Seconds()); seg != nil {
				return string(seg.Kind)
			}
			return ""
		}, func(kind string) {
			if kind != "" {
				ui.Button("Skip " + kind).OnClick(func() {
					if seg := p.activeSegment(v.Position().Seconds()); seg != nil {
						p.seek(v, seg.EndSeconds)
					}
				})
			}
		})
	})
	ui.Watch(p.volume.Get, func(x, _ float64) { v.SetVolume(x) })
	ui.Watch(p.muted.Get, func(x, _ bool) { v.SetMuted(x) })
	ui.Watch(p.speed.Get, func(string, string) {
		before := v.Rate()
		if before == p.rate() {
			return
		}
		if p.pending {
			p.sendPartyState(p.desiredPosition, p.desiredPlaying)
			return
		}
		p.setRate(v)
		p.sendPartyState(v.Position().Seconds(), p.playing(v))
	})
}

func (p *desktopPlayer) activeSegment(position float64) *oas.MediaSegment {
	for i := range p.segments {
		seg := &p.segments[i]
		switch string(seg.Kind) {
		case "intro", "recap", "credits", "preview":
		default:
			continue
		}
		if position >= seg.StartSeconds && position < seg.EndSeconds {
			return seg
		}
	}
	return nil
}

func (p *desktopPlayer) openNext() {
	if p.next == nil || p.closed {
		return
	}
	q := url.Values{"title": {p.title.Peek()}, "episode": {playerID(p.next.ID)}}
	p.a.router.Replace("/player/" + url.PathEscape(p.media) + "?" + q.Encode())
}

func playerClock(seconds float64) string {
	if seconds < 0 || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
		seconds = 0
	}
	t := int(seconds)
	if t >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", t/3600, t/60%60, t%60)
	}
	return fmt.Sprintf("%d:%02d", t/60, t%60)
}

func (s playerStream) label() string {
	label := strings.Trim(strings.Join([]string{s.Provider, s.Title}, " · "), " ·")
	if s.Mode == "external" {
		label += " (external)"
	}
	return label
}
