package main

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// Most files in a library may carry no MusicBrainz tags, so Navidrome has no
// MBID to pass. These lookups find one by name, conservatively: an exact
// (normalised) name match on MusicBrainz, and when several namesakes match,
// only the single one that has a Wikidata item. Anything else is a miss.

const maxCandidates = 5

var (
	spaces        = regexp.MustCompile(`\s+`)
	trailingGroup = regexp.MustCompile(`\s*[\(\[][^\(\)\[\]]*[\)\]]\s*$`)
	apostrophes   = strings.NewReplacer("’", "'", "‘", "'", "`", "'", "´", "'", "“", `"`, "”", `"`, "‐", "-", "–", "-", "—", "-")
)

func normalize(s string) string {
	return strings.TrimSpace(spaces.ReplaceAllString(strings.ToLower(apostrophes.Replace(s)), " "))
}

// albumTitles returns the title as given plus the title without trailing
// edition markers such as "(Remastered 2011)" or "[Deluxe]".
func albumTitles(name string) []string {
	out := []string{normalize(name)}
	stripped := name
	for trailingGroup.MatchString(stripped) {
		stripped = trailingGroup.ReplaceAllString(stripped, "")
	}
	if s := normalize(stripped); s != "" && s != out[0] {
		out = append(out, s)
	}
	return out
}

// phrase quotes a value for a Lucene phrase query.
func phrase(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// uniqueOnWikidata returns the one candidate MBID that has a Wikidata item
// under prop, or "" when none or more than one do.
func (c Client) uniqueOnWikidata(prop string, mbids []string) (string, string, error) {
	terms := make([]string, len(mbids))
	for i, m := range mbids {
		terms[i] = prop + "=" + m
	}
	q := url.Values{}
	q.Set("action", "query")
	q.Set("list", "search")
	q.Set("srsearch", "haswbstatement:"+strings.Join(terms, "|"))
	q.Set("srlimit", "2")
	q.Set("srprop", "")
	q.Set("format", "json")
	var res struct {
		Query struct {
			Search []struct {
				Title string `json:"title"`
			} `json:"search"`
		} `json:"query"`
	}
	if err := c.getJSON(wikidataAPI+"?"+q.Encode(), &res); err != nil {
		return "", "", err
	}
	if len(res.Query.Search) != 1 || !qidPattern.MatchString(res.Query.Search[0].Title) {
		return "", "", nil
	}
	qid := res.Query.Search[0].Title
	if len(mbids) == 1 {
		return mbids[0], qid, nil
	}
	// Several namesakes: find which one the single item belongs to.
	for _, m := range mbids {
		got, err := c.itemByProperty(prop, m)
		if err != nil {
			return "", "", err
		}
		if got == qid {
			return m, qid, nil
		}
	}
	return "", "", nil
}

// ArtistMBIDByName resolves an artist name to a MusicBrainz ID.
func (c Client) ArtistMBIDByName(name string) (string, error) {
	want := normalize(name)
	if want == "" {
		return "", nil
	}
	var res struct {
		Artists []struct {
			ID    string `json:"id"`
			Name  string `json:"name"`
			Score int    `json:"score"`
		} `json:"artists"`
	}
	u := fmt.Sprintf("%s/artist?fmt=json&limit=10&query=%s", musicbrainzAPI, url.QueryEscape("artist:"+phrase(name)))
	if err := c.getJSON(u, &res); err != nil {
		return "", err
	}
	var ids []string
	for _, a := range res.Artists {
		id := strings.ToLower(a.ID)
		if a.Score == 100 && normalize(a.Name) == want && validMBID(id) && id != variousArtistsMBID {
			ids = append(ids, id)
		}
	}
	switch {
	case len(ids) == 1:
		return ids[0], nil
	case len(ids) == 0 || len(ids) > maxCandidates:
		return "", nil
	}
	mbid, _, err := c.uniqueOnWikidata(propArtist, ids)
	return mbid, err
}

// albumItemByName finds the Wikidata item of an album from its title and
// album artist, through MusicBrainz release groups.
func (c Client) albumItemByName(title, artist string) (string, error) {
	titles := albumTitles(title)
	wantArtist := normalize(artist)
	if titles[0] == "" || wantArtist == "" {
		return "", nil
	}
	search := titles[len(titles)-1]
	var res struct {
		ReleaseGroups []struct {
			ID           string   `json:"id"`
			Title        string   `json:"title"`
			ArtistCredit []credit `json:"artist-credit"`
		} `json:"release-groups"`
	}
	query := "releasegroup:" + phrase(search) + " AND artist:" + phrase(artist)
	u := fmt.Sprintf("%s/release-group?fmt=json&limit=10&query=%s", musicbrainzAPI, url.QueryEscape(query))
	if err := c.getJSON(u, &res); err != nil {
		return "", err
	}
	var ids []string
	for _, rg := range res.ReleaseGroups {
		id := strings.ToLower(rg.ID)
		if !validMBID(id) || !contains(titles, normalize(rg.Title)) || !creditedTo(rg.ArtistCredit, wantArtist) {
			continue
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 || len(ids) > maxCandidates {
		return "", nil
	}
	_, qid, err := c.uniqueOnWikidata(propReleaseGroup, ids)
	return qid, err
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// credit is one entry of a MusicBrainz artist credit.
type credit struct {
	Name   string `json:"name"`
	Artist struct {
		Name string `json:"name"`
	} `json:"artist"`
}

// creditedTo accepts a release group when one of its credited artists is
// the album artist, under the credited or the canonical name.
func creditedTo(credits []credit, want string) bool {
	for _, c := range credits {
		if normalize(c.Name) == want || normalize(c.Artist.Name) == want {
			return true
		}
	}
	return false
}
