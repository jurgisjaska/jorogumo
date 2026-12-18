.PHONY: build build-node build-rpi build-all run run-node test fmt up down kill network setup
.PHONY: schema fixtures

-include .env
ifneq (,$(wildcard .env))
export $(shell sed 's/=.*//' .env)
endif

SERVICE_NAME ?= jorogumo
SERVICE_DATABASE ?= mariadb

build:
	@go build -o ./bin/${SERVICE_NAME} ./cmd/${SERVICE_NAME}

build-node:
	@go build -o ./bin/${SERVICE_NAME}-node ./cmd/node

build-rpi:
	@GOOS=linux GOARCH=arm64 go build -o ./bin/${SERVICE_NAME}-node-linux-arm64 ./cmd/node

build-all: build build-node

run:
	@$(MAKE) build
	@bin/${SERVICE_NAME}

run-node:
	@$(MAKE) build-node
	@bin/${SERVICE_NAME}-node

test:
	@go test -v -cover -coverprofile=coverage.out ./...

fmt:
	@go fmt ./...

up:
	@docker compose up -d

kill:
	@docker compose kill

down:
	@docker compose down

network:
	@if ! docker network ls | grep -q ${SERVICE_NAME}; then \
		docker network create ${SERVICE_NAME}; \
	fi

setup: network
	@cp -f .env.example .env
	@go get ./...
	@sudo -v
	@if ! grep -q ${SERVICE_NAME} /etc/hosts; then \
		sudo -- sh -c "echo '127.0.0.1	${SERVICE_NAME}' >> /etc/hosts"; \
	fi
	@if ! grep -q ${SERVICE_DATABASE} /etc/hosts; then \
		sudo -- sh -c "echo '127.0.0.1	${SERVICE_DATABASE}' >> /etc/hosts"; \
	fi
	@if ! grep -q mailpit /etc/hosts; then \
		sudo -- sh -c "echo '127.0.0.1	mailpit' >> /etc/hosts"; \
	fi

schema:
	@mysql -u $(DATABASE_USERNAME) -p$(DATABASE_PASSWORD) -h $(DATABASE_HOSTNAME) -P $(DATABASE_PORT) $(DATABASE_NAME) < database/schema.sql

fixtures:
	@mysql -u $(DATABASE_USERNAME) -p$(DATABASE_PASSWORD) -h $(DATABASE_HOSTNAME) -P $(DATABASE_PORT) $(DATABASE_NAME) < database/fixtures.sql
