package main

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/divyam234/aether/gen/oas"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/google/uuid"
)

// Native decoding doesn't accept arbitrary HTTP headers. Aether explicitly
// accepts a query token on /stream and propagates it to its HLS manifests.
func playerStreamURL(base *url.URL, raw, token string) (string, error) {
	if raw == "" {
		return "", fmt.Errorf("empty stream URL")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	u = base.ResolveReference(u)
	if (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil {
		return "", fmt.Errorf("invalid stream URL")
	}
	if token != "" && playerSameOrigin(base, u) && strings.HasPrefix(u.Path, "/stream/") {
		q := u.Query()
		q.Set("token", token)
		u.RawQuery = q.Encode()
	}
	return u.String(), nil
}

func playerSameOrigin(base, u *url.URL) bool {
	return strings.EqualFold(u.Scheme, base.Scheme) && strings.EqualFold(u.Host, base.Host)
}

// A native player may issue new range/segment requests after a long film
// or an extended pause. When it fails, distinguish expired credentials
// from codec errors before reopening at the last known playback position.
func (p *desktopPlayer) recoverStreamAuth(v *ui.VideoPlayer) {
	raw := p.stream(p.source.Peek()).URL
	safe, err := playerStreamURL(p.a.base, raw, "")
	if err != nil {
		return
	}
	u, _ := url.Parse(safe)
	if !playerSameOrigin(p.a.base, u) || !strings.HasPrefix(u.Path, "/stream/") {
		return
	}
	used := p.streamToken
	go func() {
		auth, generation := p.a.credentials()
		if generation != p.generation || auth.AccessToken == "" {
			return
		}
		if auth.AccessToken == used {
			ctx, cancel := context.WithTimeout(p.ctx, 8*time.Second)
			defer cancel()
			req, err := http.NewRequestWithContext(ctx, http.MethodHead, safe, nil)
			if err != nil {
				return
			}
			req.Header.Set("Authorization", "Bearer "+auth.AccessToken)
			client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
			res, err := client.Do(req)
			if err != nil {
				return
			}
			res.Body.Close()
			if res.StatusCode != http.StatusUnauthorized {
				return
			}
			token, err := p.a.refreshToken(ctx, auth, generation)
			if err != nil || token == used {
				return
			}
		}
		mygo.RunOnMain(func() {
			if !p.closed && p.now.Peek() == v {
				p.loadStream(p.source.Peek(), false)
			}
		})
	}()
}

func playerEpisodeID(raw string) oas.OptUUID {
	if id, err := uuid.Parse(raw); err == nil {
		return oas.NewOptUUID(oas.UUID(id))
	}
	return oas.OptUUID{}
}

func playerID(id oas.UUID) string { return uuid.UUID(id).String() }

func playerOptID(id oas.OptUUID) string {
	if id.Set {
		return playerID(id.Value)
	}
	return ""
}

func playerIDFromMedia(raw string) (oas.UUID, error) {
	id, err := uuid.Parse(raw)
	return oas.UUID(id), err
}

type playerStream struct{ ID, Provider, Title, URL, Mode string }

type playerConfigResult struct {
	media, episode, title string
	next                  *oas.Episode
	streams               []playerStream
	files                 []oas.MediaFile
	segments              []oas.MediaSegment
	preferences           oas.ProfilePreferences
	runtime, resume       float64
}

func (a *app) playerConfig(ctx context.Context, media, episode string, auth session) (playerConfigResult, error) {
	detail, err := expect[*oas.MediaDetail](a.client.GetMediaDetail(ctx, oas.GetMediaDetailParams{MediaId: media}))
	var out playerConfigResult
	if err != nil {
		return out, err
	}
	if episode != "" && !playerEpisodeID(episode).Set {
		return out, fmt.Errorf("invalid episode identifier")
	}
	out.files, out.runtime, out.title = detail.Files, float64(detail.Item.RuntimeSeconds.Value), detail.Item.Title
	progress := detail.Progress
	if string(detail.Item.Kind) == "series" || episode != "" {
		if episode == "" && progress.Set {
			episode = playerOptID(progress.Value.EpisodeId)
		}
		progress = oas.OptPlaybackProgress{}
		var chosen, first *oas.Episode
		for _, season := range detail.Seasons {
			for i := range season.Episodes {
				ep := &season.Episodes[i]
				if first == nil {
					first = ep
				}
				if chosen != nil && out.next == nil && ep.SeasonNumber > 0 {
					out.next = ep
				}
				if playerID(ep.ID) == episode || (episode == "" && first == ep) {
					chosen = ep
				}
			}
		}
		if chosen != nil {
			episode, progress, out.files, out.runtime = playerID(chosen.ID), chosen.Progress, chosen.Files, float64(chosen.RuntimeSeconds.Value)
		}
	}
	out.episode = episode
	for _, seg := range detail.Segments {
		if playerOptID(seg.EpisodeId) == episode {
			out.segments = append(out.segments, seg)
		}
	}
	if progress.Set {
		if !progress.Value.Completed {
			out.resume = progress.Value.PositionSeconds
		}
		if out.runtime <= 0 {
			out.runtime = progress.Value.DurationSeconds
		}
	}
	resolved, err := expect[*oas.StreamListResponse](a.client.ResolveMediaStreams(ctx, oas.ResolveMediaStreamsParams{MediaId: media, EpisodeId: playerEpisodeID(episode)}))
	if err != nil {
		return out, err
	}
	out.media = playerID(resolved.MediaItemId)
	out.preferences = oas.ProfilePreferences{AutoSkipIntro: true, AutoPlayNext: true}
	if profiles, err := expect[*oas.ProfileListResponse](a.client.ListProfiles(ctx)); err == nil && auth.ActiveProfile.Set {
		for _, profile := range profiles.Items {
			if profile.ID == auth.ActiveProfile.Value.ID && profile.Preferences.Set {
				out.preferences = profile.Preferences.Value
				break
			}
		}
	}
	for _, st := range resolved.Streams {
		if out.preferences.DirectPlayOnly && string(st.PlaybackMode) != "direct_play" {
			continue
		}
		if out.preferences.MaxBitrate.Set && st.Bitrate.Set && st.Bitrate.Value > out.preferences.MaxBitrate.Value {
			continue
		}
		out.streams = append(out.streams, playerStream{st.ID, st.ProviderName, st.Title, st.URL, string(st.PlaybackMode)})
	}
	// Local resolver entries are direct streams; Aether also exposes the
	// same files as server-generated HLS when the native decoder needs it.
	if !out.preferences.DirectPlayOnly {
		for _, st := range resolved.Streams {
			if id, local := strings.CutPrefix(st.ID, "local:"); local && id != "" {
				out.streams = append(out.streams, playerStream{"hls:" + id, st.ProviderName, st.Title + " (HLS)", "/stream/hls/" + url.PathEscape(id) + "/master.m3u8", "hls"})
			}
		}
	}
	return out, nil
}

func (p *desktopPlayer) selectedFile() oas.MediaFile {
	id := p.source.Peek()
	if _, file, ok := strings.Cut(id, ":"); ok {
		for _, f := range p.files {
			if file == playerID(f.ID) {
				return f
			}
		}
	}
	return oas.MediaFile{}
}

type playerProgressWriter struct {
	jobs chan oas.UpdatePlaybackProgressRequest
}

func newPlayerProgressWriter(a *app, generation uint64, status *ui.Signal[string]) *playerProgressWriter {
	w := &playerProgressWriter{jobs: make(chan oas.UpdatePlaybackProgressRequest, 1)}
	go func() {
		for job := range w.jobs {
			if _, g := a.credentials(); g != generation {
				continue
			}
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			_, err := expect[*oas.PlaybackProgress](a.client.UpdatePlaybackProgress(ctx, &job))
			cancel()
			if err == nil {
				a.invalidate()
			}
			mygo.RunOnMain(func() {
				if err != nil {
					status.Set("Could not save playback progress")
				} else {
					status.Set("")
				}
			})
		}
	}()
	return w
}

func (w *playerProgressWriter) offer(update oas.UpdatePlaybackProgressRequest) {
	// Preserve request ordering, but coalesce queued heartbeats or pause/exit
	// writes while the server is responding to the in-flight write.
	select {
	case <-w.jobs:
	default:
	}
	w.jobs <- update
}

func (w *playerProgressWriter) close() { close(w.jobs) }
