FROM golang:1.24.3 AS builder

RUN apt-get update && apt-get install -y \
    git \
    ca-certificates \
    tzdata \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -o musicc ./cmd/main.go

FROM ubuntu:22.04

RUN apt-get update && apt-get install -y \
    ca-certificates \
    ffmpeg \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app
RUN mkdir -p bin tempstorage
COPY --from=builder /app/musicc .
COPY --from=builder /app/config.json .
COPY --from=builder /app/bin/yt-dlp_linux ./bin/yt-dlp
RUN chmod +x bin/yt-dlp
CMD ["./musicc"]
