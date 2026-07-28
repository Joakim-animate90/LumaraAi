# ─── build ────────────────────────────────────────────────────────────
FROM golang:1.24-alpine AS build
RUN apk add --no-cache ca-certificates git
WORKDIR /src

# Copy Go workspace + modules
COPY go.work go.work.sum* ./
COPY packages/shared-go/ ./packages/shared-go/
COPY apps/api/ ./apps/api/
COPY apps/worker/go.mod ./apps/worker/go.mod

WORKDIR /src/apps/api
RUN GOWORK=off CGO_ENABLED=0 GOOS=linux \
    go build -ldflags="-s -w" -o /out/api ./cmd/api

# ─── runtime ──────────────────────────────────────────────────────────
FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/api /app/api
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/app/api"]
