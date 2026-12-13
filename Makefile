default: help

.PHONY: help
help:
	@grep -hE '^\.PHONY:' $(MAKEFILE_LIST) | awk '{printf "  make %s\n", $$2}'

.PHONY: up
up:
	docker compose up -d --build

.PHONY: down
down:
	docker compose down

.PHONY: reset
reset:
	docker compose down -v
	docker compose up -d --build

.PHONY: logs
logs:
	docker compose logs -f app

.PHONY: slowlog
slowlog:
	docker compose exec mysql tail -n 50 /var/lib/mysql/slow.log

.PHONY: mysql
mysql:
	docker compose exec mysql mysql wsperf

.PHONY: run-local
run-local:
	@ENV_ENVIRONMENT=local go run main.go

.PHONY: test
test:
	docker compose exec app go test -cover -parallel 4 ./...

# データ競合の検出 (make up は不要)
# -race には cgo と gcc が必要なので、alpine の app コンテナではなく Debian 版のイメージを使う
.PHONY: test-race
test-race:
	docker run --rm \
		-v "$(CURDIR)":/app -w /app \
		-v wsperf-go-mod:/go/pkg/mod \
		-v wsperf-go-build:/root/.cache/go-build \
		golang:1.27.4 go test -race -cover -parallel 4 ./...

.PHONY: fmt
fmt:
	docker compose exec app go fmt ./...

.PHONY: lint
lint:
	docker compose exec app go vet ./...

.PHONY: generate
generate:
	go generate ${CURDIR}/...

APP_PORT ?= 8080
TARGET_RATE ?= 20

.PHONY: k6
k6:
	k6 run -e API_BASE_URL=http://localhost:$(APP_PORT) -e TARGET_RATE=$(TARGET_RATE) k6/load-test.js

.PHONY: k6-singleflight
k6-singleflight:
	k6 run -e API_BASE_URL=http://localhost:$(APP_PORT) k6/singleflight-test.js

-include .env.local

AWS_REGION ?= ap-northeast-1
AWS_PROFILE ?= $(GITHUB_ID)
export AWS_REGION AWS_PROFILE

.PHONY: ec2
ec2:
	@test -n "$(GITHUB_ID)" || { echo "Set GITHUB_ID=<your GitHub ID> in .env.local"; exit 1; }
	@INSTANCE_ID=$$(aws ec2 describe-instances \
		--filters "Name=tag:Name,Values=$(GITHUB_ID)-loadtest-ec2" \
		--query 'Reservations[0].Instances[0].InstanceId' \
		--output text); \
	if [ -z "$$INSTANCE_ID" ] || [ "$$INSTANCE_ID" = "None" ]; then \
		echo "EC2 not found: $(GITHUB_ID)-loadtest-ec2"; exit 1; \
	fi; \
	printf '\033[36m%s\033[0m\n' "Connecting to load-test EC2"; \
	printf '\033[36m%s\033[0m\n' "Name : $(GITHUB_ID)-loadtest-ec2"; \
	printf '\033[36m%s\033[0m\n' "ID   : $$INSTANCE_ID"; \
	printf '\033[36m%s\033[0m\n' "Exit : exit (or Ctrl-D)"; \
	echo; \
	aws ssm start-session --target $$INSTANCE_ID
