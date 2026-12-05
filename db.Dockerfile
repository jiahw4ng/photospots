# PostgreSQL 16 with pgvector (for CLIP embeddings) and PostGIS.
# Starts from the pgvector image (current Debian) and adds PostGIS from the
# PostgreSQL apt repository. The postgis/postgis:16-3.4 image is on Debian
# bullseye, which that repository no longer serves.
FROM pgvector/pgvector:0.8.0-pg16
RUN apt-get update \
 && apt-get install -y --no-install-recommends postgresql-16-postgis-3 postgresql-16-postgis-3-scripts \
 && rm -rf /var/lib/apt/lists/*
