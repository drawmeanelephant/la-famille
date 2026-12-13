# Independent project qualification

Branch: `t3/independent-project-qualification`. Baseline: `3d2cb68`, same tree as `origin/master` at `93d337d`.

1. Compare contributor instructions, roadmap, release notes, CI, and implementation. Build and test source. Verify the native v0.2.0 archive before exercising it outside the source tree.
2. Author a connected site with `init` and `new`. Check actual pages, themes, graph and search in a browser. Drive the TUI, preview, watch and stop the processes.
3. Compare clean and incremental output trees after edits and moves. Check generated routes, ownership, invalid input, config, Ledger controls, RAG, packs and local subscriptions. Use disposable projects only.
4. Limit product changes to demonstrated problems. Run each new package test before and after its fix. Keep the shared roadmap, attribution and theme identity intact.
5. Run `go test ./...`, `go vet ./...`, `format_check.sh`, race and applicable integration checks. Package the site, captures, repeatable experiments, results and assessment separately from product changes.

Static-output risk: the shared search script and Octoburger's inline copy encode already escaped search paths again. Change those bytes only, preserving the index schema, routes, and existing project overrides. Test both widgets in Chromium on a subpath with a spaced page and an accented tag. No deployment.

Evidence: the browser requested `/tags/mar%25C3%25A9e/` (404) instead of `/tags/mar%C3%A9e/` (200). The released binary and source passed the independent build, Ledger, pack and watch controls with ASCII pack member names. USTAR's path limit is a separate format decision.
