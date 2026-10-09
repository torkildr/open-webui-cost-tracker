# Build the frontend into web/dist (required before `go build`).
web:
	cd web && npm install && npm run build

# Build the Go binary with the embedded frontend.
build: web
	go build -trimpath -ldflags="-s -w" -o bin/tracker .

run:
	go run .

test:
	go test ./...

docker:
	docker build -t owui-cost-tracker:latest .

.PHONY: web build run test docker
