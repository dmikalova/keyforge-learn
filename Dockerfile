# Build the binary. The templ output is committed, and the content and static
# files are embedded, so the Go build is the whole build. CGO is off so the
# result runs on a distroless static image.
FROM golang:1.27 AS build

WORKDIR /src

# Dependencies are copied first so a source-only change reuses the module layer.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

ENV CGO_ENABLED=0 GOOS=linux
# nodynamic makes the WebP encoder of keyforge-ui use only its Go code. Without
# it the binary links the system libwebp at run time and cannot start in the
# static image.
RUN go build -tags nodynamic -trimpath -ldflags="-s -w" -o /out/keyforge-learn ./cmd/keyforge-learn

# Run as a non-root user with no shell and no package manager.
FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=build /out/keyforge-learn /keyforge-learn

EXPOSE 8080
USER nonroot:nonroot

ENTRYPOINT ["/keyforge-learn"]
