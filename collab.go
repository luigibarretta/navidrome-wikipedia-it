package main

import (
	"html"
	"regexp"
	"strings"
)

// Collaborations such as "Elton John & Dua Lipa" are separate artists in
// Navidrome when the tags join the names. The next agents search them by
// the whole name and may return another act's biography (Apple Music gave
// "Little Simz, Little Dragon" the Gorillaz one). After Wikipedia finds no
// page for the whole name, a name that splits into parts of which at least
// one is an artist of the library gets a short, true biography instead.
// Real bands named like a pair ("Earth, Wind & Fire", "Mumford & Sons")
// have no part that is a library artist, so they are left alone.

var collabSeparators = regexp.MustCompile(`(?i)\s*,\s*|\s+(?:&|and|e|with|con|feat\.?|ft\.?|featuring|x|vs\.?)\s+`)

// collabParts splits a name on collaboration separators; fewer than two
// non-empty parts mean it is not a collaboration name.
func collabParts(name string) []string {
	var out []string
	for _, p := range collabSeparators.Split(strings.TrimSpace(name), -1) {
		if p = strings.Trim(strings.TrimSpace(p), "."); p != "" {
			out = append(out, p)
		}
	}
	if len(out) < 2 {
		return nil
	}
	return out
}

// IsArtist tells whether a name is an artist of the library.
type IsArtist func(name string) (bool, error)

// CollabBiography returns the collaboration biography, or "" when the name
// is not a collaboration of a library artist.
func CollabBiography(name string, languages []string, isArtist IsArtist) (string, error) {
	parts := collabParts(name)
	if parts == nil || isArtist == nil {
		return "", nil
	}
	known := false
	for _, p := range parts {
		ok, err := isArtist(p)
		if err != nil {
			return "", err
		}
		known = known || ok
	}
	if !known {
		return "", nil
	}
	escaped := make([]string, len(parts))
	for i, p := range parts {
		escaped[i] = html.EscapeString(p)
	}
	list := strings.Join(escaped[:len(escaped)-1], ", ")
	last := escaped[len(escaped)-1]
	if len(languages) > 0 && languages[0] == "it" {
		return "Collaborazione tra " + list + " e " + last + ". Le biografie degli artisti sono nelle loro pagine.", nil
	}
	return "A collaboration between " + list + " and " + last + ". The artists' biographies are on their own pages.", nil
}
