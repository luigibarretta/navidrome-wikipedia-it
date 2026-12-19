package main

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestCollabParts(t *testing.T) {
	cases := map[string][]string{
		"Little Simz, Little Dragon":            {"Little Simz", "Little Dragon"},
		"N.E.R.D & André 3000":                  {"N.E.R.D", "André 3000"},
		"Whitney Houston with Jermaine Jackson": {"Whitney Houston", "Jermaine Jackson"},
		"Elton John & 6LACK":                    {"Elton John", "6LACK"},
		"Kendrick Lamar feat. SZA":              {"Kendrick Lamar", "SZA"},
		"Metallica":                             nil,
		"AC/DC":                                 nil,
		"Earth, Wind & Fire":                    {"Earth", "Wind", "Fire"},
	}
	for in, want := range cases {
		if got := collabParts(in); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}

func lib(names ...string) IsArtist {
	return func(n string) (bool, error) {
		for _, x := range names {
			if normalize(x) == normalize(n) {
				return true, nil
			}
		}
		return false, nil
	}
}

func TestCollabBiography(t *testing.T) {
	inLibrary := lib("Little Simz", "Elton John", "Bob Marley")
	got, err := CollabBiography("Little Simz, Little Dragon", []string{"it", "en"}, inLibrary)
	if err != nil || got != "Collaborazione tra Little Simz e Little Dragon. Le biografie degli artisti sono nelle loro pagine." {
		t.Fatalf("got %q, %v", got, err)
	}
	got, _ = CollabBiography("Elton John & <b>X</b>, Y", []string{"en"}, inLibrary)
	if !strings.HasPrefix(got, "A collaboration between Elton John, &lt;b&gt;X&lt;/b&gt; and Y.") {
		t.Fatalf("got %q", got)
	}
	for _, band := range []string{"Earth, Wind & Fire", "Mumford & Sons", "Simon & Garfunkel", "Metallica"} {
		if got, err := CollabBiography(band, []string{"it"}, inLibrary); got != "" || err != nil {
			t.Errorf("%s: got %q, %v", band, got, err)
		}
	}
	if got, err := CollabBiography("Elton John & Dua Lipa", []string{"it"}, nil); got != "" || err != nil {
		t.Fatalf("no library: got %q, %v", got, err)
	}
	failing := func(string) (bool, error) { return false, errors.New("down") }
	if _, err := CollabBiography("Elton John & Dua Lipa", []string{"it"}, failing); err == nil {
		t.Fatal("library error swallowed")
	}
}

func TestJoinedCreditWithFirstArtistMBIDIsNotThatArtist(t *testing.T) {
	nas := "cfbc0924-0035-4d6c-8197-f024653af823"
	rules := func(label, alias string) []rule {
		return []rule{
			{"haswbstatement%3AP434%3D" + nas, 200, search("Q194220")},
			{"props=labels%7Caliases", 200, `{"entities":{"Q194220":{"labels":{"en":{"value":"` + label + `"}},"aliases":{"en":[{"value":"` + alias + `"}]}}}}`},
			{"props=sitelinks", 200, links("Q194220", map[string]string{"itwiki": "Nas"})},
			{"it.wikipedia.org", 200, extract("Nas è un rapper statunitense.")},
		}
	}
	f := &fake{t: t, rules: rules("Nas", "Nasir Jones")}
	if a, err := (Client{Get: f.get, Languages: []string{"it"}}).ArtistArticle(nas, "Nas & Blxst"); a != nil || err != nil {
		t.Fatalf("collab got the member's page: %+v, %v", a, err)
	}
	f = &fake{t: t, rules: rules("Earth, Wind & Fire", "EWF")}
	if a, err := (Client{Get: f.get, Languages: []string{"it"}}).ArtistArticle(nas, "Earth, Wind & Fire"); a == nil || err != nil {
		t.Fatalf("band named like a pair lost its page: %+v, %v", a, err)
	}
	f = &fake{t: t, rules: rules("The Mamas and the Papas", "The Mamas & The Papas")}
	if a, err := (Client{Get: f.get, Languages: []string{"it"}}).ArtistArticle(nas, "The Mamas & The Papas"); a == nil || err != nil {
		t.Fatalf("alias not accepted: %+v, %v", a, err)
	}
}

func TestCreditKeyJoinersAreEquivalent(t *testing.T) {
	for _, pair := range [][2]string{{"Paola & Chiara", "Paola e Chiara"}, {"Simon and Garfunkel", "Simon & Garfunkel"}, {"Al Bano & Romina Power", "Al Bano e Romina Power"}} {
		if creditKey(pair[0]) != creditKey(pair[1]) {
			t.Errorf("%q != %q", pair[0], pair[1])
		}
	}
	if creditKey("Nas & Blxst") == creditKey("Nas") {
		t.Error("collaboration equals member")
	}
}
