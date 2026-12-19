package main

import (
	"reflect"
	"strconv"
	"strings"
	"testing"
)

const metallica = "65f4f0c5-ef9e-490c-aee3-909e7ae6b2ab"

// labelsBody builds a wbgetentities answer: item -> language -> label.
func labelsBody(items map[string]map[string]string) string {
	var ents []string
	for id, ls := range items {
		var parts []string
		for lang, v := range ls {
			parts = append(parts, `"`+lang+`":{"value":"`+v+`"}`)
		}
		ents = append(ents, `"`+id+`":{"labels":{`+strings.Join(parts, ",")+`}}`)
	}
	return `{"entities":{` + strings.Join(ents, ",") + `}}`
}

func stringClaims(prop string, values ...string) string {
	var parts []string
	for _, v := range values {
		parts = append(parts, `{"mainsnak":{"datavalue":{"value":"`+v+`"}}}`)
	}
	return `{"claims":{"` + prop + `":[` + strings.Join(parts, ",") + `]}}`
}

func itemClaims(prop string, qids ...string) string {
	var parts []string
	for _, q := range qids {
		parts = append(parts, `{"mainsnak":{"datavalue":{"value":{"entity-type":"item","id":"`+q+`"}}}}`)
	}
	return `{"claims":{"` + prop + `":[` + strings.Join(parts, ",") + `]}}`
}

func TestArtistByNameUniqueLabel(t *testing.T) {
	f := &fake{t: t, rules: []rule{
		{"haswbstatement%3AP434+%22METALLICA%22", 200, search("Q15920", "Q99")},
		{"props=labels", 200, labelsBody(map[string]map[string]string{
			"Q15920": {"mul": "Metallica"}, "Q99": {"en": "Metallica tribute band"}})},
		{"wbgetclaims&entity=Q15920&format=json&property=P434", 200, stringClaims("P434", strings.ToUpper(metallica))},
	}}
	got, err := Client{Get: f.get}.ArtistMBIDByName("  METALLICA ")
	if err != nil || got != metallica {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestArtistByNameNamesakesAreAMiss(t *testing.T) {
	f := &fake{t: t, rules: []rule{
		{"list=search", 200, search("Q11649", "Q1855965")},
		{"props=labels", 200, labelsBody(map[string]map[string]string{
			"Q11649": {"en": "Nirvana"}, "Q1855965": {"it": "Nirvana"}})},
	}}
	if got, err := (Client{Get: f.get}).ArtistMBIDByName("Nirvana"); got != "" || err != nil {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestArtistByNameRejectsUnclearMBIDs(t *testing.T) {
	for name, claims := range map[string]string{
		"two mbids": stringClaims("P434", metallica, "5b11f4ce-a62d-471e-81fc-a69a8278c7da"),
		"no mbid":   stringClaims("P434"),
		"garbage":   stringClaims("P434", "not-an-id"),
		"various":   stringClaims("P434", variousArtistsMBID),
	} {
		t.Run(name, func(t *testing.T) {
			f := &fake{t: t, rules: []rule{
				{"list=search", 200, search("Q1")},
				{"props=labels", 200, labelsBody(map[string]map[string]string{"Q1": {"en": "Metallica"}})},
				{"wbgetclaims", 200, claims},
			}}
			if got, err := (Client{Get: f.get}).ArtistMBIDByName("Metallica"); got != "" || err != nil {
				t.Fatalf("got %q, %v", got, err)
			}
		})
	}
}

func TestArtistByNameOnlyExactLabels(t *testing.T) {
	f := &fake{t: t, rules: []rule{
		{"list=search", 200, search("Q1")},
		{"props=labels", 200, labelsBody(map[string]map[string]string{"Q1": {"en": "Metallica Tribute", "de": "Metallica"}})},
	}}
	if got, err := (Client{Get: f.get}).ArtistMBIDByName("Metallica"); got != "" || err != nil || len(f.calls) != 2 {
		t.Fatalf("got %q, %v after %d calls", got, err, len(f.calls))
	}
}

func TestSearchPhraseCannotBeEscaped(t *testing.T) {
	f := &fake{t: t, rules: []rule{{"list=search", 200, search()}}}
	_, _ = Client{Get: f.get}.ArtistMBIDByName(`AC/DC" OR haswbstatement:P31=Q5 \`)
	if !strings.Contains(f.calls[0], "srsearch=haswbstatement%3AP434+%22AC%2FDC++OR+haswbstatement%3AP31%3DQ5%22") {
		t.Fatalf("phrase not neutralised: %s", f.calls[0])
	}
	f = &fake{t: t}
	if got, err := (Client{Get: f.get}).ArtistMBIDByName(`" \`); got != "" || err != nil || len(f.calls) != 0 {
		t.Fatalf("empty phrase searched: %q %v %d", got, err, len(f.calls))
	}
}

func TestAlbumByNameStripsEditionAndChecksPerformer(t *testing.T) {
	f := &fake{t: t, rules: []rule{
		{"haswbstatement%3AP436+%22master+of+puppets%22", 200, search("Q2", "Q3")},
		{"ids=Q2%7CQ3", 200, labelsBody(map[string]map[string]string{
			"Q2": {"en": "Master of Puppets"}, "Q3": {"en": "Master of Puppets"}})},
		{"entity=Q2&", 200, itemClaims("P175", "Q15920")},
		{"entity=Q3&", 200, itemClaims("P175", "Q77")},
		{"ids=Q15920&", 200, labelsBody(map[string]map[string]string{"Q15920": {"mul": "Metallica"}})},
		{"ids=Q77&", 200, labelsBody(map[string]map[string]string{"Q77": {"en": "Apocalyptica"}})},
		{"ids=Q2&", 200, links("Q2", map[string]string{"itwiki": "Master of Puppets"})},
		{"it.wikipedia.org", 200, extract("Master of Puppets è il terzo album dei Metallica.")},
	}}
	a, err := Client{Get: f.get, Languages: []string{"it"}}.AlbumArticle("", "Master Of Puppets (Remastered) [Deluxe Box Set]", "Metallica")
	if err != nil || a == nil || a.Title != "Master of Puppets" {
		t.Fatalf("got %+v, %v", a, err)
	}
}

func TestAlbumByNameTwoAlbumsBySameArtistIsAMiss(t *testing.T) {
	f := &fake{t: t, rules: []rule{
		{"list=search", 200, search("Q2", "Q3")},
		{"ids=Q2%7CQ3", 200, labelsBody(map[string]map[string]string{"Q2": {"en": "Live"}, "Q3": {"en": "Live"}})},
		{"wbgetclaims", 200, itemClaims("P175", "Q15920")},
		{"ids=Q15920", 200, labelsBody(map[string]map[string]string{"Q15920": {"en": "Metallica"}})},
	}}
	if a, err := (Client{Get: f.get, Languages: []string{"it"}}).AlbumArticle("", "Live", "Metallica"); a != nil || err != nil {
		t.Fatalf("got %+v, %v", a, err)
	}
}

func TestAlbumByNameWithoutPerformerIsAMiss(t *testing.T) {
	f := &fake{t: t, rules: []rule{
		{"list=search", 200, search("Q2")},
		{"props=labels", 200, labelsBody(map[string]map[string]string{"Q2": {"en": "Abbey Road"}})},
		{"wbgetclaims", 200, itemClaims("P175")},
	}}
	if a, err := (Client{Get: f.get, Languages: []string{"it"}}).AlbumArticle("", "Abbey Road", "The Beatles"); a != nil || err != nil {
		t.Fatalf("got %+v, %v", a, err)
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
		"Blackout (Live)":                   {"blackout (live)"},
		"Greatest Hits (Vol. 2)":            {"greatest hits (vol. 2)"},
		"Mina (Live) [Remastered]":          {"mina (live) [remastered]", "mina (live)"},
		"Don’t  Look Back":                  {"don't look back"},
	}
	for in, want := range cases {
		if got := albumTitles(in); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %v want %v", in, got, want)
		}
	}
}

func TestFullPageOfHitsIsAmbiguous(t *testing.T) {
	var many []string
	for i := 0; i < searchLimit; i++ {
		many = append(many, "Q"+strconv.Itoa(i+1))
	}
	f := &fake{t: t, rules: []rule{{"list=search", 200, search(many...)}}}
	if got, err := (Client{Get: f.get}).ArtistMBIDByName("Ghost"); got != "" || err != nil || len(f.calls) != 1 {
		t.Fatalf("got %q, %v after %d calls", got, err, len(f.calls))
	}
}

func TestTooManyTitleMatchesIsAMiss(t *testing.T) {
	f := &fake{t: t, rules: []rule{
		{"list=search", 200, search("Q1", "Q2", "Q3", "Q4")},
		{"props=labels", 200, labelsBody(map[string]map[string]string{
			"Q1": {"en": "Live"}, "Q2": {"en": "Live"}, "Q3": {"en": "Live"}, "Q4": {"en": "Live"}})},
	}}
	if a, err := (Client{Get: f.get}).AlbumArticle("", "Live", "Metallica"); a != nil || err != nil || len(f.calls) != 2 {
		t.Fatalf("got %+v, %v after %d calls", a, err, len(f.calls))
	}
}

func TestArtistArticleByNameWhenNoMBID(t *testing.T) {
	f := &fake{t: t, rules: []rule{
		{"list=search", 200, search("Q15920")},
		{"props=labels", 200, labelsBody(map[string]map[string]string{"Q15920": {"mul": "Metallica"}})},
		{"wbgetclaims", 200, stringClaims("P434", metallica)},
		{"haswbstatement%3AP434%3D" + metallica, 200, search("Q15920")},
		{"props=sitelinks", 200, links("Q15920", map[string]string{"itwiki": "Metallica"})},
		{"it.wikipedia.org", 200, extract("I Metallica sono un gruppo musicale statunitense.")},
	}}
	a, err := Client{Get: f.get, Languages: []string{"it"}}.ArtistArticle("", "Metallica")
	if err != nil || a == nil || a.Title != "Metallica" {
		t.Fatalf("got %+v, %v", a, err)
	}
}

func TestAlbumByNameDropsTheSameNamedSingle(t *testing.T) {
	f := &fake{t: t, rules: []rule{
		{"list=search", 200, search("Q187507", "Q124360233")},
		{"ids=Q187507%7CQ124360233", 200, labelsBody(map[string]map[string]string{
			"Q187507": {"en": "Master of Puppets"}, "Q124360233": {"en": "Master of Puppets"}})},
		{"property=P175", 200, itemClaims("P175", "Q15920")},
		{"ids=Q15920&", 200, labelsBody(map[string]map[string]string{"Q15920": {"mul": "Metallica"}})},
		{"entity=Q187507&format=json&property=P31", 200, itemClaims("P31", "Q482994")},
		{"entity=Q124360233&format=json&property=P31", 200, itemClaims("P31", "Q134556")},
		{"ids=Q187507&", 200, links("Q187507", map[string]string{"itwiki": "Master of Puppets"})},
		{"it.wikipedia.org", 200, extract("Master of Puppets è il terzo album dei Metallica.")},
	}}
	a, err := Client{Get: f.get, Languages: []string{"it"}}.AlbumArticle("", "Master Of Puppets", "Metallica")
	if err != nil || a == nil || a.Title != "Master of Puppets" {
		t.Fatalf("got %+v, %v", a, err)
	}
}

func TestAlbumByNameTwoAlbumsAfterDroppingSinglesIsAMiss(t *testing.T) {
	f := &fake{t: t, rules: []rule{
		{"list=search", 200, search("Q2", "Q3")},
		{"ids=Q2%7CQ3", 200, labelsBody(map[string]map[string]string{"Q2": {"en": "Live"}, "Q3": {"en": "Live"}})},
		{"property=P175", 200, itemClaims("P175", "Q15920")},
		{"ids=Q15920", 200, labelsBody(map[string]map[string]string{"Q15920": {"en": "Metallica"}})},
		{"property=P31", 200, itemClaims("P31", "Q482994")},
	}}
	if a, err := (Client{Get: f.get, Languages: []string{"it"}}).AlbumArticle("", "Live", "Metallica"); a != nil || err != nil {
		t.Fatalf("got %+v, %v", a, err)
	}
}
