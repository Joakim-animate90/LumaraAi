FROM golang:1.24-alpine AS build
RUN apk add --no-cache ca-certificates git
WORKDIR /src

COPY go.work go.work.sum* ./
COPY packages/shared-go/ ./packages/shared-go/
COPY apps/worker/ ./apps/worker/
COPY apps/api/go.mod ./apps/api/go.mod

WORKDIR /src/apps/worker
RUN GOWORK=off CGO_ENABLED=0 GOOS=linux \
    go build -ldflags="-s -w" -o /out/worker ./cmd/worker

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/worker /app/worker
USER nonroot:nonroot
EXPOSE 8081
ENTRYPOINT ["/app/worker"]
