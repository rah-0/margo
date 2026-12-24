# Testing

Run the commands below from the repository root. Tests live in the nested
`tests` module, so `go test ./...` at the root does not run them.

## Unit tests

Unit tests need no database or Docker; fake drivers stand in for MariaDB.

```bash
GOWORK=off go -C tests test -count=1 -race -cover -covermode=atomic \
  -coverpkg=github.com/rah-0/margo/... ./...
```

## MariaDB integration

Needs Docker; the suite starts and removes its own MariaDB containers, so no
database or credentials are needed. It covers migrations, generation, generated
CRUD and named queries, multi-row writes, query verification, and the
[examples](../examples/README.md).

```bash
GOWORK=off go -C tests test -tags=integration -count=1 -race -cover -covermode=atomic \
  -coverpkg=github.com/rah-0/margo/... ./integration
```

## Static checks

Check the production module and ordinary and tagged test packages:

```bash
GOWORK=off go vet ./...
GOWORK=off go -C tests vet ./...
GOWORK=off go -C tests vet -tags=integration ./integration
GOWORK=off go -C tests vet -tags=benchmark ./benchmark
```

## Benchmarks

Compile the optional benchmark harness without running its database benchmarks:

```bash
GOWORK=off go -C tests test -tags=benchmark -run '^$' -count=1 -race -cover -covermode=atomic \
  -coverpkg=github.com/rah-0/margo/... ./benchmark
```

See [BENCHMARKS.md](../BENCHMARKS.md) for benchmark execution commands,
methodology, and recorded results.
