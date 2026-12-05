# PostgreSQL 16 with PostGIS and pgvector.
#
# Everything comes from the PostgreSQL apt repository in one install, and the
# server package (postgresql-16) is upgraded in the same step, so the server
# and both extensions are always built for the same minor version. Mixing a
# server from one image with extensions from the repository fails with errors
# like "undefined symbol: heap_datum_check".
FROM postgres:16-bookworm
RUN apt-get update \
 && apt-get install -y --no-install-recommends \
      postgresql-16 \
      postgresql-16-postgis-3 \
      postgresql-16-postgis-3-scripts \
      postgresql-16-pgvector \
 && rm -rf /var/lib/apt/lists/*
