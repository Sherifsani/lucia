# Stage 1: Build static Go binary (CGO_ENABLED=0 thanks to pure-Go modernc.org/sqlite)
FROM golang:alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/lucia ./cmd/lucia

# Stage 2: Minimal runtime with ffmpeg + latest yt-dlp
FROM alpine:3.21

RUN apk add --no-cache \
    ca-certificates \
    tzdata \
    ffmpeg \
    python3 \
    curl \
 && curl -fsSL https://github.com/yt-dlp/yt-dlp/releases/latest/download/yt-dlp -o /usr/local/bin/yt-dlp \
 && chmod +x /usr/local/bin/yt-dlp \
 && adduser -D -H -u 10001 lucia

WORKDIR /app
COPY --from=builder /out/lucia /usr/local/bin/lucia

RUN mkdir -p /app/data && chown -R lucia:lucia /app/data
USER lucia

ENV DATA_DIR=/app/data
VOLUME ["/app/data"]

ENTRYPOINT ["/usr/local/bin/lucia"]
