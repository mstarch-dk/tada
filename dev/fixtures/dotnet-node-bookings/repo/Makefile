.PHONY: install build test test-api test-web lint

install:
	cd api && dotnet restore --locked-mode
	cd web && npm ci --no-audit --no-fund

build:
	cd api && dotnet build
	cd web && npm run build

test: test-api test-web

# Needs DATABASE; see AGENTS.md.
test-api:
	cd api && dotnet test

test-web:
	cd web && npm test

lint:
	cd api && dotnet format --verify-no-changes
	cd web && npm run lint
