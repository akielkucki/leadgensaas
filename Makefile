# LeadLine — contractor lead recovery
# On Windows, run these with `make` from Git Bash, or copy the commands directly.

.PHONY: dev build test migrate seed css tidy

## Run the app (auto-starts embedded Postgres when DATABASE_URL is unset)
dev:
	go run ./cmd/server

## Compile the server binary
build:
	go build -o bin/server ./cmd/server

## Run all tests (spins up an embedded Postgres for service/worker tests)
test:
	go test ./...

## Apply migrations and exit
migrate:
	go run ./cmd/server -migrate

## Apply migrations + insert demo data (Keystone Window Pros)
seed:
	go run ./cmd/server -seed

## Rebuild static/css/app.css from static/css/input.css (requires Node/npx)
css:
	npx @tailwindcss/cli -i static/css/input.css -o static/css/app.css --minify

tidy:
	go mod tidy
