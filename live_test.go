//go:build live

package main

import (
	"io"
	"net/http"
	"testing"
	"time"
)

// Real requests against Wikidata, MusicBrainz and Wikipedia, one per
// second: go test -tags live -run Live -v ./
func liveGet(u string) (int, []byte, error) {
	time.Sleep(1100 * time.Millisecond)
	req, _ := http.NewRequest("GET", u, nil)
	req.Header.Set("User-Agent", userAgent)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	return resp.StatusCode, b, err
}

func TestLive(t *testing.T) {
	c := Client{Get: liveGet, Languages: []string{"it", "en"}}
	for _, mbid := range []string{"2119beb8-6ac5-4f21-82a4-b831c90c0024", "60889737-6f73-415e-ba20-5040498512b4"} {
		a, err := c.ArtistArticle(mbid, "")
		t.Logf("artist %s: %v %+v", mbid, err, short(a))
	}
	// Artist name -> library albums; the last one is a namesake test: the
	// albums are not by the famous artist of that name.
	for _, x := range []struct {
		name   string
		albums []string
	}{
		{"Metallica", []string{"Kill 'Em All", "Master Of Puppets (Remastered)"}},
		{"Lisa Hannigan", []string{"Passenger", "Sea Sew"}},
		{"Fabrizio De André", []string{"La buona novella"}},
		{"The Beatles", []string{"Abbey Road (Remastered 2009)"}},
		{"Deftones", []string{"White Pony"}},
		{"Metallica", []string{"Songs From The Garage Demo"}},
	} {
		named := c
		named.Albums = library(x.albums...)
		m, err := named.ArtistMBIDByName(x.name)
		t.Logf("mbid %q %v: %q %v", x.name, x.albums, m, err)
	}
	for _, al := range [][2]string{{"Master Of Puppets (Remastered)", "Metallica"}, {"Anima latina", "Lucio Battisti"}, {"O", "Damien Rice"}, {"Nevermind", "Nirvana"}, {"Kill 'Em All", "Metallica"}, {"Passenger", "Lisa Hannigan"}} {
		a, err := c.AlbumArticle("", al[0], al[1])
		t.Logf("album %v: %v %+v", al, err, short(a))
	}
}

func short(a *Article) any {
	if a == nil {
		return nil
	}
	e := []rune(a.Extract)
	if len(e) > 90 {
		e = e[:90]
	}
	return map[string]string{"lang": a.Lang, "url": a.URL, "text": string(e)}
}
