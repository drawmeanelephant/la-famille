---
date: "2026-07-09"
title: "Terminal UI Guide"
description: "Build and preview a site, inspect diagnostics, and take Raoul(s) for a spin with the La Famille terminal shortcuts."
author: "Jules"
---

# Interactive Terminal UI (TUI)

La Famille features an interactive, full-screen Terminal UI built with the `Bubbletea` framework. The TUI provides a visual, menu-driven alternative to the standard CLI commands, making it easier to manage your workspace and view project statistics.

<div class="bg-info/10 border-l-4 border-info p-4 my-6">
  <strong>Tip:</strong> The TUI is fully interactive and uses keyboard navigation. It acts as a wrapper around the core CLI commands, giving you a more visual experience.
</div>

## Launching the TUI

To launch the TUI, use the `tui` subcommand:

```bash
go run ./cmd/la-famille tui
```

The application will take over your terminal screen (using `tea.WithAltScreen()`) and present you with the main menu.

*Press `q` on the main menu or `Ctrl+C` anywhere to quit. `Esc` closes the menu; `m` opens it again.*

## Main Menu Options

The main menu allows you to navigate through the core features of the application using the `up` and `down` arrow keys and pressing `Enter` to select.

<div class="grid grid-cols-1 md:grid-cols-2 gap-4 my-6">

<div class="card bg-base-200 shadow-sm border border-base-300">
  <div class="card-body p-4">
    <h3 class="card-title text-lg mb-2">1. Build Site</h3>
    <p class="text-sm">Executes the standard site generation pipeline. This is visually equivalent to running <code>go run ./cmd/la-famille build</code>. It processes your markdown files, creates the HTML output in the <code>public/</code> folder, and generates the necessary metadata graphs.</p>
  </div>
</div>

<div class="card bg-base-200 shadow-sm border border-base-300">
  <div class="card-body p-4">
    <h3 class="card-title text-lg mb-2">2. RAG Export</h3>
    <p class="text-sm">Triggers the Retrieval-Augmented Generation (RAG) export logic. This extracts the content and structure of your site into specialized LLM-friendly formats located in the <code>rag-archive/</code> directory.</p>
  </div>
</div>

<div class="card bg-base-200 shadow-sm border border-base-300">
  <div class="card-body p-4">
    <h3 class="card-title text-lg mb-2">3. Serve Site</h3>
    <p class="text-sm">Starts the built-in local development server.</p>
    <ul class="text-sm list-disc pl-4 mt-2">
      <li>This will run an HTTP server pointing to your <code>public/</code> directory in the background.</li>
      <li>The Skater rides alongside the preview URL, server status and latest build stats.</li>
      <li>Press <code>q</code> or <code>Esc</code> to stop the server and return to the main menu.</li>
    </ul>
  </div>
</div>

<div class="card bg-base-200 shadow-sm border border-base-300">
  <div class="card-body p-4">
    <h3 class="card-title text-lg mb-2">4. Toggle Watch Mode</h3>
    <p class="text-sm">Enable Watch Mode before choosing Serve Site to watch for file changes.</p>
    <ul class="text-sm list-disc pl-4 mt-2">
      <li>This will run an HTTP server pointing to your <code>public/</code> directory and automatically rebuild the site when content or templates change.</li>
      <li>The Skater does a kickflip after a clean rebuild. If a rebuild fails, the Janitor steps in. Press <code>d</code> for diagnostics.</li>
      <li>Press <code>q</code> or <code>Esc</code> to stop the server and return to the main menu.</li>
    </ul>
  </div>
</div>

<div class="card bg-base-200 shadow-sm border border-base-300">
  <div class="card-body p-4">
    <h3 class="card-title text-lg mb-2">5. Stats</h3>
    <p class="text-sm">Displays a statistics dashboard with insights about your generated site, including:</p>
    <ul class="text-sm list-disc pl-4 mt-2">
      <li>Last build time (in milliseconds)</li>
      <li>Total pages generated</li>
      <li>Error count</li>
      <li>RAG token estimations (approximated from exported RAG markdown bundle sizes)</li>
    </ul>
    <p class="text-sm mt-2 italic">This screen updates live automatically when using watch mode.</p>
  </div>
</div>

<div class="card bg-base-200 shadow-sm border border-base-300">
  <div class="card-body p-4">
    <h3 class="card-title text-lg mb-2">6. Just Raoul</h3>
    <p class="text-sm">Give Raoul(s) the whole terminal.</p>
    <ul class="text-sm list-disc pl-4 mt-2">
      <li>Switch acts with the left and right arrows. Press <code>Space</code> for a trick or <code>p</code> to pause and resume.</li>
      <li>Press <code>q</code> or <code>Esc</code> to return to the main menu.</li>
    </ul>
  </div>
</div>

</div>

## Keybindings & Discoverability

### Changes

Select **Changes** or press `l` to inspect the last successful build against
its predecessor. `j`/`k` step through changed pages and files; `r` toggles the
regressions-only filter. Green means no regressions, while newly broken links
and other regressions appear in red. `d` still opens Diagnostics and returns
to Changes; `?` opens help. `q`/`Esc` returns to the menu.

The pane loads the saved `public/diff.json` on startup and updates after builds
and watcher rebuilds. Failed builds do not replace it. The first build sets a
baseline. Cache hits keep the ledger from the last build that actually ran.
Full details are available in `public/diff.txt`.

The footer shows shortcuts for the current screen. The selected menu item has a star, underline and background highlight.

| Key | Action | Where |
| --- | --- | --- |
| `↑` / `k` | Move selection up | Menu, Diagnostics |
| `↓` / `j` | Move selection down | Menu, Diagnostics |
| `Enter` / `Space` | Select command | Menu (when open) |
| `m` | Toggle octoburger menu open/closed | Menu |
| `←` / `→` | Switch acts | Just Raoul |
| `Space` | Perform the current act's trick | Just Raoul |
| `p` | Pause or resume Raoul, without stopping the server or watcher | Menu / Just Raoul / Serve |
| `d` | Toggle Diagnostics drawer (warnings → `Next:` hints) | Any screen |
| `w` | Toggle Watch Mode (auto-rebuild) | Menu / Stats / Diagnostics / Help |
| `?` / `h` | Open/close Help & Keybindings legend (one-line footer expands to full help) | Any screen |
| `c` | Clear diagnostics | Diagnostics drawer |
| `q` / `Esc` | Go back to main menu / close menu / quit (Esc closes menu, `q` on menu quits) | Any screen |
| `Ctrl+C` | Force quit application | Any screen |

Press `?` or `h` from any screen to expand the footer help line into the full `Help` screen; press `?`, `h`, `Esc`, or `q` to return to the previous screen. Press `w` to toggle Watch Mode without opening the menu — the dashboard and serve screens reflect the state (`Watch Mode: ENABLED/DISABLED`).

## Diagnostics → Next Action

The Diagnostics drawer (`d`) is not a dead end — each finding links to the next CLI action:

*   **Broken internal link** → `la-famille check`
*   **Missing asset / large raster / suspicious image / case mismatch** → `la-famille check --asset-health`
*   **Frontmatter parse or validation warning** → `fix frontmatter in <path>`
*   **Case-only output collision** → `see docs/issues-420-422.md` (same file on case-insensitive filesystem; rename one path)

Warnings from the build (frontmatter fallback to raw markdown, case-only collision notices) are propagated into the drawer as `warning` entries with `Next:` hints and appear in `View` as `Next: <hint>` beneath each diagnostic plus `Source:` and `Action:` guidance.

## Mascot Integration
Raoul(s) changes costumes as you move through the menu. Open **Just Raoul** for
the top hat toss, the Skater's kickflip, the Maestro's crescendo and the
Janitor's bubble bath. The original little `@ @` octopus stands in when space
is tight or the terminal lacks 256-color support. Try a 110-column, 38-row
terminal for the arcade marquee and double-size stage.
