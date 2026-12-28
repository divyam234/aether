package scanner

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseNFOAndDiscover(t *testing.T) {
	raw := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<movie>
  <title>Interstellar</title>
  <originaltitle>Interstellar</originaltitle>
  <tagline>Mankind was born on Earth. It was never meant to die here.</tagline>
  <plot>A team of explorers travel through a wormhole in space.</plot>
  <year>2014</year>
  <rating>8.7</rating>
  <mpaa>Rated PG-13</mpaa>
  <genre>Sci-Fi</genre>
  <genre>Adventure</genre>
  <studio>Paramount</studio>
  <uniqueid type="imdb" default="true">tt0816692</uniqueid>
  <uniqueid type="tmdb">157336</uniqueid>
  <director>Christopher Nolan</director>
  <credits>Jonathan Nolan</credits>
  <actor>
    <name>Matthew McConaughey</name>
    <role>Cooper</role>
    <order>0</order>
  </actor>
</movie>`

	meta, err := ParseNFO([]byte(raw))
	if err != nil {
		t.Fatalf("ParseNFO failed: %v", err)
	}
	if meta.Title != "Interstellar" || meta.Year != 2014 || meta.Rating != 8.7 {
		t.Fatalf("unexpected basic metadata: %+v", meta)
	}
	if meta.ContentRating != "PG-13" {
		t.Fatalf("ContentRating = %q, want PG-13", meta.ContentRating)
	}
	if len(meta.Genres) != 2 || meta.Genres[0] != "Sci-Fi" {
		t.Fatalf("unexpected genres: %+v", meta.Genres)
	}
	if len(meta.Studios) != 1 || meta.Studios[0] != "Paramount" {
		t.Fatalf("unexpected studios: %+v", meta.Studios)
	}
	if meta.ExternalIDs["imdb"] != "tt0816692" || meta.ExternalIDs["tmdb"] != "157336" {
		t.Fatalf("unexpected external IDs: %+v", meta.ExternalIDs)
	}
	if len(meta.Credits) != 3 {
		t.Fatalf("expected 3 credits (director, writer, actor), got %d: %+v", len(meta.Credits), meta.Credits)
	}

	dir := t.TempDir()
	mediaPath := filepath.Join(dir, "Interstellar.2014.mp4")
	if err := os.WriteFile(filepath.Join(dir, "Interstellar.2014.nfo"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	found, err := DiscoverAndParseNFO(mediaPath)
	if err != nil || found == nil || found.Title != "Interstellar" {
		t.Fatalf("DiscoverAndParseNFO failed: meta=%+v err=%v", found, err)
	}
}

func TestContentRatingRank(t *testing.T) {
	cases := map[string]int16{
		"G":           0,
		"PG":          10,
		"PG-13":       20,
		"Rated PG-13": 20,
		"US:TV-14":    20,
		"R":           40,
		"TV-MA":       40,
		"NC-17":       50,
	}
	for rating, want := range cases {
		if got := ContentRatingRank(rating); got != want {
			t.Errorf("ContentRatingRank(%q) = %d, want %d", rating, got, want)
		}
	}
}
