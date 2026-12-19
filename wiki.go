package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Fetcher performs one HTTP GET and returns status code and body. The plugin
// wires it to the Navidrome host HTTP service; tests use a map of canned
// responses, so this file has no dependency on the WASM runtime.
type Fetcher func(rawURL string) (int, []byte, error)

// errRetryLater carries the token Navidrome parses to park the agent for a
// while instead of counting a throttled upstream as "no data". Only for
// Wikimedia: parking stops the whole agent, biographies included.
var errRetryLater = errors.New("agent(retry_later:600)")

// errBusy is a MusicBrainz 503/429: a plain error, so the next agent answers
// and only this album is retried, without parking the agent.
var errBusy = errors.New("musicbrainz busy")

// errDeadline ends a round before Navidrome's 15 s refresh timeout, so the
// next agents still get their turn.
var errDeadline = errors.New("wikipedia-it time budget exhausted")

const (
	wikidataAPI    = "https://www.wikidata.org/w/api.php"
	musicbrainzAPI = "https://musicbrainz.org/ws/2"
	// MusicBrainz "Various Artists": a biography for it would be nonsense.
	variousArtistsMBID = "89ad4ac3-39f7-470e-963a-56509c546377"
	// Wikidata properties holding MusicBrainz identifiers.
	propArtist       = "P434"
	propReleaseGroup = "P436"
	propRelease      = "P5813"
)

var mbidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
var qidPattern = regexp.MustCompile(`^Q[0-9]+$`)

// Article is a Wikipedia introduction found for an entity.
type Article struct {
	Lang    string
	Title   string
	URL     string
	Extract string
}

// Client resolves MusicBrainz identifiers to Wikipedia introductions.
type Client struct {
	Get       Fetcher
	Languages []string
	// Deadline, when set, is checked before every request.
	Deadline time.Time
	Now      func() time.Time
	// Albums, when set, lists the library's album titles of the artist being
	// looked up: the evidence a match by name needs (see ArtistMBIDByName).
	Albums func() ([]string, error)
}

func validMBID(mbid string) bool {
	return mbidPattern.MatchString(strings.ToLower(strings.TrimSpace(mbid)))
}

func (c Client) getJSON(rawURL string, target any) error {
	if !c.Deadline.IsZero() && c.Now != nil && !c.Now().Before(c.Deadline) {
		return errDeadline
	}
	status, body, err := c.Get(rawURL)
	if err != nil {
		return err
	}
	if status == 429 || status == 503 {
		if strings.HasPrefix(rawURL, musicbrainzAPI) {
			return errBusy
		}
		return errRetryLater
	}
	if status != 200 {
		return fmt.Errorf("HTTP %d from %s", status, rawURL)
	}
	// The Action API reports some failures with status 200 and an error
	// object; decoding it as a result would read as "not found".
	var apiErr struct {
		Error *struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &apiErr) == nil && apiErr.Error != nil {
		switch apiErr.Error.Code {
		case "maxlag", "ratelimited", "readonly":
			return errRetryLater
		}
		return fmt.Errorf("API error %q from %s", apiErr.Error.Code, rawURL)
	}
	return json.Unmarshal(body, target)
}

// itemByProperty returns the only Wikidata item carrying prop=mbid. Zero or
// several matches return "" so an ambiguous identifier never picks a page.
func (c Client) itemByProperty(prop, mbid string) (string, error) {
	q := url.Values{}
	q.Set("action", "query")
	q.Set("list", "search")
	q.Set("srsearch", fmt.Sprintf("haswbstatement:%s=%s", prop, mbid))
	q.Set("srlimit", "2")
	q.Set("format", "json")
	var res struct {
		Query struct {
			Search []struct {
				Title string `json:"title"`
			} `json:"search"`
		} `json:"query"`
	}
	if err := c.getJSON(wikidataAPI+"?"+q.Encode(), &res); err != nil {
		return "", err
	}
	if len(res.Query.Search) != 1 || !qidPattern.MatchString(res.Query.Search[0].Title) {
		return "", nil
	}
	return res.Query.Search[0].Title, nil
}

// sitelinks returns wiki code (e.g. "itwiki") -> page title for the item.
func (c Client) sitelinks(qid string) (map[string]string, error) {
	sites := make([]string, 0, len(c.Languages))
	for _, l := range c.Languages {
		sites = append(sites, l+"wiki")
	}
	q := url.Values{}
	q.Set("action", "wbgetentities")
	q.Set("ids", qid)
	q.Set("props", "sitelinks")
	q.Set("sitefilter", strings.Join(sites, "|"))
	q.Set("format", "json")
	var res struct {
		Entities map[string]struct {
			Sitelinks map[string]struct {
				Title string `json:"title"`
			} `json:"sitelinks"`
		} `json:"entities"`
	}
	if err := c.getJSON(wikidataAPI+"?"+q.Encode(), &res); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for site, link := range res.Entities[qid].Sitelinks {
		out[site] = link.Title
	}
	return out, nil
}

func (c Client) extract(lang, title string) (string, error) {
	q := url.Values{}
	q.Set("action", "query")
	q.Set("prop", "extracts")
	q.Set("exintro", "1")
	q.Set("explaintext", "1")
	q.Set("redirects", "1")
	q.Set("titles", title)
	q.Set("format", "json")
	q.Set("formatversion", "2")
	var res struct {
		Query struct {
			Pages []struct {
				Missing bool   `json:"missing"`
				Extract string `json:"extract"`
			} `json:"pages"`
		} `json:"query"`
	}
	if err := c.getJSON(fmt.Sprintf("https://%s.wikipedia.org/w/api.php?%s", lang, q.Encode()), &res); err != nil {
		return "", err
	}
	if len(res.Query.Pages) == 0 || res.Query.Pages[0].Missing {
		return "", nil
	}
	return strings.TrimSpace(res.Query.Pages[0].Extract), nil
}

// articleForItem walks the preferred languages and returns the first page
// with a non-empty introduction.
func (c Client) articleForItem(qid string) (*Article, error) {
	links, err := c.sitelinks(qid)
	if err != nil {
		return nil, err
	}
	for _, lang := range c.Languages {
		title, ok := links[lang+"wiki"]
		if !ok {
			continue
		}
		text, err := c.extract(lang, title)
		if err != nil {
			return nil, err
		}
		if text == "" {
			continue
		}
		pageURL := fmt.Sprintf("https://%s.wikipedia.org/wiki/%s", lang,
			url.PathEscape(strings.ReplaceAll(title, " ", "_")))
		return &Article{Lang: lang, Title: title, URL: pageURL, Extract: text}, nil
	}
	return nil, nil
}

// ArtistArticle finds the article of an artist by its MusicBrainz ID or,
// without one, by name. A name-derived MBID stays inside this plugin: it is
// never handed to Navidrome, so a wrong match cannot reach other agents.
func (c Client) ArtistArticle(mbid, name string) (*Article, error) {
	mbid = strings.ToLower(strings.TrimSpace(mbid))
	if mbid == "" {
		found, err := c.ArtistMBIDByName(name)
		if err != nil {
			return nil, err
		}
		mbid = found
	}
	if !validMBID(mbid) || mbid == variousArtistsMBID {
		return nil, nil
	}
	qid, err := c.itemByProperty(propArtist, mbid)
	if err != nil || qid == "" {
		return nil, err
	}
	if collabParts(name) != nil {
		// Joined credits ("Nas & Blxst") often carry the first artist's
		// MBID: the item must bear the whole name, as label or alias.
		ok, err := c.itemNamed(qid, name)
		if err != nil || !ok {
			return nil, err
		}
	}
	return c.articleForItem(qid)
}

// releaseGroupOf asks MusicBrainz which release group a release belongs to:
// Navidrome passes the release MBID, Wikidata mostly records release groups.
func (c Client) releaseGroupOf(releaseMBID string) (string, error) {
	var res struct {
		ReleaseGroup struct {
			ID string `json:"id"`
		} `json:"release-group"`
	}
	err := c.getJSON(fmt.Sprintf("%s/release/%s?fmt=json&inc=release-groups", musicbrainzAPI, releaseMBID), &res)
	if err != nil {
		return "", err
	}
	if !validMBID(res.ReleaseGroup.ID) {
		return "", nil
	}
	return strings.ToLower(res.ReleaseGroup.ID), nil
}

// AlbumArticle finds the article of an album: by MusicBrainz release ID
// (the release itself, then its release group) or, without one, by title
// and album artist.
func (c Client) AlbumArticle(releaseMBID, title, artist string) (*Article, error) {
	releaseMBID = strings.ToLower(strings.TrimSpace(releaseMBID))
	var qid string
	var err error
	if validMBID(releaseMBID) {
		qid, err = c.albumItemByMBID(releaseMBID)
	} else {
		qid, err = c.albumItemByName(title, artist)
	}
	if err != nil || qid == "" {
		return nil, err
	}
	return c.articleForItem(qid)
}

func (c Client) albumItemByMBID(releaseMBID string) (string, error) {
	qid, err := c.itemByProperty(propRelease, releaseMBID)
	if err != nil || qid != "" {
		return qid, err
	}
	group, err := c.releaseGroupOf(releaseMBID)
	if err != nil || group == "" {
		return "", err
	}
	return c.itemByProperty(propReleaseGroup, group)
}
