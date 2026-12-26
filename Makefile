VERSION := $(shell git describe --tags --abbrev=7 --match 'v[0-9]*' | sed 's/^v//')
LDFLAGS := -s -w -X github.com/Szmelc-INC/szmelc-core/internal/cli.Version=$(VERSION)

.PHONY: build check docs completions release

build: ## bin/szmelc
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/szmelc .

check: docs completions ## everything that has to pass before a merge
	@test -z "$$(gofmt -l main.go internal)" || { echo "run: gofmt -w main.go internal"; exit 1; }
	go vet ./...
	go test ./...
	GOOS=windows go vet ./...
	GOOS=darwin go vet ./...
	sh -n docs/get && sh -n internal/cli/extras.sh
	@if command -v pwsh >/dev/null; then pwsh -NoProfile -File scripts/pscheck.ps1 docs/get.ps1 internal/cli/extras.ps1 internal/apps/shortcuts.ps1; else echo 'note: no pwsh, PowerShell files not parsed'; fi

docs: ## publish the catalog next to the bootstrap scripts
	cp -f internal/catalog/catalog.json docs/catalog.json

completions: build
	./bin/szmelc completion bash >completions/szmelc.bash
	./bin/szmelc completion zsh >completions/_szmelc
	./bin/szmelc completion fish >completions/szmelc.fish

release: check ## cross-compile every platform into dist/
	./scripts/release
