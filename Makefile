.PHONY: test test-coverage fmt vet quality wiki clean

test: ## Run the tests
	go test ./...

test-coverage: ## Run tests with a coverage profile
	go test -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out

fmt: ## Format the code
	gofmt -w .

vet: ## Run go vet
	go vet ./...

quality: vet test ## Vet and test

wiki: ## Check local wiki pages
	wiki/scripts/update-wiki.sh

clean: ## Remove coverage output
	rm -f coverage.out coverage.html
	go clean ./...
