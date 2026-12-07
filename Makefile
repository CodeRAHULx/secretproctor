.PHONY: build run test vet docker-up docker-down

build:
	go build -trimpath -o bin/securemeet ./backend/cmd/server

run:
	go run ./backend/cmd/server

test:
	go test -v ./...

vet:
	go vet ./...

docker-up:
	docker compose up --build -d

docker-down:
	docker compose down
