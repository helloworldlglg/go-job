SHELL := /bin/bash

.PHONY: dev test backend-test frontend-test frontend-e2e docker-build backend-run frontend-run migrate migrate-down

dev:
	@echo "启动开发环境: backend + frontend"
	$(MAKE) backend-test
	$(MAKE) frontend-test

test: backend-test frontend-test frontend-e2e

backend-test:
	cd backend && go test ./...

frontend-test:
	cd frontend && npm test -- --run

frontend-e2e:
	cd frontend && npm run e2e

docker-build:
	@if ! command -v docker >/dev/null; then \
		echo "未找到 docker，跳过镜像构建；安装 Docker 后会构建 backend/frontend/executor 镜像。"; \
	else \
		docker build -f docker/Dockerfile.backend -t go-job-admin:dev .; \
		docker build -f docker/Dockerfile.executor-sample -t go-job-executor-sample:dev .; \
		docker build -f docker/Dockerfile.frontend -t go-job-frontend:dev .; \
	fi

backend-run:
	cd backend && go run ./cmd/admin

frontend-run:
	cd frontend && npm run dev

migrate:
	cd backend && go run ./cmd/migrate up

migrate-down:
	cd backend && go run ./cmd/migrate down
