# syntax=docker/dockerfile:1

# Build stages run on the build host's platform; only the Go binary is
# cross-compiled, so e.g. an amd64 image builds natively on arm64 without
# emulation.

# ---- Frontend: Svelte + Vite -> static assets -------------------------------
FROM --platform=$BUILDPLATFORM node:24-alpine AS frontend
WORKDIR /app
COPY web/package.json web/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run check && npm test && npm run build

# ---- Backend: build a static Go binary with the frontend embedded ----------
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS backend
ARG TARGETOS TARGETARCH
WORKDIR /src
ENV CGO_ENABLED=0 GOFLAGS=-mod=readonly
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY main.go ./
COPY internal/ ./internal/
COPY --from=frontend /app/dist ./web/dist
RUN --mount=type=cache,target=/go/pkg/mod \
	--mount=type=cache,target=/root/.cache/go-build \
	go vet ./... && go test ./... && \
	GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/tracker .

# ---- Runtime: minimal image (~15 MB) ---------------------------------------
FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=backend /out/tracker /tracker
ENV LISTEN_ADDR=:8080
EXPOSE 8080
# No shell or curl in distroless: the binary probes its own /api/health
# (which also pings the database). start-period covers the startup DB retries.
HEALTHCHECK --interval=30s --timeout=5s --start-period=60s --retries=3 \
	CMD ["/tracker", "healthcheck"]
ENTRYPOINT ["/tracker"]
