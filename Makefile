.PHONY: env up

env:
	./scripts/gen-env.sh

up: env
	docker compose up
