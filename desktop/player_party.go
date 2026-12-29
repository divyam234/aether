package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/divyam234/aether/gen/oas"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type playerRoom struct {
	Code         string    `json:"code"`
	Media        string    `json:"mediaItemId"`
	Episode      string    `json:"episodeId"`
	Playing      bool      `json:"isPlaying"`
	Position     float64   `json:"positionSeconds"`
	Rate         float64   `json:"playbackRate"`
	Updated      time.Time `json:"updatedAt"`
	Participants []string  `json:"participants"`
	observed     time.Time
}

func (r playerRoom) target() float64 {
	// The server already projects the position from UpdatedAt to snapshot
	// time, including on join and GET. Only add time since observation.
	if r.Playing && !r.observed.IsZero() {
		return r.Position + max(0, time.Since(r.observed).Seconds())*r.Rate
	}
	return r.Position
}

func playerRoomFromAPI(state *oas.WatchPartyState) playerRoom {
	return playerRoom{
		Code: state.Code, Media: playerID(state.MediaItemId), Episode: playerOptID(state.EpisodeId),
		Playing: state.IsPlaying, Position: state.PositionSeconds, Rate: state.PlaybackRate,
		Updated: state.UpdatedAt, Participants: state.Participants, observed: time.Now(),
	}
}

type playerPartyConn struct {
	code     string
	ctx      context.Context
	stop     context.CancelFunc
	outgoing chan oas.UpdateWatchPartyStateRequest
}

func (p *desktopPlayer) partyView() {
	ui.Column().Style(s.Gap(8), s.Padding(10), s.Background(surface)).Children(func() {
		ui.Show(func() bool { return p.party.Get().Code == "" }, func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ui.Button("Create party").OnClick(func() { p.enterParty("") })
				ui.TextInput(p.partyCode).Placeholder("Room code").OnSubmit(p.joinTypedParty).Style(s.Width(124))
				ui.Button("Join").OnClick(p.joinTypedParty)
			})
		}, func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ui.Text(func() string { return "Room code: " + p.party.Get().Code }).Style(s.TextColor(ink))
				ui.Button("Copy code").OnClick(func() { mygo.Clipboard.WriteText(p.party.Peek().Code) })
				ui.Button("Leave party").OnClick(p.leaveParty)
			})
			ui.Text(func() string { return strings.Join(p.party.Get().Participants, ", ") }).Style(s.TextColor(muted))
		})
		ui.Text(func() string {
			if p.partyBusy.Get() {
				return "Contacting server…"
			}
			return p.partyStatus.Get()
		}).Style(s.TextColor(muted))
	})
}

func (p *desktopPlayer) joinTypedParty() {
	code := strings.ToUpper(strings.TrimSpace(p.partyCode.Peek()))
	if code != "" {
		p.enterParty(code)
	}
}

func (p *desktopPlayer) enterParty(code string) {
	if p.closed || p.partyBusy.Peek() || p.partyConn != nil {
		return
	}
	if p.resolvedMedia == "" {
		p.partyStatus.Set("Wait for this title to load before starting a watch party.")
		return
	}
	p.partyBusy.Set(true)
	p.partyStatus.Set("")
	media, episode := p.resolvedMedia, p.episode
	go func() {
		var state *oas.WatchPartyState
		var err error
		redirect := false
		if code == "" {
			var id oas.UUID
			id, err = playerIDFromMedia(media)
			if err == nil {
				state, err = expect[*oas.WatchPartyState](p.a.client.CreateWatchParty(p.ctx, &oas.CreateWatchPartyRequest{MediaItemId: id, EpisodeId: playerEpisodeID(episode)}))
			}
		} else {
			state, err = expect[*oas.WatchPartyState](p.a.client.GetWatchParty(p.ctx, oas.GetWatchPartyParams{Code: code}))
			if err == nil {
				redirect = playerID(state.MediaItemId) != media || playerOptID(state.EpisodeId) != episode
				if !redirect {
					state, err = expect[*oas.WatchPartyState](p.a.client.JoinWatchParty(p.ctx, oas.JoinWatchPartyParams{Code: code}))
				}
			}
		}
		var room playerRoom
		if err == nil {
			room = playerRoomFromAPI(state)
		}
		mygo.RunOnMain(func() {
			if p.closed {
				if err == nil && !redirect && room.Code != "" {
					go p.leaveRoom(room.Code)
				}
				return
			}
			p.partyBusy.Set(false)
			if err != nil {
				p.partyStatus.Set(err.Error())
				return
			}
			if redirect {
				q := url.Values{"party": {room.Code}}
				if room.Episode != "" {
					q.Set("episode", room.Episode)
				}
				p.a.router.Push("/player/" + url.PathEscape(room.Media) + "?" + q.Encode())
				return
			}
			ctx, stop := context.WithCancel(p.ctx)
			conn := &playerPartyConn{code: room.Code, ctx: ctx, stop: stop, outgoing: make(chan oas.UpdateWatchPartyStateRequest, 1)}
			p.partyConn = conn
			p.party.Set(room)
			p.partyStatus.Set("Connecting to watch party…")
			go p.watchParty(conn, code == "")
			go p.writeParty(conn)
			if code == "" {
				if v := p.now.Peek(); v != nil {
					pos := v.Position().Seconds()
					if p.pending {
						pos = p.desiredPosition
					}
					room.Position, room.Playing, room.Rate = pos, p.playing(v), p.rate()
					p.party.Set(room)
					p.sendPartyState(pos, room.Playing)
				}
			} else {
				p.applyParty(room, true)
			}
		})
	}()
}

func (p *desktopPlayer) leaveParty() {
	conn := p.partyConn
	if conn == nil || p.partyBusy.Peek() {
		return
	}
	p.partyBusy.Set(true)
	go func() {
		err := p.leaveRoom(conn.code)
		mygo.RunOnMain(func() {
			if p.closed || p.partyConn != conn {
				return
			}
			p.partyBusy.Set(false)
			if err != nil {
				p.partyStatus.Set(err.Error())
				return
			}
			p.disconnectParty(conn, "")
		})
	}()
}

func (p *desktopPlayer) leaveRoom(code string) error {
	if _, g := p.a.credentials(); g != p.generation {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	result, err := p.a.client.LeaveWatchParty(ctx, oas.LeaveWatchPartyParams{Code: code})
	if _, ok := result.(*oas.LeaveWatchPartyNotFound); ok {
		return nil
	}
	_, err = expect[*oas.LeaveWatchPartyNoContent](result, err)
	return err
}

func (p *desktopPlayer) disconnectParty(conn *playerPartyConn, message string) {
	if p.closed || p.partyConn != conn {
		return
	}
	conn.stop()
	p.partyConn = nil
	p.party.Set(playerRoom{})
	p.partyBusy.Set(false)
	p.partyStatus.Set(message)
}

func (p *desktopPlayer) sendPartyState(pos float64, playing bool) {
	if conn := p.partyConn; conn != nil {
		p.partyLastCommand = time.Now()
		select {
		case <-conn.outgoing:
		default:
		}
		conn.outgoing <- oas.UpdateWatchPartyStateRequest{IsPlaying: playing, PositionSeconds: pos, PlaybackRate: oas.NewOptFloat64(p.rate())}
	}
}

func (p *desktopPlayer) writeParty(conn *playerPartyConn) {
	for {
		select {
		case <-conn.ctx.Done():
			return
		case body := <-conn.outgoing:
			if _, g := p.a.credentials(); g != p.generation {
				return
			}
			result, err := p.a.client.UpdateWatchPartyState(conn.ctx, &body, oas.UpdateWatchPartyStateParams{Code: conn.code})
			state, err := expect[*oas.WatchPartyState](result, err)
			mygo.RunOnMain(func() {
				if p.closed || p.partyConn != conn {
					return
				}
				switch result.(type) {
				case *oas.UpdateWatchPartyStateNotFound, *oas.UpdateWatchPartyStateForbidden:
					p.disconnectParty(conn, "Watch party is no longer available.")
				default:
					if err != nil {
						p.partyStatus.Set("Could not sync controls: " + err.Error())
						return
					}
					// Accept the authoritative acknowledgement, but don't echo a seek
					// or play/pause back to the server.
					room := playerRoomFromAPI(state)
					if !room.Updated.Before(p.party.Peek().Updated) {
						p.party.Set(room)
					}
				}
			})
		}
	}
}

func (p *desktopPlayer) applyParty(room playerRoom, force bool) {
	v := p.now.Peek()
	if v == nil || p.pending {
		if room.Rate > 0 {
			p.speed.Set(strconv.FormatFloat(room.Rate, 'f', -1, 64))
		}
		p.desiredPosition, p.desiredPlaying = room.target(), room.Playing
		return
	}
	if room.Rate > 0 && v.Rate() != room.Rate {
		v.SetRate(room.Rate)
		p.speed.Set(strconv.FormatFloat(room.Rate, 'f', -1, 64))
	}
	target := p.seekDuration(v, room.target())
	atEnd := v.Ended() && p.duration(v) > 0 && target.Seconds() >= p.duration(v)
	if !atEnd && (force || math.Abs(v.Position().Seconds()-target.Seconds()) > 1.5) {
		v.Seek(target)
	}
	if room.Playing && !v.Playing() && !atEnd {
		v.Play()
	}
	if !room.Playing && v.Playing() {
		v.Pause()
		p.saveProgress(v, false)
	}
}

var errPlayerPartyClosed = errors.New("watch party closed")

func (p *desktopPlayer) watchParty(conn *playerPartyConn, skipSnapshot bool) {
	for conn.ctx.Err() == nil {
		err := p.partySSE(conn, skipSnapshot)
		if conn.ctx.Err() != nil || errors.Is(err, context.Canceled) {
			return
		}
		if errors.Is(err, errPlayerPartyClosed) {
			mygo.RunOnMain(func() { p.disconnectParty(conn, "Watch party closed.") })
			return
		}
		skipSnapshot = false
		mygo.RunOnMain(func() {
			if !p.closed && p.partyConn == conn {
				p.partyStatus.Set("Reconnecting to watch party…")
			}
		})
		timer := time.NewTimer(2 * time.Second)
		select {
		case <-conn.ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (p *desktopPlayer) partySSE(conn *playerPartyConn, skipSnapshot bool) error {
	auth, g := p.a.credentials()
	if g != p.generation {
		return context.Canceled
	}
	events := p.a.base.ResolveReference(&url.URL{Path: "/stream/events"})
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 15 * time.Second
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, CheckRedirect: func(req *http.Request, prior []*http.Request) error {
		if len(prior) >= 10 || !playerSameOrigin(events, req.URL) {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	connect := func(token string) (*http.Response, error) {
		req, err := http.NewRequestWithContext(conn.ctx, http.MethodGet, events.String(), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept", "text/event-stream")
		return client.Do(req)
	}
	response, err := connect(auth.AccessToken)
	if err != nil {
		return err
	}
	if response.StatusCode == http.StatusUnauthorized {
		response.Body.Close()
		token, err := p.a.refreshToken(conn.ctx, auth, g)
		if err != nil {
			return err
		}
		response, err = connect(token)
		if err != nil {
			return err
		}
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("watch party events: HTTP %d", response.StatusCode)
	}
	if !skipSnapshot {
		result, err := p.a.client.GetWatchParty(conn.ctx, oas.GetWatchPartyParams{Code: conn.code})
		if _, ok := result.(*oas.GetWatchPartyNotFound); ok {
			return errPlayerPartyClosed
		}
		snapshot, err := expect[*oas.WatchPartyState](result, err)
		if err != nil {
			return err
		}
		p.onPartyEvent(conn, "watch_party.state", playerRoomFromAPI(snapshot))
	}
	mygo.RunOnMain(func() {
		if !p.closed && p.partyConn == conn {
			p.partyStatus.Set("Party connected")
		}
	})
	return scanPlayerSSE(response.Body, func(event string, room playerRoom) { p.onPartyEvent(conn, event, room) })
}

func (p *desktopPlayer) onPartyEvent(conn *playerPartyConn, event string, room playerRoom) {
	if room.Code != conn.code {
		return
	}
	mygo.RunOnMain(func() {
		if p.closed || p.partyConn != conn {
			return
		}
		if event == "watch_party.closed" {
			p.disconnectParty(conn, "Watch party closed.")
			return
		}
		if room.Updated.Before(p.party.Peek().Updated) {
			return
		}
		p.party.Set(room)
		if time.Since(p.partyLastCommand) > 500*time.Millisecond {
			p.applyParty(room, false)
		}
	})
}

func scanPlayerSSE(body io.Reader, deliver func(string, playerRoom)) error {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	var event string
	var data strings.Builder
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			if strings.HasPrefix(event, "watch_party.") && data.Len() > 0 {
				// The hub wraps room state in a typed event envelope.
				var item struct {
					Payload playerRoom `json:"payload"`
				}
				if json.Unmarshal([]byte(data.String()), &item) == nil {
					item.Payload.observed = time.Now()
					deliver(event, item.Payload)
				}
			}
			event = ""
			data.Reset()
			continue
		}
		field, value, _ := strings.Cut(line, ":")
		value = strings.TrimPrefix(value, " ")
		switch field {
		case "event":
			event = value
		case "data":
			if data.Len() > 0 {
				data.WriteByte('\n')
			}
			data.WriteString(value)
		}
	}
	return scanner.Err()
}
