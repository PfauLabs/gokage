# Tools run through `go run module@version`, which builds them with the installed Go and not
# with the toolchain of go.mod. A linter older than the Go it reads fails, so all get the latter.
export GOTOOLCHAIN := `sed -n 's/^toolchain //p' go.mod`

staticcheck := "honnef.co/go/tools/cmd/staticcheck@v0.8.2"
golangci := "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0"

# Show the recipes
default:
    @just --list

# Everything CI checks: formatting, the linters, the tests, and gokage checking itself
check: vet staticcheck lint test race self

vet:
    go vet ./...

staticcheck:
    go run {{ staticcheck }} ./...

# golangci-lint with the linters of .golangci.yml, and gofmt
lint:
    go run {{ golangci }} run

# Unit and fixture tests. Without -count=1, go hashes every file that the fixtures have opened, to
# remember the result: 20 s on a laptop, and 90 s on the Windows runner
test *flags:
    go test -count=1 {{ flags }} ./...

# The race detector on what runs in parallel: loading, extraction and fixing. All fixtures
# would take minutes and go through the same code
race:
    go test -race ./internal/load ./internal/fix
    go test -race ./internal/fixtures -run 'TestDeterminism|TestFixtures/.*/reported'

# gokage built from this checkout checks this checkout with every rule
self:
    go run . check . --profile all

# Rewrite the expected output of the fixtures; read the diff afterwards
bless:
    GOKAGE_BLESS=1 go test ./...

# Build ./gokage
build:
    CGO_ENABLED=0 go build -trimpath -o gokage .
