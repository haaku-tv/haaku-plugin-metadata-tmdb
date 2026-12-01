# haaku-plugin-metadata-tmdb

TMDB as a metadata plugin for [haaku](https://github.com/haaku-tv/haaku).

haaku does not link a metadata client. It spawns a plugin, hands it the
owner's configuration over gRPC, and asks it about titles. This repository is
that plugin for The Movie Database: it speaks
`haaku.plugin.v1.MetadataProvider`, `ImageResolver` and `Plugin`, and it is
the only place TMDB's field names, endpoints and image CDN appear.

## What it answers

| Contract call | TMDB |
| --- | --- |
| `Search` | `/search/multi`, `/search/movie`, `/search/tv`, `/find/{id}` |
| `GetMetadata` | `/movie/{id}` or `/tv/{id}` with credits, videos, images and release dates or content ratings appended |
| `GetPersonDetail` | `/person/{id}` |
| `GetSeasons` | the season list on `/tv/{id}` |
| `GetEpisodes` | `/tv/{id}/season/{n}` |
| `GetImages` | `/movie/{id}/images`, `/tv/{id}/images`, `/tv/{id}/season/{n}/images`, `/person/{id}/images` |
| `GetList` | `now_playing`, `upcoming`, `on_the_air`, `popular`, `top_rated`, `trending`, `discover`, `collection`, `similar`, `recommendations` |
| `GetWatchProviders` | `/movie/{id}/watch/providers`, `/tv/{id}/watch/providers` |
| `ResolveImageURL(s)` | `https://image.tmdb.org/t/p/<size><path>` |

Artwork travels as TMDB **paths**, never CDN URLs. Only `ResolveImageURL`
turns one into a URL, at a semantic size (`card` 342px, `featured` 780px,
`large` 1280px, `full`/`original` original). An unknown variant degrades to the
nearest supported size instead of failing.

## Configuration

The plugin needs a TMDB API key (a v3 key or a v4 read access token). It is
declared in the manifest's `global_config_schema` as a `secret`, so the host
collects it and delivers it in `Configure`:

```json
{
  "key": "api_key",
  "label": "TMDB API key",
  "type": "secret",
  "required": true
}
```

The key is kept in memory for the life of the plugin process. It is **never**
read from the environment, never written to disk, never put in a URL, and
redacted from every error string this plugin returns. `configuration_check` is
`true`: the host can call `CheckConfiguration`, which spends one
`GET /configuration` and reports the HTTP status — never the key.

A metadata call made before `Configure` fails with
`FailedPrecondition: plugin is not configured` rather than an empty answer, so
a misconfigured install is named instead of looking like a title TMDB lacks.
`ResolveImageURL`/`ResolveImageURLs` are the exception: they are pure string
work and answer without a key.

## Attribution

This product uses the TMDB API but is not endorsed or certified by TMDB.

## Build and test

Go 1.26 or newer.

```sh
go build ./...                 # build the package tree
go build -o haaku-plugin-metadata-tmdb .   # the plugin binary the host spawns
go test ./...                  # unit and process-level tests, no network
```

The tests run against `httptest` servers that mirror TMDB's routes and serve
committed fixtures from `provider/testdata/`, so `go test ./...` needs no API
key and makes no outbound request.

During development `go.mod` points at a local haaku worktree:

```
replace github.com/haaku-tv/haaku => /opt/data/dev/wt/mph-int
```

A release pins a tag instead (`require github.com/haaku-tv/haaku vX.Y.Z`, no
`replace`), because a plugin built against a moving worktree cannot be
reproduced.

## License

GPL-3.0-only. See [LICENSE](LICENSE).
