package stream

import (
	"strings"
	"testing"
)

func TestConvertSRTToWebVTT(t *testing.T) {
	srt := "\xef\xbb\xbf1\r\n00:00:01,250 --> 00:00:04,500\r\nDo not go gentle into that good night.\r\n\r\n2\r\n00:00:05,000 --> 00:00:07,100\r\nRage against the dying of the light.\r\n"
	vtt := ConvertSRTToWebVTT(srt)

	if !strings.HasPrefix(vtt, "WEBVTT\n\n") {
		t.Fatalf("missing WEBVTT header: %q", vtt)
	}
	if strings.Contains(vtt, "\r") || strings.Contains(vtt, "\xef\xbb\xbf") {
		t.Fatalf("expected BOM and CR stripped: %q", vtt)
	}
	if !strings.Contains(vtt, "00:00:01.250 --> 00:00:04.500") {
		t.Fatalf("expected SRT timestamps converted to WebVTT dots: %q", vtt)
	}

	// Already WebVTT should pass through cleanly without double header.
	existing := "WEBVTT\n\n00:00:00.000 --> 00:00:02.000\nHello"
	if got := ConvertSRTToWebVTT(existing); strings.Count(got, "WEBVTT") != 1 {
		t.Fatalf("expected single WEBVTT header on passthrough, got %q", got)
	}
}
