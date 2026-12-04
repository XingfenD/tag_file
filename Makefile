.PHONY: all build build-webui test check clean install run run-webui setup demo completion fe-check fe-test

BINARY_NAME := tagfile.out
WEBUI_NAME := tagfile-webui.out

all: build

build:
	go build -o $(BINARY_NAME) ./cmd/cli

build-webui:
	go build -o $(WEBUI_NAME) ./cmd/webui

test:
	go test ./... -count=1

# 一次跑完全部验证门：Go 侧与前端侧都不靠人记得单独执行。
check:
	go vet ./...
	go test ./... -count=1
	bash scripts/check_frontend.sh
	node --test tests/js/*.test.mjs

fe-check:
	bash scripts/check_frontend.sh

fe-test:
	node --test tests/js/*.test.mjs

clean:
	rm -f $(BINARY_NAME) $(WEBUI_NAME)
	rm -rf .tagfile
	rm -rf ./dist

install:
	go install ./cmd/cli

run: build
	./$(BINARY_NAME)

demo: build
	bash scripts/setup_demo_workspace.sh

completion: build
	./$(BINARY_NAME) completion zsh > /tmp/_tagfile && echo "source /tmp/_tagfile" ; \
	./$(BINARY_NAME) completion bash > /tmp/tagfile.bash && echo "source /tmp/tagfile.bash" ; \
	./$(BINARY_NAME) completion fish > /tmp/tagfile.fish && echo "cp /tmp/tagfile.fish ~/.config/fish/completions/"

build-linux:
	GOOS=linux GOARCH=amd64 go build -o dist/$(BINARY_NAME)-linux ./cmd/cli

build-windows:
	GOOS=windows GOARCH=amd64 go build -o dist/$(BINARY_NAME)-windows.exe ./cmd/cli

docker-build:
	docker build -t tagfile-webui .

docker-demo:
	docker build -f Dockerfile.demo -t tagfile-webui-demo .
