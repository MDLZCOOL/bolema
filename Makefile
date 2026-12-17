.PHONY: setup web test build run check

setup:
	npm --prefix src/web ci
	go mod download

web:
	npm --prefix src/web run build

build: web
	go build -trimpath -o bin/bo-le-ma ./src/cmd/bolema

test: web
	go test ./...
	go vet ./...
	npm --prefix src/web run smoke

check:
	go mod verify
	git ls-files -z '*.go' | xargs -0 gofmt -l | awk '{print; bad=1} END{exit bad}'
	npm --prefix src/web audit --audit-level=high

run: build
	./bin/bo-le-ma
