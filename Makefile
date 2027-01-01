# Copyright (c) Greg PFISTER. FSL-1.1-MIT.

BINARY_NAME := hscli
BIN_DIR := bin
CERTS_DIR := .certs
CODESIGN_IDENTITY ?= HSCLI Local Dev Signing
PFX_PATH := $(CERTS_DIR)/hscli-dev.pfx
PFX_PASSWORD ?= hscli-dev-local

ifeq ($(OS),Windows_NT)
	TARGET_OS := Windows
	BIN_EXT := .exe
else
	TARGET_OS := $(shell uname -s)
	BIN_EXT :=
endif

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
LDFLAGS := -s -w \
	-X github.com/gpfister/hs-coach-cli/internal/infrastructure/buildinfo.Version=$(VERSION) \
	-X github.com/gpfister/hs-coach-cli/internal/infrastructure/buildinfo.Commit=$(COMMIT)

.DEFAULT_GOAL := info
.PHONY: all info build test lint clean generate-keys sign

all: lint test build sign ## Run lint, test, build, and sign sequentially

info: ## Show available Makefile targets and descriptions
	@echo "hs-coach-cli Makefile targets:"
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z0-9_-]+:.*## / {printf "  %-16s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

build: ## Build the hscli binary into ./bin/
	@mkdir -p $(BIN_DIR)
	go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/$(BINARY_NAME)$(BIN_EXT) ./cmd/hscli

test: ## Run all unit tests with race detection
	go test -v -race ./...

lint: ## Run golangci-lint across the repository
	golangci-lint run

clean: ## Remove build and coverage artifacts
	rm -rf $(BIN_DIR) coverage.out coverage.html

generate-keys: ## Generate a local self-signed code-signing certificate for the current OS
ifeq ($(TARGET_OS),Darwin)
	@mkdir -p $(CERTS_DIR)
	@printf '[req]\ndistinguished_name=dn\n[dn]\n[ext]\nbasicConstraints=CA:FALSE\nkeyUsage=digitalSignature\nextendedKeyUsage=codeSigning\n' > $(CERTS_DIR)/codesign.cnf
	openssl req -x509 -newkey rsa:2048 -nodes -days 365 \
		-keyout $(CERTS_DIR)/hscli-dev.key -out $(CERTS_DIR)/hscli-dev.crt \
		-subj "/CN=$(CODESIGN_IDENTITY)" -extensions ext -config $(CERTS_DIR)/codesign.cnf
	openssl pkcs12 -export -legacy -out $(CERTS_DIR)/hscli-dev.p12 \
		-inkey $(CERTS_DIR)/hscli-dev.key -in $(CERTS_DIR)/hscli-dev.crt \
		-passout pass:$(PFX_PASSWORD)
	security import $(CERTS_DIR)/hscli-dev.p12 -k "$$HOME/Library/Keychains/login.keychain-db" \
		-P "$(PFX_PASSWORD)" -T /usr/bin/codesign
	@echo "Imported '$(CODESIGN_IDENTITY)' into login.keychain-db"
else ifeq ($(TARGET_OS),Windows)
	@mkdir -p $(CERTS_DIR)
	powershell -NoProfile -NonInteractive -Command "\
		$$cert = New-SelfSignedCertificate -Type CodeSigningCert -Subject 'CN=$(CODESIGN_IDENTITY)' -CertStoreLocation 'Cert:\CurrentUser\My'; \
		$$pwd = ConvertTo-SecureString -String '$(PFX_PASSWORD)' -Force -AsPlainText; \
		Export-PfxCertificate -Cert $$cert -FilePath '$(PFX_PATH)' -Password $$pwd | Out-Null; \
		Write-Host 'Generated $(PFX_PATH)'"
else
	@echo "Unsupported OS for local code signing: $(TARGET_OS)" && exit 1
endif

sign: ## Sign ./bin/hscli using the OS-native code-signing tool
ifeq ($(TARGET_OS),Darwin)
	@test -f $(BIN_DIR)/$(BINARY_NAME) || (echo "Error: $(BIN_DIR)/$(BINARY_NAME) not found. Run 'make build' first." && exit 1)
	codesign --force --sign "$(CODESIGN_IDENTITY)" $(BIN_DIR)/$(BINARY_NAME)
else ifeq ($(TARGET_OS),Windows)
	@test -f $(BIN_DIR)/$(BINARY_NAME).exe || (echo "Error: $(BIN_DIR)/$(BINARY_NAME).exe not found. Run 'make build' first." && exit 1)
	@powershell -NoProfile -NonInteractive -Command "\
		if (Get-Command signtool.exe -ErrorAction SilentlyContinue) { \
			signtool.exe sign /f '$(PFX_PATH)' /p '$(PFX_PASSWORD)' /fd SHA256 '$(BIN_DIR)\$(BINARY_NAME).exe'; \
		} else { \
			$$pwd = ConvertTo-SecureString -String '$(PFX_PASSWORD)' -Force -AsPlainText; \
			$$cert = New-Object System.Security.Cryptography.X509Certificates.X509Certificate2('$(PFX_PATH)', $$pwd); \
			Set-AuthenticodeSignature -FilePath '$(BIN_DIR)\$(BINARY_NAME).exe' -Certificate $$cert | Out-Null; \
		}"
else
	@echo "Unsupported OS for local code signing: $(TARGET_OS)" && exit 1
endif
