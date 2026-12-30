# Stage 1: build. Big image with the Go compiler; thrown away after the build.
FROM golang:1.27.5-alpine AS build
WORKDIR /src

# Module files first: this layer is cached until go.mod changes.
COPY go.mod ./
RUN go mod download

COPY . .
# CGO_ENABLED=0: a fully static binary, it needs no C libraries in the final image.
# -trimpath: no local paths in the binary. -s -w: drop debug symbols (smaller).
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api

# Stage 2: run. Only the binary on top of a minimal base: no shell, no package manager.
# :nonroot runs as an unprivileged user.
FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/api /api
EXPOSE 8080 9091
ENTRYPOINT ["/api"]
