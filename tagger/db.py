"""The tagger's reads and writes to the photos and photo_genres tables."""

import psycopg
from pgvector.psycopg import register_vector

MAX_ATTEMPTS = 3

Key = tuple[str, str]  # (source, source_id)


def connect(url: str):
    conn = psycopg.connect(url)
    register_vector(conn)
    return conn


def counts(conn) -> dict[str, int]:
    """Photos per status."""
    return dict(conn.execute("SELECT status, count(*) FROM photos GROUP BY status").fetchall())


def pending(conn, size: int, skip: set[Key]) -> list[tuple]:
    """Up to size pending photos (source, source_id, thumb_url, title), oldest first, not in skip."""
    rows = conn.execute(
        """SELECT source, source_id, thumb_url, title FROM photos
           WHERE status = 'pending' ORDER BY fetched_at, source_id LIMIT %s""",
        (size + len(skip),),
    ).fetchall()
    return [r for r in rows if (r[0], r[1]) not in skip][:size]


def save(conn, key: Key, status, reason, quality, emb, genre_scores, genres) -> None:
    """Stores a tagged photo and all its genre scores."""
    source, source_id = key
    conn.execute(
        """UPDATE photos SET status = %s, reject_reason = %s, quality = %s, embedding = %s,
                  tagged_at = now(), tag_error = NULL
           WHERE source = %s AND source_id = %s""",
        (status, reason, quality, emb, source, source_id),
    )
    with conn.cursor() as cur:
        cur.executemany(
            """INSERT INTO photo_genres (source, source_id, genre_id, score) VALUES (%s, %s, %s, %s)
               ON CONFLICT (source, source_id, genre_id) DO UPDATE SET score = EXCLUDED.score""",
            [(source, source_id, g.id, float(s)) for g, s in zip(genres, genre_scores)],
        )


def reject_without_image(conn, key: Key, reason: str) -> None:
    conn.execute(
        """UPDATE photos SET status = 'rejected', reject_reason = %s, tagged_at = now(), tag_error = NULL
           WHERE source = %s AND source_id = %s""",
        (reason, *key),
    )


def fail(conn, key: Key, error: str) -> str:
    """Record a failed attempt; after MAX_ATTEMPTS the photo is marked 'error'."""
    row = conn.execute(
        """UPDATE photos SET tag_attempts = tag_attempts + 1, tag_error = %s,
                  status = CASE WHEN tag_attempts + 1 >= %s THEN 'error' ELSE status END
           WHERE source = %s AND source_id = %s RETURNING tag_attempts, status""",
        (error, MAX_ATTEMPTS, *key),
    ).fetchone()
    return f"attempt {row[0]}/{MAX_ATTEMPTS}" + (
        ", giving up (status error)" if row[1] == "error" else ", will retry next run"
    )


def retry_errors(conn) -> int:
    """Moves photos that ran out of attempts back to pending."""
    n = conn.execute("UPDATE photos SET status = 'pending', tag_attempts = 0 WHERE status = 'error'").rowcount
    conn.commit()
    return n


# Rejections the stored embedding can't overturn: there was no image to embed.
_RESCORABLE = """embedding IS NOT NULL
    AND (status = 'ok' OR (status = 'rejected' AND reject_reason !~ '^(image gone|unreadable|no thumbnail)'))"""


def tagged(conn, batch_size: int):
    """Yields batches of (source, source_id, status, reject_reason, quality, embedding) for rescoring.

    Uses a server-side cursor so the embeddings aren't all loaded at once."""
    with conn.cursor(name="emb") as cur:
        cur.itersize = batch_size
        cur.execute(
            f"SELECT source, source_id, status, reject_reason, quality, embedding FROM photos WHERE {_RESCORABLE}"
        )
        while batch := cur.fetchmany(batch_size):
            yield batch
