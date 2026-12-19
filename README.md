# navidrome-wikipedia-it

Navidrome metadata agent that fills **artist biographies** and **album
descriptions** from Wikipedia, **Italian first, English as fallback**
(configurable). Every Subsonic client shows them (Wavio, Tempus, the web UI).

It is a sibling of Navidrome's example plugin
[`plugins/examples/wikimedia`](https://github.com/navidrome/navidrome/tree/v0.64.2/plugins/examples/wikimedia),
which only reads the English Wikipedia, covers artists only and falls back to
matching pages by name. This plugin never picks a page by a name alone:
without an MBID, a second fact must agree.

| Call | How the page is found |
|---|---|
| `GetArtistBiography`, `GetArtistURL` | Artist MBID: the only Wikidata item with `P434` = MBID. Without MBID (no MusicBrainz tag in the files): the only Wikidata item that carries `P434` and has the artist name as its it/en/mul label, and that performs (`P175`) a release group whose title is one of the artist's albums in the library (read through Navidrome's Subsonic API) |
| `GetAlbumInfo` | Release MBID: Wikidata `P5813`, else its MusicBrainz release group and `P436`. Without MBID: the only Wikidata item with `P436`, the album title as label (edition brackets such as "(Remastered 2009)" or "[Deluxe Edition]" stripped; "(Live)", "(Live Version)", "(Taylor's Version)" kept) and a `P175` performer labelled as the album artist; singles and songs (`P31`) never describe an album, so a library single gets no page |

The page is the item's `itwiki` sitelink, else `enwiki`. A search whose hits
fill a whole page counts as ambiguous. A name-derived MBID never leaves the
plugin (no `GetArtistMBID`), so a wrong match cannot reach other agents.

Anything ambiguous is a miss, and the next agent in `ND_AGENTS` answers: a
wrong biography is worse than none. Text is the page introduction, HTML-escaped,
paragraphs as `<br/><br/>`, at most 2500 characters, followed by a link that
carries the CC BY-SA 4.0 attribution.

## Configuration

| Key | Default | Meaning |
|---|---|---|
| `languages` | `it,en` | Wikipedia editions in order of preference |

Enable it ahead of the other agents, so its descriptions win and its misses
fall through:

```
ND_AGENTS=wikipedia-it,apple-music,deezer,listenbrainz
```

## Collaborations

Joined credits such as "Elton John & Dua Lipa" are separate artists in
Navidrome, and the next agents may give them another act's biography (Apple
Music gave "Little Simz, Little Dragon" the Gorillaz one). When a name splits
on `,` `;` `&` `+` `/` `and` `e` `y` `et` `und` `with` `duet with` `con`
`feat.` `ft.` `x` `vs.` `meets` `pres.` (also inside brackets) and Wikipedia has
no page for the whole name, or Wikimedia is unavailable, a name with at least one part that is a library
artist gets "Collaborazione tra A e B" instead. Such names also often carry
the first artist's MBID: the MBID counts only if the Wikidata item bears the
whole name as label or alias (`&`, `and`, `e`, `+` count as the same word), so "Nas & Blxst" never gets the Nas page while
"Earth, Wind & Fire" keeps its own.

## Permissions

`http` for the hosts below; `subsonicapi` and `users` to read an artist's
album titles (`getArtist`) for the name check. Grant the plugin one user
(`navidrome plugin edit wikipedia-it --users <name>`); without a granted user
artists are matched by MBID only.

## Network

Only `www.wikidata.org`, `*.wikipedia.org` and `musicbrainz.org`, with a
User-Agent that names this repository as contact (Wikimedia allows 10
requests per minute without a contact, 200 with one). A Wikimedia 429/503, or a
`maxlag`/`ratelimited` error sent with status 200, is returned to Navidrome as `agent(retry_later:600)`, which parks the agent
instead of caching an empty result; a MusicBrainz 503 is a plain error, so
the next agent answers. Each request times out at 2.5 s, each call stops
after 6 s, inside Navidrome's 15 s artist refresh, which also runs the URL,
image and similar-artist calls.

## Build and test

```
./build.sh                 # TinyGo in Docker, writes dist/wikipedia-it.ndp
docker run --rm -v "$PWD:/src" -w /src golang:1.25 go test ./
docker run --rm -v "$PWD:/src" -w /src golang:1.25 go test -tags live -run Live -v ./   # real requests
```

The plugin ID is the file name, so the package must stay `wikipedia-it.ndp`.

## Vendored code

`third_party/navidrome-pdk` is Navidrome's Go plugin development kit
(`plugins/pdk/go`), unmodified, from tag `v0.64.2`
(`101145742f4762164202cb4858c9126258bdc463`). It is GPL-3.0 like Navidrome,
and so is this plugin.
