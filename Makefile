BINARY  := netprobe
PI_HOST := pi@netprobe.local
VERSION := $(shell git describe --tags --always)

test:            ## Full suite with the race detector
	go test -race ./...

lint:
	golangci-lint run

build:           ## Native build for the dev machine
	go build -o bin/$(BINARY) ./cmd/netprobe

build-pi:        ## Static ARM64 binary — no toolchain needed on the Pi, ever
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath \
		-ldflags="-s -w -X main.version=$(VERSION)" \
		-o bin/$(BINARY)-arm64 ./cmd/netprobe

deploy: build-pi ## Push + restart in one step
	scp bin/$(BINARY)-arm64 $(PI_HOST):/tmp/$(BINARY)
	ssh $(PI_HOST) 'sudo install -m 755 /tmp/$(BINARY) /opt/netprobe/$(BINARY) && sudo systemctl restart netprobe'
