.PHONY: infra-up infra-down migrate create-admin run generate check

# Pass ENV_FILE on the make command line to select a file for the Go process.
ifdef ENV_FILE
export GOQ_ENV_FILE := $(ENV_FILE)
endif

infra-up:
	docker compose up -d --wait

infra-down:
	docker compose down

migrate:
	go run ./cmd/goq migrate

create-admin:
	go run ./cmd/goq create-admin

run:
	go run ./cmd/goq

generate:
	sqlc generate

check:
	go test ./...
	go vet ./...
	goose -dir db/migrations validate
	sqlc compile
	docker compose config --quiet
