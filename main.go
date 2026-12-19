// Navidrome metadata agent: artist biographies and album descriptions from
// Wikipedia, Italian first with English as fallback, resolved through the
// MusicBrainz identifiers on Wikidata; without an identifier, by an exact and
// unique label match on Wikidata confirmed by a second fact (see names.go).
//
// Build: tinygo build -o plugin.wasm -target wasip1 -buildmode=c-shared .
package main

import (
	"encoding/json"
	"errors"
	"net/url"
	"time"

	"github.com/navidrome/navidrome/plugins/pdk/go/host"
	"github.com/navidrome/navidrome/plugins/pdk/go/metadata"
	"github.com/navidrome/navidrome/plugins/pdk/go/pdk"
)

// Wikimedia and MusicBrainz ask automated clients for a User-Agent with a
// contact; without one Wikimedia allows only 10 requests per minute.
const userAgent = "navidrome-wikipedia-it-bot/0.3.1 (https://github.com/luigibarretta/navidrome-wikipedia-it)"

// budget bounds one call. Navidrome gives the whole artist refresh 15 s, two
// calls at a time (biography and URL each run their own lookup, then
// images and similar artists), so one call must leave room for the rest.
const budget = 6 * time.Second

type plugin struct{}

func init() {
	metadata.Register(&plugin{})
}

var (
	_ metadata.ArtistURLProvider       = (*plugin)(nil)
	_ metadata.ArtistBiographyProvider = (*plugin)(nil)
	_ metadata.AlbumInfoProvider       = (*plugin)(nil)
)

func hostGet(rawURL string) (int, []byte, error) {
	resp, err := host.HTTPSend(host.HTTPRequest{
		Method:    "GET",
		URL:       rawURL,
		Headers:   map[string]string{"Accept": "application/json", "User-Agent": userAgent},
		TimeoutMs: 2500,
	})
	if err != nil {
		return 0, nil, err
	}
	return int(resp.StatusCode), resp.Body, nil
}

func client() Client {
	raw, _ := pdk.GetConfig("languages")
	return Client{Get: hostGet, Languages: Languages(raw), Now: time.Now, Deadline: time.Now().Add(budget)}
}

// artistClient adds the artist's library albums, read through Navidrome's
// Subsonic API as the first user the plugin was granted (manifest
// permissions "subsonicapi" and "users"). Without a granted user the
// lookup by name is off.
func artistClient(artistID string) Client {
	c := client()
	if artistID != "" {
		c.Albums = func() ([]string, error) { return libraryAlbums(artistID) }
	}
	return c
}

// subsonic calls Navidrome's Subsonic API as the first granted user.
func subsonic(method string, q url.Values, target any) error {
	users, err := host.UsersGetUsers()
	if err != nil {
		return err
	}
	if len(users) == 0 {
		return errors.New("no Navidrome user granted to the plugin")
	}
	q.Set("u", users[0].UserName)
	q.Set("f", "json")
	raw, err := host.SubsonicAPICall(method + "?" + q.Encode())
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(raw), target)
}

// libraryArtist tells whether name is exactly the name of a library artist.
func libraryArtist(name string) (bool, error) {
	q := url.Values{}
	q.Set("query", name)
	q.Set("artistCount", "20")
	q.Set("albumCount", "0")
	q.Set("songCount", "0")
	var res struct {
		Response struct {
			Status string `json:"status"`
			Result struct {
				Artist []struct {
					Name string `json:"name"`
				} `json:"artist"`
			} `json:"searchResult3"`
		} `json:"subsonic-response"`
	}
	if err := subsonic("search3", q, &res); err != nil {
		return false, err
	}
	if res.Response.Status != "ok" {
		return false, errors.New("search3: status " + res.Response.Status)
	}
	for _, a := range res.Response.Result.Artist {
		if normalize(a.Name) == normalize(name) {
			return true, nil
		}
	}
	return false, nil
}

func libraryAlbums(artistID string) ([]string, error) {
	q := url.Values{}
	q.Set("id", artistID)
	var res struct {
		Response struct {
			Status string `json:"status"`
			Artist struct {
				Album []struct {
					Name string `json:"name"`
				} `json:"album"`
			} `json:"artist"`
		} `json:"subsonic-response"`
	}
	if err := subsonic("getArtist", q, &res); err != nil {
		return nil, err
	}
	if res.Response.Status != "ok" {
		return nil, errors.New("getArtist: status " + res.Response.Status)
	}
	var out []string
	for _, a := range res.Response.Artist.Album {
		out = append(out, a.Name)
	}
	return out, nil
}

func (*plugin) GetArtistURL(in metadata.ArtistRequest) (*metadata.ArtistURLResponse, error) {
	a, err := artistClient(in.ID).ArtistArticle(in.MBID, in.Name)
	if err != nil || a == nil {
		return nil, err
	}
	return &metadata.ArtistURLResponse{URL: a.URL}, nil
}

func (*plugin) GetArtistBiography(in metadata.ArtistRequest) (*metadata.ArtistBiographyResponse, error) {
	c := artistClient(in.ID)
	a, err := c.ArtistArticle(in.MBID, in.Name)
	bio := ""
	if err == nil {
		bio = Format(a)
	}
	if bio == "" {
		// No page for the whole name (or Wikimedia unavailable): a
		// collaboration of library artists gets a true line rather than
		// another act's biography from the next agent.
		collab, cerr := CollabBiography(in.Name, c.Languages, libraryArtist)
		if cerr == nil && collab != "" {
			return &metadata.ArtistBiographyResponse{Biography: collab}, nil
		}
		if err == nil {
			err = cerr
		}
	}
	if err != nil || bio == "" {
		return nil, err
	}
	return &metadata.ArtistBiographyResponse{Biography: bio}, nil
}

// GetAlbumInfo returns nil without a description: any non-nil answer counts
// as found in Navidrome and would hide the next agent's album info.
func (*plugin) GetAlbumInfo(in metadata.AlbumRequest) (*metadata.AlbumInfoResponse, error) {
	a, err := client().AlbumArticle(in.MBID, in.Name, in.Artist)
	if err != nil || a == nil {
		return nil, err
	}
	desc := Format(a)
	if desc == "" {
		return nil, nil
	}
	return &metadata.AlbumInfoResponse{Name: in.Name, MBID: in.MBID, Description: desc, URL: a.URL}, nil
}

func main() {}
