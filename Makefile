.PHONY: dev up down logs backend-dev backend-test

dev:
	npm --prefix frontend run dev

up:
	docker compose up --build -d

down:
	docker compose down

logs:
	docker compose logs -f

backend-dev:
	air -c backend/.air.toml

backend-test:
	go -C backend test ./...
