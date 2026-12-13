# t3/raoul-after-dark

Give Raoul(s) a starring role in the terminal without changing how sites build or serve.

1. Compare line art, a pixel sprite, and the existing miniature at terminal aspect ratio.
   Use the flagship hat, monocle and documented personalities as references.
2. Exercise navigation, compact window bounds and animation through Bubble Tea messages.
3. Share the performance across the dashboard, Just Raoul, tasks and preview.
   Keep the original miniature for small panes and colorless terminals. Avoid disk reads
   on animation ticks, duplicate timers and movement in paused or hidden views.
4. Drive the built binary in a PTY, inspect frames, run Go tests, vet and formatting.

Static output: update the TUI guide (page text and derived indexes); no changes to
generator behavior, assets, themes, configuration or dependencies.

## Verification

The original menu took 35 lines at 50x24. The compact view now fits, and
`go test ./cmd/la-famille -run TestRaoul` exercises the size boundaries, clock,
act controls and watch reactions. A live PTY run at 50x24, 80x24 and 110x37
covered the original miniature, the pixel stage and the double-size show.
The watch preview updated from seven to eight pages after adding a file.
The full suite and `./format_check.sh` passed.
