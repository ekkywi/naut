# Naut

> **A fast, lightweight, type-safe Go backend framework with batteries-included modularity and automatic OpenAPI 3.1 generation.**

[![Go Version](https://img.shields.io/badge/Go-1.22%2B-00ADD8?style=flat&logo=go)](https://go.dev/)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![OpenAPI 3.1](https://img.shields.io/badge/OpenAPI-3.1-6BA539?style=flat&logo=openapiinitiative)](https://spec.openapis.org/oas/v3.1.0)

**Naut** (*Nautical*) bridges the gap between lightweight **microservices** performance and **full-stack backend** productivity. Built on top of Go's standard `net/http` library and powered by Go Generics, Naut gives you end-to-end type safety, struct-tag validation, and interactive API documentation out of the box—without forcing heavy dependencies into your core service.

---

## Key Features

- **Fast & Lightweight Core:** Built directly on Go 1.22+ `net/http` with minimal overhead, zero reflection on the hot path, and full `http.Handler` compatibility.
- **Type-Safe Handlers & Auto-OpenAPI 3.1:** Define handlers using Go Generics (`Handler[In, Out]`). Naut automatically binds requests, validates inputs, serializes JSON responses, and generates live OpenAPI 3.1 specs with an embedded **Scalar** UI.
- **Opt-In Batteries-Included:** Need a database ORM, JWT authentication, Redis caching, or background workers? Import only the official modules you need via Go multi-module workspaces.
- **Microservices-Ready:** Built-in graceful shutdown, structured JSON logging (`log/slog`), health checks (`/healthz`), and standardized **RFC 9457** problem-detail error responses.

---

## Quick Start

### Installation

```bash
go get github.com/ekkywi/naut
```

### Example

```go
package main

import (
	"github.com/ekkywi/naut"
)

type GreetReq struct {
	Name string `json:"name" validate:"required,min=2"`
}

type GreetRes struct {
	Message string `json:"message"`
}

func GreetHandler(ctx *naut.Context, req GreetReq) (GreetRes, error) {
	return GreetRes{
		Message: "Ahoy, " + req.Name + "!",
	}, nil
}

func main() {
	app := naut.New(naut.Config{
		Title:   "Naut Service API",
		Version: "0.1.0",
		DocsURL: "/docs", // Serves interactive Scalar UI & /openapi.json
	})

	naut.Post(app, "/api/v1/greet", GreetHandler)

	app.Run(":8080")
}
```

Visit `http://localhost:8080/docs` to explore and test your auto-generated API documentation.

---

## Repository Architecture

Naut places its core package at the repository root (`github.com/ekkywi/naut`) and isolates optional modules inside `batteries/` using a **Go Multi-Module Workspace (`go.work`)** so importing the core engine never pulls in unnecessary third-party drivers:

```text
naut/                  # Core HTTP engine, Generics router, & RFC 9457 errors (package naut)
├── openapi/           # Startup reflection engine for OpenAPI 3.1 & Scalar UI
├── batteries/         # Optional, standalone Go modules (database, auth, cache, queue, telemetry)
├── cmd/naut/          # CLI tool for project scaffolding & code generation
└── examples/          # Reference implementations
```

---

## Roadmap

- [x] Project architecture & technical specification
- [ ] **v0.1.0:** Core Generics router, request validation, middleware, & RFC 9457 error handling
  - Done: RFC 9457 errors, request `Context`, middleware (`Logger`/`Recover`)
  - Next: Generics router, request validation, app lifecycle
- [ ] **v0.2.0:** Auto-OpenAPI 3.1 schema generator & Scalar UI integration
- [ ] **v0.3.0:** Official opt-in batteries (`database`, `auth`, `telemetry`)
- [ ] **v0.4.0:** `naut` CLI scaffolding & code generator

---

## Contributing

Contributions are welcome! Please ensure all pull requests pass `golangci-lint run` and include unit tests.

## License

Naut is open-source software licensed under the [MIT License](LICENSE).
