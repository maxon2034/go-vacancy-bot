.PHONY: build run login login-qr test lint docker-login docker-up docker-logs

build:
	go build -o bin/bot ./cmd/bot

run:
	go run ./cmd/bot

login:
	go run ./cmd/bot login

login-qr:
	go run ./cmd/bot login qr

test:
	go test -race ./...

lint:
	golangci-lint run

docker-login:
	docker compose run --rm -it bot login

docker-up:
	docker compose up -d --build

docker-logs:
	docker compose logs -f bot
