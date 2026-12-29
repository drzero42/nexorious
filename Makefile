.PHONY: all frontend guides build docker test test-backend test-frontend coverage deadcode print-version

COMMIT  := $(shell git rev-parse --short=7 HEAD 2>/dev/null || echo "unknown")
TAG     := $(shell git describe --exact-match HEAD 2>/dev/null)

ifneq ($(TAG),)
  VERSION ?= $(TAG:v%=%)
else
  _RAW_BRANCH := $(shell git rev-parse --abbrev-ref HEAD 2>/dev/null)
  ifeq ($(_RAW_BRANCH),HEAD)
    _RAW_BRANCH := $(or $(GITHUB_REF_NAME),unknown)
  endif
  _BRANCH     := $(or $(shell echo "$(_RAW_BRANCH)" | tr '[:upper:]' '[:lower:]' | sed 's/[^a-z0-9]/-/g;s/-\{2,\}/-/g;s/^-//;s/-$$//'),unknown)
  _DATE       := $(shell date +%Y%m%d)
  VERSION     ?= $(_BRANCH)-$(_DATE)-$(COMMIT)
endif

LDFLAGS  = -ldflags "-X main.version=$(VERSION) -X main.commit=$(COMMIT)"

all: frontend guides build

frontend:
	cd ui/frontend && npm install && npm run build
	touch ui/frontend/dist/.gitkeep

# The help the binary serves at /help/ (docs/embed.go), built from docs/ by
# the site into docs/dist/.
guides:
	cd site && npm install && npm run build:help
	touch docs/dist/.gitkeep

build:
	cp CHANGELOG.md internal/changelog/data/CHANGELOG.md
	go build $(LDFLAGS) -o nexorious ./cmd/nexorious
	go build $(LDFLAGS) -o nexctl ./cmd/nexctl

docker:
	docker build --target runtime --build-arg VERSION=$(VERSION) --build-arg COMMIT=$(COMMIT) -t nexorious:local .

test: test-backend test-frontend

test-backend:
	go test -timeout 600s ./...

test-frontend:
	cd ui/frontend && npm run test

coverage:
	go test -timeout 600s -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html

deadcode:
	go run golang.org/x/tools/cmd/deadcode@latest ./cmd/...

print-version:
	@echo $(VERSION)
