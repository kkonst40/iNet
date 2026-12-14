FROM golang:1.27-alpine3.23 AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .

ARG VERSION=dev
ENV CGO_ENABLED=0
RUN go build -ldflags "-X github.com/kkonst40/svc-profile/internal/observability/logger.Version=${VERSION}" -o server ./cmd/server/main.go && \
    go build -ldflags "-X github.com/kkonst40/svc-profile/internal/observability/logger.Version=${VERSION}" -o migrate ./cmd/migrate/main.go && \
    go build -ldflags "-X github.com/kkonst40/svc-profile/internal/observability/logger.Version=${VERSION}" -o backfill-avatars ./cmd/backfill-avatars/main.go

FROM alpine:3.23

WORKDIR /app
COPY --from=builder /app/server .
COPY --from=builder /app/migrate .
COPY --from=builder /app/backfill-avatars .
CMD ["./server"]
