# Development image for the Go API: toolchain + air for live reload.
# Source is bind-mounted at /src by compose.dev.yaml; nothing is copied in.
FROM golang:1.27-alpine
RUN go install github.com/air-verse/air@v1.67.4
WORKDIR /src
CMD ["air", "-c", "dev/air.toml"]
