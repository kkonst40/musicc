.PHONY: up down down-v

up:
	docker compose up -d --build

down:
	docker compose down

down-v:
	docker compose down -v