# Graph explorer navigation and visual refresh

## Plan

1. Add package tests for the generated graph controls and search semantics.
2. Make search and the map controls easy to find, and give page details a
   dedicated panel with a clear path to open a page or follow a connection.
3. Keep the SVG camera stable during manual navigation. Support zoom, drag to
   pan, fit to view, and keyboard search, and reduce label density in overview.
4. Verify the generated graph at desktop and phone widths, and run the Go test
   suite and vet.

## Static asset pipeline impact

The existing graph HTML, payload, and CSS/JS paths stay in place, with no new
dependency or asset. The template and its graph CSS/JS should ship together.
Sites overriding the graph assets need to update those overrides to support the
new controls. Graph data, relative paths, and the explorer toggle keep their
existing contracts.

## Verification

- The package test detected the missing search and map controls before the
  refresh and passes against the generated page.
- A fresh build passed headless Chrome checks at desktop and phone widths
  for keyboard search, label reveal, mouse and touch pan, zoom, fit, page
  selection, focus mode, history, filters, the mobile detail link, and
  search-first mode.
- The Go test suite, vet, and the repository format check passed.
