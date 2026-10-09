# syntax=docker/dockerfile:1

# ---- Frontend: Svelte + Vite -> static assets -------------------------------
FROM node:22-alpine AS frontend
WORKDIR /app
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# ---- Backend: build a static Go binary with the frontend embedded ----------
FROM golang:1.23-alpine AS backend
WORKDIR /src
RUN apk add --no-cache git
COPY go.mod ./
COPY . .
COPY --from=frontend /app/dist ./web/dist
ENV GOFLAGS=-mod=mod CGO_ENABLED=0
RUN go mod tidy && go build -trimpath -ldflags="-s -w" -o /out/tracker .

# ---- Runtime: minimal image (~20 MB) ---------------------------------------
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=backend /out/tracker /tracker
ENV LISTEN_ADDR=:8080
EXPOSE 8080
ENTRYPOINT ["/tracker"]
