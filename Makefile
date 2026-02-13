APP_NAME=testforge

.PHONY: run test test-system tidy build docker-up docker-down

run:
	go run ./cmd/testforge

test:
	go test ./...

test-system:
	go test -tags=system ./tests/system -v

tidy:
	go mod tidy

build:
	go build -o bin/$(APP_NAME) ./cmd/testforge

docker-up:
	docker compose up --build

docker-down:
	docker compose down
