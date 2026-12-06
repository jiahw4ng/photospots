# photospots

Finds good photography spots from where people actually take photos.
It pulls geotagged photos from Wikimedia Commons and Flickr, groups them into
spots, and serves a map that shows each spot's best time of day, best months
and today's golden and blue hours.

## How it works

```
ingest-commons / ingest-flickr  ->  photos table, status 'pending'
tagger (Python + CLIP)          ->  'ok' or 'rejected', quality score, genre scores, CLIP embedding
cluster                         ->  spots + spot genres from 'ok' photos (rebuilt each run)
serve                           ->  JSON API + map page; reads only the database
```

- **Spots are ranked by distinct photographers, not photo count.** Each
  photographer counts once per 20 m cell, so one person's 400 balcony shots
  cannot create a spot. Histograms count photographers too.
- **Clustering** is DBSCAN (`internal/cluster`) with one change: clusters
  wider than 200 m are re-clustered with half the radius. This stops busy
  areas like Marina Bay from chaining into one blob.
- **Tagging** (`tagger/`) downloads each thumbnail once, runs CLIP, and stores
  only numbers: a quality score (LAION aesthetic predictor, about 1-10), a
  0-1 score for every genre, and the CLIP embedding. Non-photos (maps,
  screenshots, documents) are marked `rejected` and never shown; the row is
  kept so they are not downloaded again. Galleries and cover photos are
  ordered by quality. Spots mostly of transport are hidden unless asked for.
- **No external API calls per request.** Ingests run on a schedule; sun
  times are computed locally.

## Run it with Docker (easiest)

```bash
docker compose up -d --build                        # database + web server
docker compose run --rm app ingest-commons          # import Singapore photos (slow-ish, polite pace)
docker compose run --rm tagger                      # CLIP: reject non-photos, quality, genres
docker compose run --rm app cluster                 # build spots
```

Open http://localhost:8080. After each import, run the tagger and then `cluster`:
new photos stay hidden until they are tagged.

`ingest-commons` saves progress as it goes. If it stops (Ctrl-C, network error), run it
again and it skips areas already finished. Use `-fresh` to start over and pick up new uploads.
For Flickr, put `FLICKR_API_KEY=...` in a `.env` file next to `docker-compose.yml`,
then `docker compose run --rm app ingest-flickr`.

`cluster` names each spot with Claude Haiku from its photos' titles (a bus
registration or a species name is not a useful spot name). Put
`ANTHROPIC_API_KEY=...` in the same `.env` file. Names are cached by what the
model was shown, so re-clustering only asks about spots that changed. Without a
key, or with `cluster -names=false`, spots are labelled with a photo title.

## Tagging

`docker compose run --rm tagger` tags every pending photo and exits. The first
run downloads the models (about 600 MB) into a Docker volume. Each photo gets
three log lines, and progress with an ETA is logged after each batch:

```
05:20:17 INFO  commons/123 downloaded 48 KB in 0.31s  'Lau Pa Sat aerial view'
05:20:17 INFO  commons/123 processed in 0.05s
05:20:17 INFO  commons/123 OK quality 5.2/10 genres: architecture 0.91, cityscape 0.78
05:20:18 INFO  commons/456 REJECTED (not-a-photo 0.94) quality 2.1
05:20:18 INFO  -- batch done: this run 32 photos (30 ok, 2 rejected, 0 failed) | 3.1 photos/s | 4120 still pending, ETA 22m08s
```

Useful options (put them after `tagger`):

| Option | What it does |
|---|---|
| `--limit 50` | Stop after 50 photos, for trying it out |
| `--log-file /logs/tagger.log` | Also write the log to `./logs/tagger.log` on your machine |
| `--delay 0.5` | Seconds between thumbnail downloads (default 0.25) |
| `--rescore` | Re-apply genre prompts and thresholds from the database. No downloads; seconds, not hours |
| `--retry-errors` | Retry photos whose thumbnail failed to download 3 times |

Ctrl-C is safe: finished batches are saved and the next run continues.

### Tuning genres

Genres, their prompts and thresholds live in the `genres` table. Change them
with SQL, then run `--rescore` and `cluster`. For example, to make the
"not a photo" filter stricter, or to see a photo's scores:

```bash
docker compose exec db psql -U spots -d photospots -c "UPDATE genres SET threshold = 0.95 WHERE slug = 'not-a-photo'"
docker compose run --rm tagger --rescore && docker compose run --rm app cluster

docker compose exec db psql -U spots -d photospots -c "SELECT g.slug, round(pg.score::numeric, 2) FROM photo_genres pg JOIN genres g ON g.id = pg.genre_id WHERE pg.source = 'commons' AND pg.source_id = '123' ORDER BY pg.score DESC"
```

A photo has a genre when its score is at least the threshold (default 0.7).
A spot has a genre when at least 25% of its photographers shot it.

## Run it without Docker

Needs Go 1.25+, PostgreSQL with PostGIS and pgvector, and Python 3.10+ for the tagger.

```bash
createdb photospots && psql photospots -c 'CREATE EXTENSION postgis' -c 'CREATE EXTENSION vector'
export DATABASE_URL=postgres://localhost/photospots   # default: postgres://spots:spots@localhost:5432/photospots
go build -o bin/photospots ./cmd/photospots

bin/photospots ingest-commons           # Singapore, no key needed
FLICKR_API_KEY=... bin/photospots ingest-flickr
python tagger/tagger.py                 # needs: pip install torch torchvision --index-url https://download.pytorch.org/whl/cpu
                                        #        pip install -r tagger/requirements.txt
bin/photospots cluster
bin/photospots serve                    # http://localhost:8080
```

`ingest-flickr` resumes where the last run stopped, so running it daily only
fetches new uploads. Get a key at https://www.flickr.com/services/apps/create/
(non-commercial keys are free; charging money needs a commercial key).

## Frontend

The map is a React app in `web/` (Vite, MUI, TanStack Query, react-leaflet).
`make build` and the Docker image build it into `internal/api/web/dist`, and
the Go binary embeds it and serves it at `/` next to the API.

`make help` lists every command, grouped into backend (`go-`), frontend
(`web-`) and Python (`py-`). Run `make go-tools py-tools` once, then
`make fmt` formats everything and `make check` lints and tests; CI fails on
unformatted code.

For development, start the API (`make up` or `make go-serve`), then run
`make web-dev` and open http://localhost:5173. Vite reloads on every edit and
forwards `/api` requests to the Go server on :8080.

## API

| Endpoint | Purpose |
|---|---|
| `GET /api/spots?bbox=minLon,minLat,maxLon,maxLat` | Spots in a map view, best first |
| `GET /api/spots?lat=&lon=&radius_km=5` | Spots near a point, with distance |
| `GET /api/spots/{id}?genre=` | One spot, its 24 best photos (one per photographer, by quality; photos in `genre` first), today's sun times |
| `GET /api/genres` | Genres with how many spots have each |
| `GET /api/sun?lat=&lon=&date=YYYY-MM-DD` | Golden and blue hours |
| `GET /healthz` | Liveness check |

All list endpoints take `min_photographers` (default 3), `limit`, `genre=<slug>`
and `include_hidden=1` (show spots that are mostly transport).

Routing uses [chi](https://github.com/go-chi/chi). Every request is logged
(method, path, status, size, duration, request ID); `/api` requests time out
after 15 s; responses are gzipped; errors are JSON `{"error": "..."}`.

## Attribution

Every photo links to its source page with photographer and licence. Images
are loaded from Wikimedia's and Flickr's servers, not re-hosted.

## Trying CLIP on single images

`tools/clip_test.py` tags a few images without touching the database. Note it
uses competing genre scores and LAION's CLIP weights; the real tagger scores
genres independently and uses OpenAI's weights (needed for the quality model).

```bash
python3 -m venv .venv
.venv/bin/pip install torch torchvision --index-url https://download.pytorch.org/whl/cpu   # install together so versions match
.venv/bin/pip install open_clip_torch pillow
.venv/bin/python tools/clip_test.py some-photo.jpg
```

To try it on 20 random photos from your database:

```bash
docker compose exec -T db psql -U spots -d photospots -tA \
  -c "SELECT thumb_url FROM photos WHERE thumb_url <> '' ORDER BY random() LIMIT 20" \
  | .venv/bin/python tools/clip_test.py -
```
