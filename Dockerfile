FROM node:24 AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
# Writes to /src/internal/api/web/dist (vite.config.ts build.outDir).
RUN npm run build

FROM golang:1.25 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/internal/api/web/dist ./internal/api/web/dist
RUN CGO_ENABLED=0 go build -o /photospots ./cmd/photospots

FROM gcr.io/distroless/static-debian12
COPY --from=build /photospots /photospots
COPY --from=build /usr/local/go/lib/time/zoneinfo.zip /zoneinfo.zip
ENV ZONEINFO=/zoneinfo.zip
EXPOSE 8080
ENTRYPOINT ["/photospots"]
CMD ["serve"]
