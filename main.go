// Navidrome metadata agent: artist biographies and album descriptions from
// Wikipedia, Italian first with English as fallback, resolved through the
// MusicBrainz identifiers on Wikidata. Pages are never matched by name.
//
// Build: tinygo build -o plugin.wasm -target wasip1 -buildmode=c-shared .
package main

import (
	"github.com/navidrome/navidrome/plugins/pdk/go/host"
	"github.com/navidrome/navidrome/plugins/pdk/go/metadata"
	"github.com/navidrome/navidrome/plugins/pdk/go/pdk"
)

// Wikimedia asks automated clients for a descriptive User-Agent.
const userAgent = "navidrome-wikipedia-it/0.1 (self-hosted Navidrome metadata plugin)"

type plugin struct{}

func init() {
	metadata.Register(&plugin{})
}

var (
	_ metadata.ArtistMBIDProvider      = (*plugin)(nil)
	_ metadata.ArtistURLProvider       = (*plugin)(nil)
	_ metadata.ArtistBiographyProvider = (*plugin)(nil)
	_ metadata.AlbumInfoProvider       = (*plugin)(nil)
)

func hostGet(rawURL string) (int, []byte, error) {
	resp, err := host.HTTPSend(host.HTTPRequest{
		Method:    "GET",
		URL:       rawURL,
		Headers:   map[string]string{"Accept": "application/json", "User-Agent": userAgent},
		TimeoutMs: 4000,
	})
	if err != nil {
		return 0, nil, err
	}
	return int(resp.StatusCode), resp.Body, nil
}

func client() Client {
	raw, _ := pdk.GetConfig("languages")
	return Client{Get: hostGet, Languages: Languages(raw)}
}

// GetArtistMBID lets Navidrome pass an MBID to the biography and URL calls
// (and to the other agents) for artists whose files carry no MusicBrainz tag.
func (*plugin) GetArtistMBID(in metadata.ArtistMBIDRequest) (*metadata.ArtistMBIDResponse, error) {
	mbid, err := client().ArtistMBIDByName(in.Name)
	if err != nil || mbid == "" {
		return nil, err
	}
	return &metadata.ArtistMBIDResponse{MBID: mbid}, nil
}

func (*plugin) GetArtistURL(in metadata.ArtistRequest) (*metadata.ArtistURLResponse, error) {
	a, err := client().ArtistArticle(in.MBID)
	if err != nil || a == nil {
		return nil, err
	}
	return &metadata.ArtistURLResponse{URL: a.URL}, nil
}

func (*plugin) GetArtistBiography(in metadata.ArtistRequest) (*metadata.ArtistBiographyResponse, error) {
	bio := ""
	a, err := client().ArtistArticle(in.MBID)
	if err == nil {
		bio = Format(a)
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
