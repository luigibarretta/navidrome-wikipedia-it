# navidrome-wikipedia-it

Navidrome metadata agent that fills **artist biographies** and **album
descriptions** from Wikipedia, **Italian first, English as fallback**
(configurable). Every Subsonic client shows them (Wavio, Tempus, the web UI).

It is a sibling of Navidrome's example plugin
[`plugins/examples/wikimedia`](https://github.com/navidrome/navidrome/tree/v0.64.2/plugins/examples/wikimedia),
which only reads the English Wikipedia, covers artists only and falls back to
matching pages by name. This plugin never picks a page by name alone:

| Call | How the page is found |
|---|---|
| `GetArtistMBID` | Artist without MusicBrainz tag: MusicBrainz search, exact (normalised) name with score 100; namesakes only when exactly one has a Wikidata item |
| `GetArtistBiography`, `GetArtistURL` | Wikidata item with `P434` = artist MBID (exactly one), then its `itwiki`/`enwiki` sitelink |
| `GetAlbumInfo` | Release MBID: Wikidata `P5813`, else its MusicBrainz release group and `P436`. Without MBID: MusicBrainz release-group search on title (edition suffixes such as "(Remastered)" stripped) **and** album artist, then a single Wikidata item |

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

## Network

Only `www.wikidata.org`, `*.wikipedia.org` and `musicbrainz.org`, with a
descriptive User-Agent. MusicBrainz allows one request per second: a 429/503
answer is returned to Navidrome as `agent(retry_later:600)`, which parks the
agent instead of caching an empty result.

## Build and test

```
./build.sh                 # TinyGo in Docker, writes dist/wikipedia-it.ndp
docker run --rm -v "$PWD:/src" -w /src golang:1.25 go test ./
```

The plugin ID is the file name, so the package must stay `wikipedia-it.ndp`.

## Vendored code

`third_party/navidrome-pdk` is Navidrome's Go plugin development kit
(`plugins/pdk/go`), unmodified, from tag `v0.64.2`
(`101145742f4762164202cb4858c9126258bdc463`). It is GPL-3.0 like Navidrome,
and so is this plugin.
