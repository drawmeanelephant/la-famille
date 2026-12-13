# PR 688: Chromium startup on the hosted Go suite

The test-performance artifact for run 49143558503 shows both search browser
processes aborted before reporting paths. The graph browser tests passed.

- Bring the PR up to date with master. Match the graph fixture's Chromium
  launch options on Linux Actions only. Report browser stderr on failure.
- Keep both generated layouts, their assertions and the required check.
  No changes to production code, generated assets, routes or schemas.
- Run the search and graph browser tests, Go suite, vet and quality hook.
  Confirm the Linux result on the updated PR before merging.
