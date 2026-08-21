# syntax=docker/dockerfile:1.7

FROM oven/bun:1.4.0-alpine AS web
WORKDIR /src
COPY package.json bun.lock ./
COPY web/package.json ./web/package.json
RUN bun install --frozen-lockfile
COPY web ./web
RUN bun run build

FROM golang:1.25-alpine AS backend
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/internal/webui/dist ./internal/webui/dist
RUN mkdir -p /out/data && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/seigo ./cmd/seigo

FROM gcr.io/distroless/static-debian12:nonroot
COPY --chown=nonroot:nonroot --from=backend /out/data /data
WORKDIR /data
COPY --from=backend /out/seigo /usr/local/bin/seigo
ENV SEIGO_ADDR=0.0.0.0:8787 \
    SEIGO_DATABASE_URL=sqlite:///data/seigo.db \
    SEIGO_SECRET_KEY_FILE=/data/seigo.key \
    SEIGO_COOKIE_SECURE=false
EXPOSE 8787
VOLUME ["/data"]
ENTRYPOINT ["/usr/local/bin/seigo"]
