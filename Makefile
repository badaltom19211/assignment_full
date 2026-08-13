PNPM ?= pnpm

.PHONY: setup dev test backend-test frontend-build docker-build

setup:
	cd backend && go mod download
	cd frontend && $(PNPM) install

dev:
	./scripts/dev.sh

test: backend-test frontend-build

backend-test:
	cd backend && go test ./...

frontend-build:
	cd frontend && $(PNPM) run build

docker-build:
	docker build -t deploycheck:local .

