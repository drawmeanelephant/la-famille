# Graph exploration on chore/freshen-ci-lint

## Interaction and state

- Keep one canvas Tab stop for camera keys and one visible page Tab stop. On pages, arrows move toward the closest page in that direction, penalizing lateral travel. Enter or Space selects and retains map focus. Tab reaches details. Restore the current page across redraws, falling back to selection or the first visible page. Return from details to the map.
- Show the selected title and a View details control above the phone canvas. Keep the action available immediately after map nodes on desktop. Search and relationship links continue to open the selected details.
- Offer up to three connected rendered pages in the unselected panel, highest total inbound/outbound count first. Search all matching eligible pages and rank exact title/ID, then prefix, then other text/metadata matches before taking twenty. Hold an existing overview camera while typing. Keep native editing keys and existing metadata syntax.
- For dense mixed maps (over 24 pages and over 12 unlinked), initially hide unlinked pages behind a counted toggle. Queries and selected unlinked pages bypass this overview preference. Classification and orphan filters still apply. Small and wholly unlinked maps remain usable on entry.
- In focus view, anchor the selected page between incoming-only and outgoing-only pages. Put reciprocal neighbors in a separate group. Draw only links incident on the selection, with arrowheads for each direction. Stable ID ordering gives repeatable geometry. Preserve overview coordinates separately. Large sites open search-first, then use focus view on the first selection without running the overview simulation. Explicitly leaving focus enables the overview.
- Retain node and focus query parameters, unrelated parameters, native modified link clicks and Back/Forward. Search and overview filters remain local. Starting a search on a normal-sized site leaves focus. On large sites, suggestions search all eligible pages while the current neighborhood stays visible until the next selection.

## Verification and compatibility

Add same-package regression coverage for generated controls and interactive behavior. Exercise the generated page on desktop and phone, including keyboard focus, native search keys, isolated pages, direct/history navigation, directional edges, and the large-site path. Run go test ./... and go vet ./....

No breaking changes expected to site generation, SVG asset paths, JSON schema, public URLs or runtime dependencies. Default visibility and keyboard navigation change as described above.

## Results

- The generated 178-page site starts with 74 connected pages and offers all 104 unlinked pages through its counted toggle. CLI Reference focus contains 11 incident links.
- Chromium verified one page Tab stop, directional focus, keyboard selection, suggestions ranked before the cap, reciprocal neighbors, deep links, history, and navigation between map and details. The optional same-package Chromium test exercises the shipped controller and skips when Chromium is unavailable.
- At 1280 and 390 CSS pixels wide, measured visible SVG text stayed inside the fitted canvas. Phone focus arrowheads measured 6 CSS pixels. A large-site fixture ran zero layout animation frames on initial load, first selection, and subsequent search until the overview was explicitly requested.
- go test ./..., go vet ./..., git diff --check and format_check.sh passed.

## PR review and upgrade compatibility

The PR branch is `feat/graph-explorer-navigation`. Older versions of `init`
wrote the bundled graph files into each site. The new template requires the
updated bundle. Match known older stock files by their content hashes and
publish current embedded bytes at the same output paths. Keep site source
files and edited overrides intact. Cover the upgrade with a fixture from a
released version. Update the publishing docs to describe the actual payload
and note that customized overrides must support the current template.

The review also reproduced missing search feedback in large-site focus and
queries entered before the payload arrived. Show search feedback independently
of the graph and start layout only after the payload has loaded.

The upgrade test failed against the original copier and passed after the
fix. A CLI build of a scaffold with v0.2.0 graph assets published the current
bundle and preserved the source copies. Chrome verified both search cases,
and the flagship site passed `publish-check`.

## PR #686 review follow-up

Keep the overview layout running when a reader takes control of the camera.
Carry active searches from focus mode into the overview and preserve native
modified clicks on details links. Stop `init` from copying graph assets into
new site sources so future builds publish the matched compiler bundle.
Existing custom assets, generated paths, and the graph payload stay compatible.

Extend the browser fixture to check early camera interaction, the large-site
search transition, and modified clicks. Verify that fresh `init` omits graph
source files and that the subsequent build still publishes both assets.

The original code failed the new init and Chromium checks. After the fixes,
the 520-page fixture retained the search and completed the layout after zoom.
The fresh-scaffold smoke test verified both graph assets at their public
paths and passed `publish-check`.
