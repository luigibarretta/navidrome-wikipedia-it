package main

import (
	"errors"
	"strings"
	"testing"
	"time"
)

const (
	beatles   = "b10bbbfc-cf9e-42e0-be17-e2c3e1d2600d"
	abbeyRel  = "d6010be3-98f8-422c-a6c9-787e2e491e58"
	abbeyRG   = "9162580e-5df4-32de-80cc-f45a8d8a9b1d"
	unknownID = "00000000-0000-0000-0000-000000000000"
)

// fake answers by URL substring; a request no rule matches fails the test.
type fake struct {
	t     *testing.T
	rules []rule
	calls []string
}

type rule struct {
	contains string
	status   int
	body     string
}

func (f *fake) get(u string) (int, []byte, error) {
	f.calls = append(f.calls, u)
	for _, r := range f.rules {
		if strings.Contains(u, r.contains) {
			return r.status, []byte(r.body), nil
		}
	}
	f.t.Fatalf("unexpected request %s", u)
	return 0, nil, nil
}

func search(qids ...string) string {
	parts := make([]string, len(qids))
	for i, q := range qids {
		parts[i] = `{"title":"` + q + `"}`
	}
	return `{"query":{"search":[` + strings.Join(parts, ",") + `]}}`
}

func links(qid string, sites map[string]string) string {
	var parts []string
	for s, t := range sites {
		parts = append(parts, `"`+s+`":{"title":"`+t+`"}`)
	}
	return `{"entities":{"` + qid + `":{"sitelinks":{` + strings.Join(parts, ",") + `}}}}`
}

func extract(text string) string {
	return `{"query":{"pages":[{"extract":"` + text + `"}]}}`
}

func TestArtistPrefersItalian(t *testing.T) {
	f := &fake{t: t, rules: []rule{
		{"haswbstatement%3AP434%3D" + beatles, 200, search("Q1299")},
		{"wbgetentities", 200, links("Q1299", map[string]string{"itwiki": "The Beatles", "enwiki": "The Beatles"})},
		{"it.wikipedia.org", 200, extract("I Beatles sono stati un gruppo musicale britannico.")},
	}}
	a, err := Client{Get: f.get, Languages: []string{"it", "en"}}.ArtistArticle(beatles, "")
	if err != nil || a == nil || a.Lang != "it" || a.URL != "https://it.wikipedia.org/wiki/The_Beatles" {
		t.Fatalf("got %+v, %v", a, err)
	}
}

func TestArtistFallsBackToEnglishWhenItalianMissingOrEmpty(t *testing.T) {
	for name, sites := range map[string]map[string]string{
		"no itwiki":    {"enwiki": "Band"},
		"empty itwiki": {"itwiki": "Band", "enwiki": "Band"},
	} {
		t.Run(name, func(t *testing.T) {
			f := &fake{t: t, rules: []rule{
				{"haswbstatement", 200, search("Q5")},
				{"wbgetentities", 200, links("Q5", sites)},
				{"it.wikipedia.org", 200, extract("")},
				{"en.wikipedia.org", 200, extract("Band is a band.")},
			}}
			a, err := Client{Get: f.get, Languages: []string{"it", "en"}}.ArtistArticle(beatles, "")
			if err != nil || a == nil || a.Lang != "en" {
				t.Fatalf("got %+v, %v", a, err)
			}
		})
	}
}

func TestAmbiguousOrMissingItemReturnsNothing(t *testing.T) {
	for name, body := range map[string]string{"none": search(), "two": search("Q1", "Q2"), "not a qid": search("Lexeme:L1")} {
		t.Run(name, func(t *testing.T) {
			f := &fake{t: t, rules: []rule{{"haswbstatement", 200, body}}}
			a, err := Client{Get: f.get, Languages: []string{"it"}}.ArtistArticle(beatles, "")
			if err != nil || a != nil || len(f.calls) != 1 {
				t.Fatalf("got %+v, %v after %d calls", a, err, len(f.calls))
			}
		})
	}
}

func TestInvalidOrVariousArtistsMBIDMakesNoRequest(t *testing.T) {
	for _, id := range []string{"", "x", "Q1 OR haswbstatement:P31=Q5", variousArtistsMBID} {
		f := &fake{t: t}
		if a, err := (Client{Get: f.get, Languages: []string{"it"}}).ArtistArticle(id, ""); a != nil || err != nil || len(f.calls) != 0 {
			t.Fatalf("%q: got %+v, %v, %d calls", id, a, err, len(f.calls))
		}
	}
}

func TestThrottlingAsksNavidromeToRetryLater(t *testing.T) {
	for _, status := range []int{429, 503} {
		f := &fake{t: t, rules: []rule{{"haswbstatement", status, ""}}}
		_, err := Client{Get: f.get, Languages: []string{"it"}}.ArtistArticle(beatles, "")
		if !errors.Is(err, errRetryLater) || !strings.Contains(err.Error(), "agent(retry_later:") {
			t.Fatalf("status %d: %v", status, err)
		}
	}
}

func TestAlbumUsesReleaseFirst(t *testing.T) {
	f := &fake{t: t, rules: []rule{
		{"P5813%3D" + abbeyRel, 200, search("Q173643")},
		{"wbgetentities", 200, links("Q173643", map[string]string{"itwiki": "Abbey Road"})},
		{"it.wikipedia.org", 200, extract("Abbey Road è un album dei Beatles.")},
	}}
	a, err := Client{Get: f.get, Languages: []string{"it", "en"}}.AlbumArticle(abbeyRel, "", "")
	if err != nil || a == nil || a.Title != "Abbey Road" {
		t.Fatalf("got %+v, %v", a, err)
	}
	for _, c := range f.calls {
		if strings.Contains(c, "musicbrainz.org") {
			t.Fatal("MusicBrainz asked although the release is on Wikidata")
		}
	}
}

func TestAlbumFallsBackToReleaseGroup(t *testing.T) {
	f := &fake{t: t, rules: []rule{
		{"P5813%3D", 200, search()},
		{"musicbrainz.org/ws/2/release/" + abbeyRel, 200, `{"release-group":{"id":"` + strings.ToUpper(abbeyRG) + `"}}`},
		{"P436%3D" + abbeyRG, 200, search("Q173643")},
		{"wbgetentities", 200, links("Q173643", map[string]string{"enwiki": "Abbey Road"})},
		{"en.wikipedia.org", 200, extract("Abbey Road is an album.")},
	}}
	a, err := Client{Get: f.get, Languages: []string{"it", "en"}}.AlbumArticle(abbeyRel, "", "")
	if err != nil || a == nil || a.Lang != "en" {
		t.Fatalf("got %+v, %v", a, err)
	}
}

func TestAlbumWithoutReleaseGroupMatchReturnsNothing(t *testing.T) {
	f := &fake{t: t, rules: []rule{
		{"P5813%3D", 200, search()},
		{"musicbrainz.org", 200, `{"release-group":{"id":"` + abbeyRG + `"}}`},
		{"P436%3D", 200, search()},
	}}
	if a, err := (Client{Get: f.get, Languages: []string{"it"}}).AlbumArticle(unknownID, "", ""); a != nil || err != nil {
		t.Fatalf("got %+v, %v", a, err)
	}
}

func TestHTTPErrorIsAnError(t *testing.T) {
	f := &fake{t: t, rules: []rule{{"haswbstatement", 500, ""}}}
	if _, err := (Client{Get: f.get, Languages: []string{"it"}}).ArtistArticle(beatles, ""); err == nil || errors.Is(err, errRetryLater) {
		t.Fatalf("got %v", err)
	}
}

func TestPageURLEscapesTitle(t *testing.T) {
	f := &fake{t: t, rules: []rule{
		{"haswbstatement", 200, search("Q9")},
		{"wbgetentities", 200, links("Q9", map[string]string{"itwiki": "AC/DC"})},
		{"it.wikipedia.org", 200, extract("Gruppo.")},
	}}
	a, _ := Client{Get: f.get, Languages: []string{"it"}}.ArtistArticle(beatles, "")
	if a == nil || a.URL != "https://it.wikipedia.org/wiki/AC%2FDC" {
		t.Fatalf("got %+v", a)
	}
}

func TestMusicBrainzBusyIsAPlainErrorNotAParking(t *testing.T) {
	f := &fake{t: t, rules: []rule{
		{"P5813%3D", 200, search()},
		{"musicbrainz.org", 503, ""},
	}}
	_, err := Client{Get: f.get, Languages: []string{"it"}}.AlbumArticle(abbeyRel, "", "")
	if !errors.Is(err, errBusy) || strings.Contains(err.Error(), "retry_later") {
		t.Fatalf("got %v", err)
	}
}

func TestDeadlineStopsBeforeTheNextRequest(t *testing.T) {
	now := time.Date(2026, 12, 19, 2, 0, 0, 0, time.UTC)
	f := &fake{t: t, rules: []rule{{"haswbstatement", 200, search("Q1")}}}
	c := Client{Get: f.get, Languages: []string{"it"}, Deadline: now, Now: func() time.Time { return now }}
	if _, err := c.ArtistArticle(beatles, ""); !errors.Is(err, errDeadline) || len(f.calls) != 0 {
		t.Fatalf("got %v after %d calls", err, len(f.calls))
	}
}
