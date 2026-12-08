# ---- Stage 1: build the program ----
# Use a floating tag for now; later pin it to the Go version in your go.mod.
FROM golang:1-alpine AS builder

WORKDIR /app

# Copy only the dependency files first, so Docker can cache the download step.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# CGO_ENABLED=0 builds a fully self-contained binary
RUN CGO_ENABLED=0 go build -o mini-key-value .


# ---- Stage 2: the small image we actually run ----
FROM alpine:3

WORKDIR /app
COPY --from=builder /app/mini-key-value .

# Documentation only: HTTP is on 8080
EXPOSE 8080

# ENTRYPOINT is the program. CMD is its default arguments,
# which you can override: docker run <image> -id node2 -port 8081
# Raft keeps its log and snapshots in /data, which we mount as a volume.
ENTRYPOINT ["./mini-key-value"]
CMD ["-port", "8080", "-id", "node1", "-raft", "127.0.0.1:7000", "-data", "/data/node1"]
