.PHONY: web test build run

web:
	cd web && npm install && npm run type-check && npm run build

test:
	go test -v -race ./...

build: web
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/home-portal ./cmd/server

run:
	HOMELAB_NGINX_DRY_RUN=true go run ./cmd/server
