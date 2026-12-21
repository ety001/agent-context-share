# syntax=docker/dockerfile:1

# Stage 1: build the frontend with pnpm. The lockfile and workspace file are
# copied first so dependency installation is a cached layer; pnpm 11+ blocks
# dependency build scripts unless allowed (see web/pnpm-workspace.yaml).
FROM node:24-alpine AS web
WORKDIR /src/web
COPY web/package.json web/pnpm-lock.yaml web/pnpm-workspace.yaml ./
RUN npm install -g pnpm@12.3.4 && pnpm install --frozen-lockfile
COPY web/ ./
RUN pnpm build

# Stage 2: build the single static Go binary with the frontend and the
# distributable skill embedded.
FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY embed.go ./
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY skills/ ./skills/
COPY --from=web /src/web/dist ./web/dist
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /out/acs ./cmd/acs

# Stage 3: minimal runtime image.
FROM gcr.io/distroless/static:nonroot
COPY --from=build /out/acs /acs
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/acs"]
