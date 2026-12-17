# syntax=docker/dockerfile:1

FROM golang:1.25-alpine AS builder
ARG SERVICE
WORKDIR /workspace

COPY go-common ./go-common
COPY ${SERVICE} ./${SERVICE}

WORKDIR /workspace/${SERVICE}
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/app ./cmd/api

FROM alpine:3.21 AS runtime
RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S app && adduser -S -G app app
WORKDIR /app
COPY --from=builder /out/app /app/app
USER app
ENTRYPOINT ["/app/app"]
