.PHONY: build test test-race web-build up up-scale down bench-target bench-load

build:
	go build -o bin/upzo ./cmd/upzo
	go build -o bin/bench ./cmd/bench

test:
	go test ./...

test-race:
	go test -race ./...

web-build:
	pnpm --dir apps/web build

up:
	docker compose up --build -d

up-scale:
	docker compose -f docker-compose.scale.yml up --build -d

down:
	docker compose down
	docker compose -f docker-compose.scale.yml down

bench-target:
	go run ./cmd/bench --mode=target --listen=:18080 --latency=15ms --fail-rate=0.01

bench-load:
	go run ./cmd/bench --mode=load --target=http://127.0.0.1:18080/health --monitors=10000 --concurrency=256 --duration=10s
