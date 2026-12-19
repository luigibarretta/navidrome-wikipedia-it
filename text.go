package main

import (
	"html"
	"strings"
	"unicode/utf8"
)

// maxChars bounds the introduction shown in the client; long lead sections
// (e.g. The Beatles) would otherwise fill the whole biography screen.
const maxChars = 2500

var attribution = map[string]string{
	"it": "Testo da Wikipedia, licenza CC BY-SA 4.0",
	"en": "Text from Wikipedia, licensed CC BY-SA 4.0",
}

// paragraphs splits a plain-text extract into trimmed, non-empty paragraphs,
// dropping the section headings MediaWiki renders as "== Title ==".
func paragraphs(text string) []string {
	var out []string
	for _, p := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		p = strings.TrimSpace(p)
		if p == "" || (strings.HasPrefix(p, "==") && strings.HasSuffix(p, "==")) {
			continue
		}
		out = append(out, p)
	}
	return out
}

// truncate keeps whole paragraphs up to maxChars; a first paragraph that is
// itself too long is cut at the last sentence end that fits.
func truncate(paras []string) []string {
	var out []string
	total := 0
	for _, p := range paras {
		n := utf8.RuneCountInString(p)
		if total+n <= maxChars {
			out = append(out, p)
			total += n
			continue
		}
		if len(out) == 0 {
			out = append(out, cutAtSentence(p, maxChars))
		}
		break
	}
	return out
}

func cutAtSentence(p string, limit int) string {
	runes := []rune(p)
	if len(runes) <= limit {
		return p
	}
	head := string(runes[:limit])
	if i := strings.LastIndex(head, ". "); i > 0 {
		return head[:i+1]
	}
	return strings.TrimSpace(head) + "…"
}

// Format renders an article as the small HTML subset Navidrome and the
// Subsonic clients understand: escaped text, <br/> paragraphs and a link
// that carries the attribution the CC BY-SA licence requires.
func Format(a *Article) string {
	if a == nil {
		return ""
	}
	paras := truncate(paragraphs(a.Extract))
	if len(paras) == 0 {
		return ""
	}
	escaped := make([]string, len(paras))
	for i, p := range paras {
		escaped[i] = html.EscapeString(p)
	}
	label, ok := attribution[a.Lang]
	if !ok {
		label = attribution["en"]
	}
	return strings.Join(escaped, "<br/><br/>") +
		`<br/><br/><a href="` + html.EscapeString(a.URL) + `">` + label + `</a>`
}

// Languages parses the "languages" config value ("it,en"), keeping only
// plain wiki codes so a typo can never reach a hostname.
func Languages(raw string) []string {
	var out []string
	seen := map[string]bool{}
	for _, l := range strings.Split(raw, ",") {
		l = strings.ToLower(strings.TrimSpace(l))
		if len(l) < 2 || len(l) > 3 || seen[l] || strings.Trim(l, "abcdefghijklmnopqrstuvwxyz") != "" {
			continue
		}
		seen[l] = true
		out = append(out, l)
	}
	if len(out) == 0 {
		return []string{"it", "en"}
	}
	return out
}
