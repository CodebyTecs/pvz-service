.PHONY: run test test-integration generate lint

run:
	go run ./cmd/pvz-service

generate:
	./scripts/gen-openapi.sh
	./scripts/gen-proto.sh

test:
	go test ./... -cover

test-integration:
	go test ./tests -run TestIntegrationReceptionFlow -v

lint:
	gofmt -w $(shell find . -name '*.go' -not -path './vendor/*')
