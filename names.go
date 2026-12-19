package main

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// Most files in a library may carry no MusicBrainz tags, so Navidrome has no
// MBID to pass. These lookups find the entity by name on Wikidata, among the
// items that carry a MusicBrainz identifier, conservatively: the name must
// equal an Italian, English or multilingual label, exactly one item may
// qualify, and a second fact must agree: an artist must perform an album
// that is in the library, an album must be performed by an item labelled as
// the album artist. Anything else is a miss.
//
// Wikidata rather than the MusicBrainz search: the MusicBrainz web service
// answers 503 "busy" to a large share of requests from this network.

// searchLimit bounds the hits read from one search. A full page means the
// name is too common to be sure that no namesake was left out: a miss.
const searchLimit = 50

// maxAlbumCandidates bounds the title-matched albums whose performers are
// checked (two requests each), keeping a round inside Navidrome's timeout.
const maxAlbumCandidates = 3

var labelLanguages = []string{"it", "en", "mul"}

var (
	spaces        = regexp.MustCompile(`\s+`)
	trailingGroup = regexp.MustCompile(`\s*[\(\[]([^\(\)\[\]]*)[\)\]]\s*$`)
	// Only these phrases mark a bracket as an edition of the same album;
	// "(Live)", "(Live Version)", "(Taylor's Version)", "(Vol. 2)" or
	// "(Remixes)" name a different recording or release.
	editionWords = regexp.MustCompile(`(?i)^\s*((\d{4}\s+)?(digital(ly)?\s+)?remaster(ed)?(\s+(\d{4}|version|edition))?|(super\s+)?deluxe(\s+(edition|version|box(\s+set)?))?|(expanded|anniversary|special|collector'?s|legacy|limited|bonus(\s+tracks?)?|\d+(th|st|nd|rd)\s+anniversary)(\s+edition)?|mono|stereo|reissue|edizione\s+(deluxe|speciale|rimasterizzata|limitata)|rimasterizzat[oa](\s+\d{4})?)\s*$`)
	apostrophes  = strings.NewReplacer("’", "'", "‘", "'", "`", "'", "´", "'", "“", `"`, "”", `"`, "‐", "-", "–", "-", "—", "-")
	// Characters that could end the search phrase or act as an operator.
	searchUnsafe = strings.NewReplacer(`"`, " ", `\`, " ")
)

func normalize(s string) string {
	return strings.TrimSpace(spaces.ReplaceAllString(strings.ToLower(apostrophes.Replace(s)), " "))
}

// albumTitles returns the title as given plus the title without trailing
// edition markers such as "(Remastered 2011)" or "[Deluxe]".
func albumTitles(name string) []string {
	out := []string{normalize(name)}
	stripped := name
	for {
		m := trailingGroup.FindStringSubmatchIndex(stripped)
		if m == nil || !editionWords.MatchString(stripped[m[2]:m[3]]) {
			break
		}
		stripped = stripped[:m[0]]
	}
	if s := normalize(stripped); s != "" && s != out[0] {
		out = append(out, s)
	}
	return out
}

// searchItems returns the items that carry prop and whose text matches the
// phrase, or none when the hits fill a whole page. Only recall: callers
// check labels themselves.
func (c Client) searchItems(prop, text string) ([]string, error) {
	text = strings.TrimSpace(searchUnsafe.Replace(text))
	if text == "" {
		return nil, nil
	}
	return c.search("haswbstatement:"+prop+` "`+text+`"`, true)
}

// search runs a CirrusSearch query on Wikidata. With fullIsMiss, a page full
// of hits returns none: a namesake may have been left out.
func (c Client) search(query string, fullIsMiss bool) ([]string, error) {
	q := url.Values{}
	q.Set("action", "query")
	q.Set("list", "search")
	q.Set("srsearch", query)
	q.Set("srlimit", strconv.Itoa(searchLimit))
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
		return nil, err
	}
	if fullIsMiss && len(res.Query.Search) >= searchLimit {
		return nil, nil
	}
	var ids []string
	for _, s := range res.Query.Search {
		if qidPattern.MatchString(s.Title) {
			ids = append(ids, s.Title)
		}
	}
	return ids, nil
}

// labels returns item -> normalised labels in labelLanguages.
func (c Client) labels(qids []string) (map[string][]string, error) {
	out := map[string][]string{}
	if len(qids) == 0 {
		return out, nil
	}
	q := url.Values{}
	q.Set("action", "wbgetentities")
	q.Set("ids", strings.Join(qids, "|"))
	q.Set("props", "labels")
	q.Set("languages", strings.Join(labelLanguages, "|"))
	q.Set("format", "json")
	var res struct {
		Entities map[string]struct {
			Labels map[string]struct {
				Value string `json:"value"`
			} `json:"labels"`
		} `json:"entities"`
	}
	if err := c.getJSON(wikidataAPI+"?"+q.Encode(), &res); err != nil {
		return nil, err
	}
	for id, e := range res.Entities {
		// Only the asked languages, even if the API returned more.
		for lang, l := range e.Labels {
			if contains(labelLanguages, lang) {
				out[id] = append(out[id], normalize(l.Value))
			}
		}
	}
	return out, nil
}

// itemNamed tells whether the item has name as a label or alias in
// labelLanguages.
func (c Client) itemNamed(qid, name string) (bool, error) {
	q := url.Values{}
	q.Set("action", "wbgetentities")
	q.Set("ids", qid)
	q.Set("props", "labels|aliases")
	q.Set("languages", strings.Join(labelLanguages, "|"))
	q.Set("format", "json")
	type text struct {
		Value string `json:"value"`
	}
	var res struct {
		Entities map[string]struct {
			Labels  map[string]text   `json:"labels"`
			Aliases map[string][]text `json:"aliases"`
		} `json:"entities"`
	}
	if err := c.getJSON(wikidataAPI+"?"+q.Encode(), &res); err != nil {
		return false, err
	}
	want := creditKey(name)
	for _, lang := range labelLanguages {
		e := res.Entities[qid]
		if l, ok := e.Labels[lang]; ok && creditKey(l.Value) == want {
			return true, nil
		}
		for _, a := range e.Aliases[lang] {
			if creditKey(a.Value) == want {
				return true, nil
			}
		}
	}
	return false, nil
}

// claimValues returns the string or item-id values of one property.
func (c Client) claimValues(qid, prop string) ([]string, error) {
	q := url.Values{}
	q.Set("action", "wbgetclaims")
	q.Set("entity", qid)
	q.Set("property", prop)
	q.Set("format", "json")
	var res struct {
		Claims map[string][]struct {
			Mainsnak struct {
				Datavalue struct {
					Value any `json:"value"`
				} `json:"datavalue"`
			} `json:"mainsnak"`
		} `json:"claims"`
	}
	if err := c.getJSON(wikidataAPI+"?"+q.Encode(), &res); err != nil {
		return nil, err
	}
	var out []string
	for _, claim := range res.Claims[prop] {
		switch v := claim.Mainsnak.Datavalue.Value.(type) {
		case string:
			out = append(out, v)
		case map[string]any:
			if id, ok := v["id"].(string); ok && qidPattern.MatchString(id) {
				out = append(out, id)
			}
		}
	}
	return out, nil
}

// labelled keeps the candidates that have one of the wanted labels.
func (c Client) labelled(qids []string, wanted []string) ([]string, error) {
	byItem, err := c.labels(qids)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, id := range qids {
		for _, l := range byItem[id] {
			if contains(wanted, l) {
				out = append(out, id)
				break
			}
		}
	}
	return out, nil
}

// ArtistMBIDByName resolves an artist name to a MusicBrainz ID. A name alone
// is not enough, since nearly every musician on Wikidata carries P434: the
// item must also be the performer of an album whose title is in the
// library (c.Albums). Without that list there is no lookup by name.
func (c Client) ArtistMBIDByName(name string) (string, error) {
	want := normalize(name)
	if want == "" || c.Albums == nil {
		return "", nil
	}
	found, err := c.searchItems(propArtist, name)
	if err != nil || len(found) == 0 {
		return "", err
	}
	matches, err := c.labelled(found, []string{want})
	if err != nil || len(matches) != 1 {
		return "", err
	}
	ok, err := c.performsLibraryAlbum(matches[0])
	if err != nil || !ok {
		return "", err
	}
	mbids, err := c.claimValues(matches[0], propArtist)
	if err != nil || len(mbids) != 1 {
		return "", err
	}
	mbid := strings.ToLower(mbids[0])
	if !validMBID(mbid) || mbid == variousArtistsMBID {
		return "", nil
	}
	return mbid, nil
}

// performsLibraryAlbum tells whether one of the release groups performed by
// the item (P175) has the title of an album of this artist in the library.
func (c Client) performsLibraryAlbum(qid string) (bool, error) {
	albums, err := c.Albums()
	if err != nil || len(albums) == 0 {
		return false, err
	}
	var titles []string
	for _, a := range albums {
		titles = append(titles, albumTitles(a)...)
	}
	performed, err := c.search("haswbstatement:P175="+qid+" haswbstatement:"+propReleaseGroup, false)
	if err != nil || len(performed) == 0 {
		return false, err
	}
	named, err := c.labelled(performed, titles)
	return len(named) > 0, err
}

// albumItemByName finds the Wikidata item of an album from its title and
// album artist.
func (c Client) albumItemByName(title, artist string) (string, error) {
	titles := albumTitles(title)
	wantArtist := normalize(artist)
	if titles[0] == "" || wantArtist == "" {
		return "", nil
	}
	found, err := c.searchItems(propReleaseGroup, titles[len(titles)-1])
	if err != nil || len(found) == 0 {
		return "", err
	}
	named, err := c.labelled(found, titles)
	if err != nil {
		return "", err
	}
	if len(named) > maxAlbumCandidates {
		return "", nil
	}
	var matches []string
	for _, album := range named {
		performers, err := c.claimValues(album, "P175")
		if err != nil {
			return "", err
		}
		if len(performers) == 0 || len(performers) > searchLimit {
			continue
		}
		byArtist, err := c.labelled(performers, []string{wantArtist})
		if err != nil {
			return "", err
		}
		if len(byArtist) > 0 {
			matches = append(matches, album)
		}
	}
	// A single or song often shares the album's title and performer, and
	// may be the only item when the album itself lacks P436 or P175: never
	// describe an album with it. A library single then gets no page.
	if matches, err = c.notSingles(matches); err != nil {
		return "", err
	}
	if len(matches) != 1 {
		return "", nil
	}
	return matches[0], nil
}

// Wikidata classes (P31) of items that are not albums.
var singleClasses = []string{"Q134556", "Q7366", "Q105543609"} // single, song, musical work/composition

func (c Client) notSingles(qids []string) ([]string, error) {
	var out []string
	for _, id := range qids {
		classes, err := c.claimValues(id, "P31")
		if err != nil {
			return nil, err
		}
		single := false
		for _, cl := range classes {
			if contains(singleClasses, cl) {
				single = true
			}
		}
		if !single {
			out = append(out, id)
		}
	}
	return out, nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
