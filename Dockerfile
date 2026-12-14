# Pandawan HMS API — pure-Go build (SQLite via modernc, no CGO).
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

FROM alpine:3.22
RUN apk add --no-cache ca-certificates
COPY --from=build /out/server /usr/local/bin/server
# DATA_DIR must be a persistent volume (SQLite DB + KYC images).
ENV DATA_DIR=/data
EXPOSE 8080
# Railway (and most PaaS) inject PORT.
CMD ["sh", "-c", "ADDR=:${PORT:-8080} exec /usr/local/bin/server"]
