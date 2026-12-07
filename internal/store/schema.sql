-- Applied by `photospots migrate`. Every statement is idempotent.
CREATE EXTENSION IF NOT EXISTS postgis;
-- Brings an existing database up to the PostGIS version installed in the image
-- (no-op when already current).
ALTER EXTENSION postgis UPDATE;
CREATE EXTENSION IF NOT EXISTS vector;

-- Spots are rebuilt from scratch by every `photospots cluster` run.
CREATE TABLE IF NOT EXISTS spots (
    id                 integer PRIMARY KEY,
    geom               geometry(Point, 4326) NOT NULL,
    radius_m           real    NOT NULL,
    photo_count        integer NOT NULL,
    photographer_count integer NOT NULL,
    score              real    NOT NULL,
    hour_histogram     integer[] NOT NULL,       -- 24 buckets, local hour
    month_histogram    integer[] NOT NULL,       -- 12 buckets
    label              text    NOT NULL DEFAULT '',
    cover_thumb        text    NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS spots_geom_idx ON spots USING gist (geom);

-- Map clusters: at each zoom level from 10 to 16, nearby spots are grouped
-- into one node, drawn as one bubble. Each level's nodes nest inside the
-- next coarser level's, so the nodes form a tree. Rebuilt with the spots.
CREATE TABLE IF NOT EXISTS spot_nodes (
    id   integer  PRIMARY KEY,
    zoom smallint NOT NULL,
    geom geometry(Point, 4326) NOT NULL          -- position when built; the API places bubbles itself
);
CREATE INDEX IF NOT EXISTS spot_nodes_geom_idx ON spot_nodes USING gist (geom);
CREATE INDEX IF NOT EXISTS spot_nodes_zoom_idx ON spot_nodes (zoom);

-- The node each spot is in at each zoom level. This holds the whole tree:
-- a node's parent is the next level's node of any of its spots.
CREATE TABLE IF NOT EXISTS spot_ancestors (
    spot_id integer  NOT NULL REFERENCES spots (id) ON DELETE CASCADE,
    zoom    smallint NOT NULL,
    node_id integer  NOT NULL REFERENCES spot_nodes (id) ON DELETE CASCADE,
    PRIMARY KEY (spot_id, zoom)
);
CREATE INDEX IF NOT EXISTS spot_ancestors_node_idx ON spot_ancestors (node_id);


-- One row per photo from any source (Wikimedia Commons, Flickr, ...).
--
-- CLIP tagging (see tagger/): photos start 'pending'; the tagger marks them
-- 'ok' or 'rejected' (not a photo, or the image is gone). 'error' means the
-- thumbnail could not be fetched after several attempts. Only 'ok' photos are
-- clustered or shown. Rejected rows are kept so they are never re-downloaded.
CREATE TABLE IF NOT EXISTS photos (
    source        text        NOT NULL,          -- 'commons' | 'flickr'
    source_id     text        NOT NULL,
    photographer  text        NOT NULL,          -- best guess at the person who took it
    title         text        NOT NULL DEFAULT '',
    taken_local   timestamp,                     -- camera wall-clock time (sources give no zone)
    taken_hour    smallint,                      -- 0-23 local hour, NULL when the source gave a date only
    taken_month   smallint,                      -- 1-12, NULL when unknown
    geom          geometry(Point, 4326) NOT NULL,
    thumb_url     text        NOT NULL DEFAULT '',
    page_url      text        NOT NULL DEFAULT '',
    license       text        NOT NULL DEFAULT '',
    views         integer,                       -- Flickr only
    tags          text[]      NOT NULL DEFAULT '{}',
    fetched_at    timestamptz NOT NULL DEFAULT now(),
    spot_id       integer REFERENCES spots(id) ON DELETE SET NULL DEFERRABLE INITIALLY DEFERRED,
    status        text        NOT NULL DEFAULT 'pending',  -- 'pending' | 'ok' | 'rejected' | 'error'
    reject_reason text,
    quality       real,                          -- LAION aesthetic score, roughly 1-10
    embedding     vector(512),                   -- CLIP ViT-B/32 image embedding, unit length
    tagged_at     timestamptz,
    tag_attempts  integer     NOT NULL DEFAULT 0,
    tag_error     text,
    PRIMARY KEY (source, source_id)
);
CREATE INDEX IF NOT EXISTS photos_geom_idx    ON photos USING gist (geom);
CREATE INDEX IF NOT EXISTS photos_spot_idx    ON photos (spot_id);
CREATE INDEX IF NOT EXISTS photos_pending_idx ON photos (fetched_at) WHERE status = 'pending';
CREATE INDEX IF NOT EXISTS photos_status_idx  ON photos (status);

-- Lets incremental ingests resume from where the last run stopped.
CREATE TABLE IF NOT EXISTS ingest_state (
    key   text PRIMARY KEY,
    value text NOT NULL
);

-- kind 'genre'  : a filter users can pick; a photo has it when score >= threshold.
-- kind 'reject' : a photo scoring >= threshold is rejected (never shown).
-- hidden_by_default: spots dominated by this genre are hidden unless asked for.
-- Edit prompts or thresholds here, then run `tagger --rescore` (no downloads).
CREATE TABLE IF NOT EXISTS genres (
    id                serial PRIMARY KEY,
    slug              text UNIQUE NOT NULL,
    name              text NOT NULL,
    kind              text NOT NULL DEFAULT 'genre' CHECK (kind IN ('genre', 'reject')),
    prompts           text[] NOT NULL,
    threshold         real NOT NULL DEFAULT 0.7,
    hidden_by_default boolean NOT NULL DEFAULT false,
    sort              integer NOT NULL DEFAULT 0
);

-- One row per photo per genre, including low scores, so thresholds can be
-- changed later without re-running CLIP.
CREATE TABLE IF NOT EXISTS photo_genres (
    source    text    NOT NULL,
    source_id text    NOT NULL,
    genre_id  integer NOT NULL REFERENCES genres (id) ON DELETE CASCADE,
    score     real    NOT NULL,
    PRIMARY KEY (source, source_id, genre_id),
    FOREIGN KEY (source, source_id) REFERENCES photos (source, source_id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS photo_genres_genre_idx ON photo_genres (genre_id, score);

-- Share of a spot's photographers with at least one photo in each genre.
-- Rebuilt by `photospots cluster`.
CREATE TABLE IF NOT EXISTS spot_genres (
    spot_id  integer NOT NULL REFERENCES spots (id) ON DELETE CASCADE,
    genre_id integer NOT NULL REFERENCES genres (id) ON DELETE CASCADE,
    share    real    NOT NULL,
    PRIMARY KEY (spot_id, genre_id)
);

-- Spot names from Claude (see internal/label), keyed by a hash of what the
-- model was shown plus the model and prompt version. Spot ids change on every
-- `cluster` run; this lets an unchanged spot keep its name without a new call.
CREATE TABLE IF NOT EXISTS spot_label_cache (
    input_hash text PRIMARY KEY,
    label      text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- Starting genres. ON CONFLICT DO NOTHING keeps any edits you make later.
INSERT INTO genres (slug, name, kind, prompts, threshold, hidden_by_default, sort) VALUES
 ('landscape',   'Landscape',            'genre',  '{"a landscape photo","a scenic view of nature"}', 0.7, false, 10),
 ('cityscape',   'Cityscape / skyline',  'genre',  '{"a city skyline","a cityscape photo","an aerial view of a city"}', 0.7, false, 20),
 ('architecture','Architecture',         'genre',  '{"a photo of a building","architecture photography","a historic building"}', 0.7, false, 30),
 ('street',      'Street',               'genre',  '{"street photography","people walking on a city street"}', 0.7, false, 40),
 ('night',       'Night',                'genre',  '{"a photo taken at night","city lights at night"}', 0.7, false, 50),
 ('sunset',      'Sunset / sunrise',     'genre',  '{"a sunset","a sunrise over the horizon","golden hour light"}', 0.7, false, 60),
 ('nature',      'Nature / parks',       'genre',  '{"a forest","a park with trees","a nature trail"}', 0.7, false, 70),
 ('water',       'Water / beach',        'genre',  '{"a beach","a river","a lake or reservoir","the sea"}', 0.7, false, 80),
 ('wildlife',    'Wildlife / birds',     'genre',  '{"a photo of a bird","a wild animal","wildlife photography"}', 0.7, false, 90),
 ('macro',       'Flowers / macro',      'genre',  '{"a close-up of a flower","macro photography of an insect"}', 0.7, false, 100),
 ('public-art',  'Public art / sculpture','genre', '{"a large outdoor sculpture","a public art installation","a street mural","graffiti art on a wall"}', 0.7, false, 110),
 ('food',        'Food',                 'genre',  '{"a photo of food","a dish on a plate"}', 0.7, false, 120),
 ('portrait',    'People / portrait',    'genre',  '{"a portrait of a person","a group of people posing"}', 0.7, false, 122),
 ('interior',    'Interiors',            'genre',  '{"the inside of a building","an indoor room","a shopping mall interior"}', 0.7, false, 124),
 ('transport',   'Transport',            'genre',  '{"a photo of a public bus","a train at a railway station","a metro train at a platform","an airplane"}', 0.7, true, 130),
 ('not-a-photo', 'Not a photo',          'reject', '{"a screenshot","a map","a scanned document","a diagram","a logo"}', 0.9, false, 900)
ON CONFLICT (slug) DO NOTHING;
