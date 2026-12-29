package main

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestPlayerStreamAuthorization(t *testing.T) {
	base, _ := url.Parse("https://library.invalid")
	for _, tt := range []struct {
		name, raw string
		allowed   bool
	}{
		{"local manifest", "/stream/hls/example/master.m3u8?quality=1", true},
		{"local absolute", "https://library.invalid/stream/direct/example", true},
		{"different origin", "https://provider.invalid/stream/direct/example", false},
		{"different scheme", "http://library.invalid/stream/direct/example", false},
		{"different port", "https://library.invalid:8443/stream/direct/example", false},
		{"unrelated local route", "/api/v1/media/example", false},
		{"origin-relative provider", "//provider.invalid/stream/direct/example", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			raw, err := playerStreamURL(base, tt.raw, "a+b&c")
			if err != nil {
				t.Fatal(err)
			}
			resolved, err := url.Parse(raw)
			if err != nil {
				t.Fatal(err)
			}
			if got := resolved.Query().Get("token"); tt.allowed && got != "a+b&c" || !tt.allowed && got != "" {
				t.Fatalf("unexpected token in %s", raw)
			}
			if tt.name == "local manifest" && resolved.Query().Get("quality") != "1" {
				t.Fatalf("lost existing manifest parameters: %s", raw)
			}
		})
	}
}

func TestPlayerSubtitlesAfterSeek(t *testing.T) {
	vtt := "WEBVTT\r\n\r\nslide\r\n00:01.000 --> 00:04.000 align:center\r\n<i>One &amp; two</i>\r\n\r\n00:02.000 --> 00:03.000\r\nOverlap<br>next\r\n"
	for _, tt := range []struct {
		source string
		at     time.Duration
		want   string
	}{
		{vtt, 500 * time.Millisecond, ""},
		{vtt, 2500 * time.Millisecond, "One & two\nOverlap\nnext"},
		{vtt, 3 * time.Second, "One & two"},
		{vtt, 4 * time.Second, ""},
		{"1\n00:00:00,250 --> 00:00:02,000\nOpen\n", time.Second, "Open"},
		{"[Events]\nDialogue: 0,0:00:01.20,0:00:03.00,Default,,0,0,0,,{\\i1}One, two\\NThree\n", 2 * time.Second, "One, two\nThree"},
	} {
		if got := playerCueAt(parsePlayerSubtitles(tt.source), tt.at); got != tt.want {
			t.Errorf("at %s: got %q, want %q", tt.at, got, tt.want)
		}
	}
}

func TestPlayerSSEEnvelopeAndRoomClosure(t *testing.T) {
	stream := ": ping\n\nevent: server.telemetry\ndata: {\"payload\":{}}\n\n" +
		"event: watch_party.state\ndata: {\"payload\":{\"code\":\"A1B2\",\ndata: \"isPlaying\":true,\"positionSeconds\":24.5,\"playbackRate\":1.25}}\n\n" +
		"event: watch_party.closed\ndata: {\"payload\":{\"code\":\"A1B2\"}}\n\n"
	var seen []string
	err := scanPlayerSSE(strings.NewReader(stream), func(event string, room playerRoom) {
		seen = append(seen, event)
		if room.Code != "A1B2" {
			t.Errorf("unexpected watch party: %q", room.Code)
		}
		if event == "watch_party.state" && (!room.Playing || room.Position != 24.5 || room.Rate != 1.25) {
			t.Errorf("incorrect state: %+v", room)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(seen) != 2 || seen[0] != "watch_party.state" || seen[1] != "watch_party.closed" {
		t.Fatalf("unexpected watch party events: %v", seen)
	}
}
