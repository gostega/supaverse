# supaverse — the same verbs as the sibling repos.
.PHONY: build test check bundles backtest vet

## build: the CLI as ./supaverse
build:
	CGO_ENABLED=0 go build -o supaverse ./cmd/supaverse

## test: go vet and every test, including the check that bundles/ is current
test: vet
	go test ./...

vet:
	go vet ./...

## check: validate every example world
check:
	@for w in spec/worlds/*.yaml; do go run ./cmd/supaverse check $$w || exit 1; done

## bundles: regenerate the committed fixture bundles (after a deliberate change and a version bump)
bundles:
	go run ./cmd/supaverse bundle spec/worlds/toy-gateway.yaml --out bundles/toy-gateway --force

## backtest: blast-radius's harness over the toy bundle, answer key and observed (needs ../blast-radius at the pinned commit, or $$BLAST_RADIUS)
backtest:
	scripts/backtest.sh bundles/toy-gateway
