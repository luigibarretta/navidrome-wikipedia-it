package main

import (
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestFormatEscapesAndAttributes(t *testing.T) {
	got := Format(&Article{Lang: "it", URL: "https://it.wikipedia.org/wiki/A&B", Extract: "Primo <b>paragrafo</b>.\n\n== Storia ==\nSecondo & ultimo."})
	want := `Primo &lt;b&gt;paragrafo&lt;/b&gt;.<br/><br/>Secondo &amp; ultimo.` +
		`<br/><br/><a href="https://it.wikipedia.org/wiki/A&amp;B">Testo da Wikipedia, licenza CC BY-SA 4.0</a>`
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestFormatEmpty(t *testing.T) {
	if Format(nil) != "" || Format(&Article{Lang: "it", Extract: " \n== X ==\n"}) != "" {
		t.Fatal("empty article must format to empty string")
	}
}

func TestFormatUnknownLanguageUsesEnglishLabel(t *testing.T) {
	if !strings.Contains(Format(&Article{Lang: "fr", Extract: "Texte."}), "Text from Wikipedia") {
		t.Fatal("missing English attribution")
	}
}

func TestTruncateKeepsWholeParagraphs(t *testing.T) {
	p := strings.Repeat("a", 1500)
	got := truncate([]string{p, p, p})
	if len(got) != 1 {
		t.Fatalf("kept %d paragraphs", len(got))
	}
}

func TestTruncateCutsLongFirstParagraphAtSentence(t *testing.T) {
	long := strings.Repeat("Frase lunga è qui. ", 300)
	got := truncate([]string{long})
	if len(got) != 1 || !strings.HasSuffix(got[0], ".") || utf8.RuneCountInString(got[0]) > maxChars {
		t.Fatalf("bad cut: %d runes, ends %q", utf8.RuneCountInString(got[0]), got[0][len(got[0])-5:])
	}
}

func TestTruncateWithoutSentenceEnd(t *testing.T) {
	got := cutAtSentence(strings.Repeat("è", maxChars+10), maxChars)
	if !strings.HasSuffix(got, "…") || !utf8.ValidString(got) {
		t.Fatalf("got %q", got[len(got)-6:])
	}
}

func TestLanguages(t *testing.T) {
	cases := map[string][]string{
		"":                     {"it", "en"},
		"it,en":                {"it", "en"},
		" EN , it, en ":        {"en", "it"},
		"it,evil.com/x,e,zz-x": {"it"},
		"evil.example.org":     {"it", "en"},
		"de":                   {"de"},
	}
	for in, want := range cases {
		if got := Languages(in); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %v want %v", in, got, want)
		}
	}
}
