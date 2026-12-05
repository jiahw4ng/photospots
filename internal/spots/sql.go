package spots

// The aggregate queries run by replaceSpots once photos point at their new spots.

// A spot's share of a genre is the fraction of its photographers with at
// least one photo scoring above that genre's threshold.
const spotGenresSQL = `
INSERT INTO spot_genres (spot_id, genre_id, share)
SELECT p.spot_id, pg.genre_id, count(DISTINCT p.photographer)::real / s.photographer_count
FROM photos p
JOIN photo_genres pg ON pg.source = p.source AND pg.source_id = p.source_id
JOIN genres g ON g.id = pg.genre_id AND g.kind = 'genre' AND pg.score >= g.threshold
JOIN spots s ON s.id = p.spot_id
WHERE p.spot_id IN (SELECT spot_id FROM spot_geo)
GROUP BY p.spot_id, pg.genre_id, s.photographer_count`

// Histograms count distinct photographers per bucket, not photos, for the
// same reason clustering does. Score v1: log of distinct photographers,
// nudged up by median Flickr views when we have them.
const statsSQL = `
INSERT INTO spots (id, geom, radius_m, photo_count, photographer_count, score,
                   hour_histogram, month_histogram, label, cover_thumb)
SELECT g.spot_id,
       ST_SetSRID(ST_MakePoint(g.lon, g.lat), 4326),
       g.radius,
       s.photo_count,
       s.photographer_count,
       ln(1 + s.photographer_count) * (1 + 0.1 * ln(1 + coalesce(s.median_views, 0))),
       (SELECT array_agg(coalesce(x.n, 0) ORDER BY h)
          FROM generate_series(0, 23) h
          LEFT JOIN (SELECT taken_hour, count(DISTINCT photographer) n FROM photos
                     WHERE spot_id = g.spot_id GROUP BY 1) x ON x.taken_hour = h),
       (SELECT array_agg(coalesce(x.n, 0) ORDER BY m)
          FROM generate_series(1, 12) m
          LEFT JOIN (SELECT taken_month, count(DISTINCT photographer) n FROM photos
                     WHERE spot_id = g.spot_id GROUP BY 1) x ON x.taken_month = m),
       coalesce(c.label, ''),
       coalesce(c.cover, '')
FROM spot_geo g
JOIN LATERAL (
    SELECT count(*) AS photo_count,
           count(DISTINCT photographer) AS photographer_count,
           percentile_cont(0.5) WITHIN GROUP (ORDER BY views) AS median_views
    FROM photos WHERE spot_id = g.spot_id
) s ON true
LEFT JOIN LATERAL (
    SELECT p.thumb_url AS cover,
           trim(regexp_replace(p.title, '\s*(\(\d+\)|- panoramio|\.\w{3,4})\s*$', '', 'i')) AS label
    FROM photos p WHERE p.spot_id = g.spot_id AND p.thumb_url <> ''
    ORDER BY p.quality DESC NULLS LAST, p.views DESC NULLS LAST, md5(p.source_id)
    LIMIT 1
) c ON true`
