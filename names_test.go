package main

import (
	"reflect"
	"strconv"
	"strings"
	"testing"
)

const (
	nirvanaUS = "5b11f4ce-a62d-471e-81fc-a69a8278c7da"
	nirvanaUK = "9282c8b4-ca0b-4c6b-b7e3-4f7762dfc4d6"
	metallica = "65f4f0c5-ef9e-490c-aee3-909e7ae6b2ab"
	puppetsRG = "3d00fb45-f8ab-3436-a8a1-b4bfc4d66913"
)

func artists(entries ...string) string {
	return `{"artists":[` + strings.Join(entries, ",") + `]}`
}

func artist(id, name string, score int) string {
	return `{"id":"` + id + `","name":"` + name + `","score":` + strconv.Itoa(score) + `}`
}

func TestArtistByNameSingleExactMatch(t *testing.T) {
	f := &fake{t: t, rules: []rule{
		{"musicbrainz.org/ws/2/artist", 200, artists(artist(strings.ToUpper(metallica), "Metallica", 100), artist(nirvanaUK, "Metallicats", 80))},
	}}
	got, err := Client{Get: f.get}.ArtistMBIDByName("  METALLICA ")
	if err != nil || got != metallica {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestArtistByNameNamesakesResolvedOnlyByUniqueWikidataItem(t *testing.T) {
	f := &fake{t: t, rules: []rule{
		{"musicbrainz.org/ws/2/artist", 200, artists(artist(nirvanaUS, "Nirvana", 100), artist(nirvanaUK, "Nirvana", 100))},
		{"P434%3D" + nirvanaUS + "%7CP434", 200, search("Q11649")},
		{"P434%3D" + nirvanaUS, 200, search("Q11649")},
	}}
	got, err := Client{Get: f.get}.ArtistMBIDByName("Nirvana")
	if err != nil || got != nirvanaUS {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestArtistByNameNamesakesBothOnWikidataIsAMiss(t *testing.T) {
	f := &fake{t: t, rules: []rule{
		{"musicbrainz.org/ws/2/artist", 200, artists(artist(nirvanaUS, "Nirvana", 100), artist(nirvanaUK, "Nirvana", 100))},
		{"haswbstatement", 200, search("Q11649", "Q1189")},
	}}
	if got, err := (Client{Get: f.get}).ArtistMBIDByName("Nirvana"); got != "" || err != nil {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestArtistByNameRequiresExactNameAndFullScore(t *testing.T) {
	for name, body := range map[string]string{
		"different name": artists(artist(metallica, "Metallica Tribute", 100)),
		"low score":      artists(artist(metallica, "Metallica", 95)),
		"various":        artists(artist(variousArtistsMBID, "Metallica", 100)),
		"none":           artists(),
	} {
		t.Run(name, func(t *testing.T) {
			f := &fake{t: t, rules: []rule{{"musicbrainz.org", 200, body}}}
			if got, err := (Client{Get: f.get}).ArtistMBIDByName("Metallica"); got != "" || err != nil {
				t.Fatalf("got %q, %v", got, err)
			}
		})
	}
}

func TestArtistByNameQuotesTheName(t *testing.T) {
	f := &fake{t: t, rules: []rule{{"musicbrainz.org", 200, artists()}}}
	_, _ = Client{Get: f.get}.ArtistMBIDByName(`AC/DC "x" \ OR artist:*`)
	if !strings.Contains(f.calls[0], "query=artist%3A%22AC%2FDC+%5C%22x%5C%22+%5C%5C+OR+artist%3A%2A%22") {
		t.Fatalf("query not quoted: %s", f.calls[0])
	}
}

func rgs(entries ...string) string {
	return `{"release-groups":[` + strings.Join(entries, ",") + `]}`
}

func rg(id, title, credited string) string {
	return `{"id":"` + id + `","title":"` + title + `","artist-credit":[{"name":"` + credited + `","artist":{"name":"` + credited + `"}}]}`
}

func TestAlbumByNameStripsEditionAndMatchesArtist(t *testing.T) {
	f := &fake{t: t, rules: []rule{
		{"musicbrainz.org/ws/2/release-group", 200, rgs(rg(puppetsRG, "Master of Puppets", "Metallica"), rg(nirvanaUK, "Master of Puppets", "Apocalyptica"))},
		{"P436%3D" + puppetsRG, 200, search("Q264989")},
		{"wbgetentities", 200, links("Q264989", map[string]string{"itwiki": "Master of Puppets"})},
		{"it.wikipedia.org", 200, extract("Master of Puppets è il terzo album dei Metallica.")},
	}}
	a, err := Client{Get: f.get, Languages: []string{"it"}}.AlbumArticle("", "Master Of Puppets (Remastered) [Deluxe Box Set]", "Metallica")
	if err != nil || a == nil || a.Title != "Master of Puppets" {
		t.Fatalf("got %+v, %v", a, err)
	}
	if !strings.Contains(f.calls[0], "releasegroup%3A%22master+of+puppets%22") {
		t.Fatalf("searched the edition title: %s", f.calls[0])
	}
}

func TestAlbumByNameWrongArtistOrTitleIsAMiss(t *testing.T) {
	f := &fake{t: t, rules: []rule{
		{"musicbrainz.org", 200, rgs(rg(puppetsRG, "Master of Puppets", "Apocalyptica"), rg(nirvanaUK, "Master of Puppets Live", "Metallica"))},
	}}
	if a, err := (Client{Get: f.get, Languages: []string{"it"}}).AlbumArticle("", "Master of Puppets", "Metallica"); a != nil || err != nil || len(f.calls) != 1 {
		t.Fatalf("got %+v, %v after %d calls", a, err, len(f.calls))
	}
}

func TestAlbumByNameWithoutArtistMakesNoRequest(t *testing.T) {
	f := &fake{t: t}
	if a, err := (Client{Get: f.get}).AlbumArticle("", "Greatest Hits", " "); a != nil || err != nil || len(f.calls) != 0 {
		t.Fatalf("got %+v, %v", a, err)
	}
}

func TestAlbumTitles(t *testing.T) {
	cases := map[string][]string{
		"Abbey Road":                        {"abbey road"},
		"Abbey Road (Remastered 2009)":      {"abbey road (remastered 2009)", "abbey road"},
		"(What's the Story) Morning Glory?": {"(what's the story) morning glory?"},
		"Help! [Deluxe] (Super Deluxe)":     {"help! [deluxe] (super deluxe)", "help!"},
		"Don’t  Look Back":                  {"don't look back"},
	}
	for in, want := range cases {
		if got := albumTitles(in); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %v want %v", in, got, want)
		}
	}
}
