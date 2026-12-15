FROM golang:1.23-bookworm AS builder

WORKDIR /src

COPY go.mod go.sum* ./
RUN if [ -f go.sum ]; then go mod download; fi

COPY . .
RUN go mod tidy && CGO_ENABLED=1 GOOS=linux go build -o /out/api ./cmd/api

FROM debian:bookworm-slim

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl \
    && rm -rf /var/lib/apt/lists/* \
    && useradd --system --create-home --uid 10001 appuser

COPY --from=builder /out/api /usr/local/bin/api

USER appuser
EXPOSE 8080

ENTRYPOINT ["/usr/local/bin/api"]
