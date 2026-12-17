.PHONY: setup web test build run check

setup:
	npm --prefix web ci
	go mod download

web:
	npm --prefix web run build

build: web
	go build -trimpath -o bin/bo-le-ma .

test: web
	go test ./...
	go vet ./...
	npm --prefix web run smoke

check:
	go mod verify
	git ls-files -z '*.go' | xargs -0 gofmt -l | awk '{print; bad=1} END{exit bad}'
	npm --prefix web audit --audit-level=high

run: build
	./bin/bo-le-ma
