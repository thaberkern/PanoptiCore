package api

import _ "embed"

// OpenAPIV1YAML holds the embedded OpenAPI 3.1 specification for /api/v1.
//
//go:embed openapi.v1.yml
var OpenAPIV1YAML []byte
