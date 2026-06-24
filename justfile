# ebay-reprice — task runner
# Run `just` or `just --list` to see available recipes.

# Default: show the list
default:
    @just --list

# Build the binary into ./ebay-reprice
build:
    go build -o ebay-reprice .

# Run the TUI (requires credentials + `just login` first)
run *ARGS:
    go run . {{ARGS}}

# One-time OAuth consent flow
login:
    go run . login

# Run all tests
test:
    go test ./...

# Run tests with the race detector and coverage
test-race:
    go test -race -cover ./...

# Write an HTML coverage report to coverage.html and open it
cover:
    go test -coverprofile=coverage.out ./...
    go tool cover -html=coverage.out -o coverage.html
    @echo "wrote coverage.html"

# Static analysis
vet:
    go vet ./...

# Format all Go files
fmt:
    gofmt -w .

# Check formatting (fails if anything is unformatted)
fmt-check:
    @test -z "$(gofmt -l .)" || (echo "unformatted files:"; gofmt -l .; exit 1)

# Tidy module dependencies
tidy:
    go mod tidy

# Everything CI should run
ci: fmt-check vet test-race

# Remove build artifacts
clean:
    rm -f ebay-reprice coverage.out coverage.html

# Print the Go vendorHash for the nix buildGoModule wiring.
# Useful when go.sum changes — paste the result into nix/packages.nix.
vendor-hash:
    @nix run nixpkgs#nix-prefetch -- \
        '{ sha256 }: (import <nixpkgs> {}).buildGoModule { pname = "ebay-reprice"; version = "fork"; src = ./.; vendorHash = sha256; }' \
        2>/dev/null || echo "install nix-prefetch, or use the fakeHash trick in the README"
