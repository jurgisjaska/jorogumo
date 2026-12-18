.PHONY: build build-node build-rpi build-all run run-node install-admin run-admin build-admin install-tts run-tts test fmt up up-tts down kill network setup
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

install-admin:
	@cd clients/admin && npm install

run-admin:
	@cd clients/admin && npm run dev

build-admin:
	@cd clients/admin && npm run build

install-tts:
	@PYTHON_BIN=$$(command -v python3.14 || command -v python3.13 || command -v python3.12 || command -v python3); \
	echo "Creating local mlx-audio virtualenv in var/tts-venv using $$PYTHON_BIN..."; \
	$$PYTHON_BIN -m venv var/tts-venv; \
	var/tts-venv/bin/pip install --upgrade pip; \
	var/tts-venv/bin/pip install --prefer-binary "mlx-audio[server]" soundfile misaki num2words phonemizer spacy espeakng-loader; \
	var/tts-venv/bin/python -m spacy download en_core_web_sm; \
	mkdir -p var/voices var/logs; \
	echo "mlx-audio ready. Start the Brain with 'make run' and mlx-audio will start/stop automatically."

run-tts:
	@var/tts-venv/bin/python -m mlx_audio.server --host 127.0.0.1 --port 8890 --log-dir var/logs

test:
	@go test -v -cover -coverprofile=coverage.out ./...

fmt:
	@go fmt ./...

up:
	@docker compose up -d

up-tts:
	@docker compose up -d tts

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

schema:
	@mysql -u $(DATABASE_USERNAME) -p$(DATABASE_PASSWORD) -h $(DATABASE_HOSTNAME) -P $(DATABASE_PORT) $(DATABASE_NAME) < database/schema.sql

fixtures:
	@mysql -u $(DATABASE_USERNAME) -p$(DATABASE_PASSWORD) -h $(DATABASE_HOSTNAME) -P $(DATABASE_PORT) $(DATABASE_NAME) < database/fixtures.sql
