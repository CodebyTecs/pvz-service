#!/usr/bin/env bash
set -euo pipefail

if ! command -v protoc-gen-go >/dev/null 2>&1; then
  GOBIN="$(go env GOPATH)/bin" go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.11
fi
if ! command -v protoc-gen-go-grpc >/dev/null 2>&1; then
  GOBIN="$(go env GOPATH)/bin" go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.5.1
fi
export PATH="$(go env GOPATH)/bin:$PATH"

protoc \
  --go_out=. \
  --go_opt=module=github.com/tecs/pvz-service \
  --go-grpc_out=. \
  --go-grpc_opt=module=github.com/tecs/pvz-service \
  api/proto/pvz.proto
