# Stop the TUI watcher without a false error

Branch `t3/qualify-watch-shutdown`, based on `93d337d`.

In a fresh project, enable watch, serve, then press Esc. The preview stops, but the log reports `Watcher thread exited` at error level for `context canceled`.

Keep the CLI and TUI consistent. Exercise the watch callback synchronously in a package test with a canceled context and with a real setup error. Preserve the goroutine and shutdown order. No changes to generated assets or static routes.

Validate with the focused test, interactive preview shutdown, `go test ./...`, `go vet ./...`, the hook and race tests.
