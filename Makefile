.PHONY: all build build-webui test vet check clean install run demo completion fe-check fe-test build-linux build-windows docker-build docker-demo

BINARY_NAME := tagfile.out
WEBUI_NAME := tagfile-webui.out

all: build

build:
	go build -o $(BINARY_NAME) ./cmd/cli

build-webui:
	go build -o $(WEBUI_NAME) ./cmd/webui

test:
	go test ./... -count=1

vet:
	go vet ./...

# 一次跑完全部验证（Go 侧 + 前端侧）。
check: vet test fe-check fe-test

fe-check:
	bash scripts/check_frontend.sh

fe-test: node_modules
	node --test tests/js/*.test.mjs

node_modules: package.json package-lock.json
	npm ci

clean:
	rm -f $(BINARY_NAME) $(WEBUI_NAME)
	rm -rf .tagfile
	rm -rf ./dist
	rm -rf ./temp/demo_workspace

install:
	go install ./cmd/cli

run: build
	./$(BINARY_NAME)

demo:
	bash scripts/setup_demo_workspace.sh

completion: build
	@tmp="$$(mktemp -d)"; \
	./$(BINARY_NAME) completion zsh > "$$tmp/_tagfile" && echo "source $$tmp/_tagfile"; \
	./$(BINARY_NAME) completion bash > "$$tmp/tagfile.bash" && echo "source $$tmp/tagfile.bash"; \
	./$(BINARY_NAME) completion fish > "$$tmp/tagfile.fish" && echo "cp $$tmp/tagfile.fish ~/.config/fish/completions/"

build-linux:
	GOOS=linux GOARCH=amd64 go build -o dist/$(BINARY_NAME)-linux ./cmd/cli

build-windows:
	GOOS=windows GOARCH=amd64 go build -o dist/$(BINARY_NAME)-windows.exe ./cmd/cli

docker-build:
	docker build -t tagfile-webui .

docker-demo:
	docker build -f Dockerfile.demo -t tagfile-webui-demo .
