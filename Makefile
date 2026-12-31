.DELETE_ON_ERROR:
.DEFAULT_GOAL := all

EXECUTABLES = go git
K := $(foreach exec,$(EXECUTABLES),\
  $(if $(shell command -v $(exec) 2>/dev/null),some string,$(error "No $(exec) in PATH")))

###############################################################################
######## Project ##############################################################

# Read from go.mod rather than hardcoded.
PROJECT_MODULE    ?= $(shell awk '/^module /{print $$2}' go.mod)
PROJECT_NAME      ?= $(word 3,$(subst /, ,$(PROJECT_MODULE)))
PROJECT_NAMESPACE ?= $(word 2,$(subst /, ,$(PROJECT_MODULE)))

# Recursive (=) on purpose: it lists the whole module graph, which only
# go-mod-update needs.
PROJECT_DEPENDENCIES = $(shell go list -m -f '{{if not (or .Indirect .Main)}}{{.Path}}{{end}}' all)

BUILD_DIR       := ./build
DIST_DIR        := ./dist
DIST_ASSETS_DIR := $(DIST_DIR)/assets

PROJECT_COVERAGE_FILE ?= $(BUILD_DIR)/coverage.txt
PROJECT_COVERAGE_MODE ?= atomic

# The release workflow sets GIT_VERSION to the tag being released.
GIT_VERSION ?= $(shell git describe --tags --always --dirty)
GIT_COMMIT  ?= $(shell git rev-parse HEAD)
GIT_BRANCH  ?= $(shell git rev-parse --abbrev-ref HEAD)
BUILD_USER  ?= $(shell id -un)@$(shell uname -n)
BUILD_DATE  := $(shell date -u +'%Y-%m-%dT%H:%M:%SZ')

###############################################################################
######## Go ###################################################################

# The symbols cmd/root.go reads. A path that does not exist is ignored silently
# by the linker, so check `aws_cloudwatch_exporter version --extended` after
# touching these.
VERSION_PACKAGE := github.com/prometheus/common/version
GO_LDFLAGS := -ldflags "-s -w \
	-X $(VERSION_PACKAGE).Version=$(GIT_VERSION) \
	-X $(VERSION_PACKAGE).Revision=$(GIT_COMMIT) \
	-X $(VERSION_PACKAGE).Branch=$(GIT_BRANCH) \
	-X $(VERSION_PACKAGE).BuildUser=$(BUILD_USER) \
	-X $(VERSION_PACKAGE).BuildDate=$(BUILD_DATE)"

GO_CGO_ENABLED ?= 0
GO_OPTS        ?= -trimpath
GO_OS          ?= linux darwin windows
GO_ARCH        ?= amd64 arm64

# GOVERSION is the toolchain building this project, e.g. "go1.27.5".
GOVERSION := $(shell go env GOVERSION)

###############################################################################
######## Containers ###########################################################

CONTAINER_REPOS      ?= docker.io
CONTAINER_NAMESPACE  ?= $(PROJECT_NAMESPACE)
CONTAINER_IMAGE_NAME ?= $(subst _,-,$(PROJECT_NAME))
# linux only: the base image has no darwin or windows variant.
CONTAINER_OS         ?= linux
CONTAINER_ARCH       ?= amd64 arm64

######## Functions ########

# exec_cmd,<command>
#
# Runs a command quietly and prints one line with the result. When the command
# fails its output is printed and make stops.
# MAKE_DEBUG=true make <target> runs the command verbatim, output included.
MAKE_DEBUG ?= false

define exec_cmd
$(if $(filter $(MAKE_DEBUG),true),\
	$(strip $(1)) \
, \
	@if out="$$( { $(strip $(1)) ; } 2>&1 )"; then \
		printf '  🤞 %s ✅\n' '$(subst ','\'',$(strip $(1)))'; \
	else \
		printf '%s\n  %s ❌\n' "$$out" '$(subst ','\'',$(strip $(1)))'; exit 1; \
	fi \
)

endef # don't remove the white line before endef

# ensure_tool,<binary>,<module@version>
#
# Installs a Go tool when it is missing or was built by an OLDER toolchain than
# the project's: a tool that parses Go source cannot read a standard library
# newer than the compiler that built it.
define ensure_tool
@tool="$$(command -v $(1) 2>/dev/null || true)"; \
	ver="$$([ -n "$$tool" ] && go version "$$tool" 2>/dev/null | awk '{print $$2}' || true)"; \
	if [ -n "$$ver" ] && [ "$$(printf '%s\n%s\n' "$(GOVERSION)" "$$ver" | sort -V | head -n 1)" = "$(GOVERSION)" ]; then \
		printf "  🤞 $(1) is current ($$ver) ✅\n"; \
	else \
		printf "👉 Installing $(1) with $(GOVERSION)...\n"; \
		go install $(2) && printf "  🤞 go install $(2) ✅\n" || { printf "  go install $(2) ❌\n"; exit 1; }; \
	fi

endef # don't remove the white line before endef

###############################################################################
######## Targets ##############################################################
##@ Default command
.PHONY: all
all: clean lint go-fix-check go-betteralign-check test build ## Clean, lint, check, test and build the application. Executed by default when make is called without arguments

###############################################################################
##@ Golang commands
.PHONY: go-fmt
go-fmt: ## Format go code
	@printf "👉 Formatting go code...\n"
	$(call exec_cmd, go fmt ./...)

.PHONY: go-vet
go-vet: ## Vet go code
	@printf "👉 Vet go code...\n"
	$(call exec_cmd, go vet ./...)

.PHONY: go-fix
go-fix: ## Modernize the code to the Go version of go.mod (rewrites source)
	@printf "👉 Modernizing go code...\n"
	$(call exec_cmd, go fix ./...)

.PHONY: go-fix-check
go-fix-check: ## Report the code that make go-fix would change
	@printf "👉 Checking for old go code...\n"
	$(call exec_cmd, go fix -diff ./...)

# betteralign ends with an error when it finds something, even if it has fixed
# it. The second run tells whether something is left.
.PHONY: go-betteralign
go-betteralign: install-betteralign ## Order the struct fields to use less memory (rewrites source)
	@printf "👉 Aligning struct fields...\n"
	$(call exec_cmd, betteralign -apply ./... || betteralign ./...)

.PHONY: go-betteralign-check
go-betteralign-check: install-betteralign ## Report the structs that make go-betteralign would change
	@printf "👉 Checking struct alignment...\n"
	$(call exec_cmd, betteralign ./...)

.PHONY: go-mod-tidy
go-mod-tidy: ## Clean go.mod and go.sum
	@printf "👉 Cleaning go.mod and go.sum...\n"
	$(call exec_cmd, go mod tidy)

# The second step reaches what the direct modules do not: an indirect module is
# raised only as far as a direct one requires it. `go mod tidy` accepts a graph
# that does not compile, hence the build and the vet (which compiles the tests).
.PHONY: go-mod-update
go-mod-update: go-mod-tidy ## Update every dependency, then check the result builds
	@printf "👉 Updating go.mod and go.sum...\n"
	$(foreach DEP, $(PROJECT_DEPENDENCIES), \
		$(call exec_cmd, go get -u $(DEP)) \
	)
	$(call exec_cmd, go get -u -t ./...)
	$(call exec_cmd, go mod tidy)
	@printf "👉 Checking the updated graph builds...\n"
	$(call exec_cmd, go build ./...)
	$(call exec_cmd, go vet ./...)

.PHONY: go-mod-verify
go-mod-verify: ## Verify the downloaded dependencies
	@printf "👉 Verifying dependencies...\n"
	$(call exec_cmd, go mod verify)

.PHONY: go-mod-download
go-mod-download: ## Download go dependencies
	@printf "👉 Downloading go dependencies...\n"
	$(call exec_cmd, go mod download)

###############################################################################
##@ Test commands
.PHONY: test
test: go-mod-tidy go-fmt go-vet ## Run tests
	@printf "👉 Running tests...\n"
	$(call exec_cmd, mkdir -p $(BUILD_DIR))
	$(call exec_cmd, go test -race -coverprofile=$(PROJECT_COVERAGE_FILE) -covermode=$(PROJECT_COVERAGE_MODE) ./...)

.PHONY: go-test-coverage
go-test-coverage: test ## Show the test coverage report in your browser
	@printf "👉 Opening the coverage report...\n"
	$(call exec_cmd, go tool cover -html=$(PROJECT_COVERAGE_FILE))

###############################################################################
##@ Check commands
.PHONY: lint
lint: install-golangci-lint ## Run linters
	@printf "👉 Running linters...\n"
	$(call exec_cmd, golangci-lint run ./...)

.PHONY: vulncheck
vulncheck: install-govulncheck ## Check vulnerabilities
	@printf "👉 Checking vulnerabilities...\n"
	$(call exec_cmd, govulncheck ./...)

###############################################################################
##@ Build commands
.PHONY: build
build: go-fmt go-vet ## Build the application for this machine, into ./build
	@printf "👉 Building...\n"
	$(call exec_cmd, CGO_ENABLED=$(GO_CGO_ENABLED) go build $(GO_LDFLAGS) $(GO_OPTS) -o $(BUILD_DIR)/$(PROJECT_NAME) .)

# .exe on windows, nothing elsewhere
bin_ext = $(if $(filter windows,$(1)),.exe)

.PHONY: build-dist
build-dist: ## Build the application for every GO_OS and GO_ARCH, into ./dist
	@printf "👉 Building application for different platforms...\n"
	$(foreach GOOS, $(GO_OS), \
		$(foreach GOARCH, $(GO_ARCH), \
			$(call exec_cmd, GOOS=$(GOOS) GOARCH=$(GOARCH) CGO_ENABLED=$(GO_CGO_ENABLED) go build $(GO_LDFLAGS) $(GO_OPTS) -o $(DIST_DIR)/$(PROJECT_NAME)-$(GOOS)-$(GOARCH)$(call bin_ext,$(GOOS)) .) \
		) \
	)

.PHONY: build-dist-zip
build-dist-zip: ## Create a zip file and its checksum for each binary. Requires make build-dist
	@printf "👉 Creating zip files for distribution...\n"
	$(call exec_cmd, mkdir -p $(DIST_ASSETS_DIR))
	$(foreach GOOS, $(GO_OS), \
		$(foreach GOARCH, $(GO_ARCH), \
			$(call exec_cmd, zip --junk-paths $(DIST_ASSETS_DIR)/$(PROJECT_NAME)-$(GOOS)-$(GOARCH).zip $(DIST_DIR)/$(PROJECT_NAME)-$(GOOS)-$(GOARCH)$(call bin_ext,$(GOOS)) README.md CHANGELOG.md LICENSE NOTICE server.yaml metrics.yaml) \
			$(call exec_cmd, cd $(DIST_ASSETS_DIR) && shasum -a 256 $(PROJECT_NAME)-$(GOOS)-$(GOARCH).zip > $(PROJECT_NAME)-$(GOOS)-$(GOARCH).zip.sha256) \
		) \
	)

###############################################################################
##@ Container commands

# --format docker: the OCI image format has no HEALTHCHECK.
.PHONY: container-build
container-build: ## Build the container images. Requires make build-dist
	@printf "👉 Building container images...\n"
	$(foreach OS, $(CONTAINER_OS), \
		$(foreach ARCH, $(CONTAINER_ARCH), \
			$(call exec_cmd, podman build \
				--format docker \
				--platform $(OS)/$(ARCH) \
				--build-arg OS=$(OS) \
				--build-arg ARCH=$(ARCH) \
				--tag $(CONTAINER_NAMESPACE)/$(CONTAINER_IMAGE_NAME):$(GIT_VERSION)-$(OS)-$(ARCH) \
				--file ./Containerfile . \
			) \
		) \
	)

# The credentials are read by the shell, not expanded by make: exec_cmd prints
# the command it ran.
.PHONY: container-login
container-login: ## Login to the container registries. Requires REPOSITORY_REGISTRY_USERNAME and REPOSITORY_REGISTRY_TOKEN env vars
	@printf "👉 Logging in to container registry...\n"
	$(foreach REPO, $(CONTAINER_REPOS), \
		$(call exec_cmd, printenv REPOSITORY_REGISTRY_TOKEN | podman login $(REPO) --username "$$REPOSITORY_REGISTRY_USERNAME" --password-stdin) \
	)

.PHONY: container-publish
container-publish: ## Publish the multi-arch image as :$(GIT_VERSION) and :latest. Requires make container-build
	@printf "👉 Publishing container images...\n"
	$(foreach REPO, $(CONTAINER_REPOS), \
		$(eval MANIFEST := $(REPO)/$(CONTAINER_NAMESPACE)/$(CONTAINER_IMAGE_NAME)) \
		$(call exec_cmd, podman manifest rm $(MANIFEST):$(GIT_VERSION) || true) \
		$(call exec_cmd, podman manifest create $(MANIFEST):$(GIT_VERSION)) \
		$(foreach OS, $(CONTAINER_OS), \
			$(foreach ARCH, $(CONTAINER_ARCH), \
				$(call exec_cmd, podman manifest add --os=$(OS) --arch=$(ARCH) $(MANIFEST):$(GIT_VERSION) containers-storage:localhost/$(CONTAINER_NAMESPACE)/$(CONTAINER_IMAGE_NAME):$(GIT_VERSION)-$(OS)-$(ARCH)) \
			) \
		) \
		$(call exec_cmd, podman manifest push --all $(MANIFEST):$(GIT_VERSION) docker://$(MANIFEST):$(GIT_VERSION)) \
		$(call exec_cmd, podman manifest push --all $(MANIFEST):$(GIT_VERSION) docker://$(MANIFEST):latest) \
	)

###############################################################################
##@ Tools commands
.PHONY: install-golangci-lint
install-golangci-lint: ## Install golangci-lint (https://golangci-lint.run/)
	$(call ensure_tool,golangci-lint,github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0)

.PHONY: install-betteralign
install-betteralign: ## Install betteralign (https://github.com/dkorunic/betteralign)
	$(call ensure_tool,betteralign,github.com/dkorunic/betteralign/cmd/betteralign@v0.16.3)

.PHONY: install-govulncheck
install-govulncheck: ## Install govulncheck (https://pkg.go.dev/golang.org/x/vuln/cmd/govulncheck)
	$(call ensure_tool,govulncheck,golang.org/x/vuln/cmd/govulncheck@latest)

###############################################################################
##@ Support Commands
.PHONY: clean
clean: ## Remove the build artifacts
	@printf "👉 Cleaning environment...\n"
	$(call exec_cmd, rm -rf $(BUILD_DIR) $(DIST_DIR))

.PHONY: help
help: ## Display this help
	@awk 'BEGIN {FS = ":.*##"; \
		printf "Usage: make \033[36m<target>\033[0m\n"} /^[a-zA-Z_-]+:.*?##/ \
		{ printf "  \033[36m%-22s\033[0m %s\n", $$1, $$2 } /^##@/ \
		{ printf "\n\033[1m%s\033[0m\n", substr($$0, 5) }' \
		$(MAKEFILE_LIST)
