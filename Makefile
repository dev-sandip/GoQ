.PHONY: infra-up infra-down migrate run generate check

infra-up:
	docker compose up -d --wait

infra-down:
	docker compose down

# The Go process uses environment variables exported by the caller.
migrate:
	go run ./cmd/goq migrate

run:
	go run ./cmd/goq

generate:
	sqlc generate

check:
	go test ./...
	go vet ./...
	goose -dir db/queue/migrations validate
	sqlc compile
	docker compose config --quiet
