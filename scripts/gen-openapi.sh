#!/usr/bin/env bash
set -euo pipefail

go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.4.1 \
  -config api/openapi/oapi-codegen.yaml \
  api/openapi/swagger.yaml
