# syntax=docker/dockerfile:1

# Frontend build: produces the embedded web assets.
FROM node:22-alpine AS frontend
WORKDIR /src/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

# Shared Go layer with module cache warmed from the lockfile.
FROM golang:1.26 AS go-base
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .

# Verification: vet and tests run without CGO, so no GUI libraries are needed. The frontend
# assets are copied in so the main package (which embeds them) compiles too.
FROM go-base AS test
COPY --from=frontend /src/frontend/dist ./frontend/dist
RUN CGO_ENABLED=0 go vet ./... && CGO_ENABLED=0 go test ./...

# Linux build: Wails needs GTK and WebKitGTK at compile time. The app targets macOS, so this
# binary is for CI checks and for running the non-GUI paths (askpass) in a container.
FROM golang:1.26 AS linux-build
RUN apt-get update && apt-get install -y --no-install-recommends \
        gcc pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev libglib2.0-dev \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=frontend /src/frontend/dist ./frontend/dist
RUN CGO_ENABLED=1 go build -tags desktop,production,webkit2_41 -trimpath -o /out/elph .

# Runtime image: the GUI needs GTK and WebKitGTK at run time, and the app shells out to the
# system ssh and ssh-keyscan, so openssh-client is installed.
FROM debian:bookworm-slim AS runtime
RUN apt-get update && apt-get install -y --no-install-recommends \
        libgtk-3-0 libwebkit2gtk-4.1-0 libglib2.0-0 ca-certificates openssh-client \
        xvfb xauth \
    && rm -rf /var/lib/apt/lists/*
COPY --from=linux-build /out/elph /usr/local/bin/elph
ENTRYPOINT ["/usr/local/bin/elph"]
