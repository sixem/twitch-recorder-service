# Testing

This project uses Go's standard test tooling.

Run all tests from repository root:

```bash
go test ./...
```

Useful variants:

```bash
go test ./... -v
go test ./... -count=1
go test ./internal/webhook -v
```

Run static analysis:

```bash
go vet ./...
```

## Notes

* Use `-count=1` when you want to bypass cached results.
* Focus package runs (for example `./internal/webhook`) for faster iteration when working in one area.
