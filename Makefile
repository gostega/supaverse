# supaverse — the same verbs as the sibling repos.
.PHONY: build run test check bundles backtest changelog vet worldview

## build: the CLI as ./supaverse
build:
	CGO_ENABLED=0 go build -o supaverse ./cmd/supaverse

## run: the CLI from source, e.g. make run ARGS="check spec/worlds/toy-gateway.yaml"
run:
	@go run ./cmd/supaverse $(or $(ARGS),help)

## test: go vet and every test, including the check that bundles/ is current
test: vet
	go test ./...

vet:
	go vet ./...

## check: validate every example world
check:
	@for w in spec/worlds/*.yaml; do go run ./cmd/supaverse check $$w || exit 1; done

## bundles: regenerate the committed fixtures (after a deliberate change and a version bump): a bundle for a world with customers, estate.json for one without
bundles:
	@for w in spec/worlds/*.yaml; do n=$$(basename $$w .yaml); \
	  if grep -q '^populations:' $$w; then go run ./cmd/supaverse bundle $$w --out bundles/$$n --force || exit 1; \
	  else mkdir -p bundles/$$n && go run ./cmd/supaverse estate $$w --out bundles/$$n/estate.json || exit 1; fi; done

## backtest: blast-radius's harness over every committed bundle, answer key and observed (needs ../blast-radius at the pinned commit, or $$BLAST_RADIUS)
backtest:
	@for r in bundles/*/registers; do scripts/backtest.sh $$(dirname $$r) || exit 1; done

## worldview: the World View spike on this machine, data computed from spec/worlds (ADDR=0.0.0.0:8441 to open it from another device)
ADDR ?= 127.0.0.1:8441
worldview:
	go run ./spike/worldview -addr $(ADDR)

## changelog: print the unreleased entry assembled from the commit trailers
changelog:
	@~/.claude/skills/james-dev-conventions/helpers/changelog.sh
