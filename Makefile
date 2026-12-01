# The pipeline lives here; CI and the agent cell both run these targets.
.PHONY: ci-quick ci-checks

ci-quick:
	gofmt -l . | tee /dev/stderr | (! read)
	go vet ./...
	go test -race -count=1 ./...

ci-checks: ci-quick
