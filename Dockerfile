# ── Build stage ──────────────────────────────────────────────────────────────
FROM golang:1.22-alpine AS builder

WORKDIR /app

COPY go.mod ./
RUN go mod download

COPY main.go ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o gorestmail .

# ── Runtime stage ─────────────────────────────────────────────────────────────
FROM alpine:3.19

RUN apk --no-cache add ca-certificates

WORKDIR /app

COPY --from=builder /app/gorestmail .

EXPOSE 6245

# CONFIG_PATH and PORT can be overridden via environment variables.
ENV CONFIG_PATH=/app/config.json
ENV PORT=6245

ENTRYPOINT ["/app/gorestmail"]
