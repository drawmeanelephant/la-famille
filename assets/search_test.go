package siteassets_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/tbuddy/la-famille/internal/config"
	"github.com/tbuddy/la-famille/internal/generator"
)

// Check the links a reader gets, not just the escaped paths in search.json.
func TestSearchLinksInChromium(t *testing.T) {
	var chrome string
	for _, name := range []string{"chromium", "chromium-browser", "google-chrome", "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"} {
		if path, err := exec.LookPath(name); err == nil {
			chrome = path
			break
		}
	}
	if chrome == "" {
		t.Skip("Chromium is unavailable")
	}

	for _, layout := range []string{"layout", "layout-octoburger"} {
		t.Run(layout, func(t *testing.T) {
			cfg := config.DefaultConfig()
			cfg.ProjectRoot = t.TempDir()
			cfg.ContentDir = filepath.Join(cfg.ProjectRoot, "content")
			cfg.OutputDir = filepath.Join(cfg.ProjectRoot, "public")
			cfg.AssetDir = filepath.Join(cfg.ProjectRoot, "assets")
			cfg.SiteURL = "https://example.org/port"
			cfg.Template = filepath.Join("..", "templates", layout+".html")
			if err := os.MkdirAll(cfg.ContentDir, 0755); err != nil {
				t.Fatal(err)
			}
			body := "---\ntitle: Tide\ntags: [\"mar\\u00e9e\"]\n---\nHigh water."
			if err := os.WriteFile(filepath.Join(cfg.ContentDir, "high water.md"), []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := generator.Build(cfg); err != nil {
				t.Fatal(err)
			}
			page, err := os.ReadFile(filepath.Join(cfg.OutputDir, "high water", "index.html"))
			if err != nil {
				t.Fatal(err)
			}
			mux := http.NewServeMux()
			mux.Handle("/port/", http.StripPrefix("/port", http.FileServer(http.Dir(cfg.OutputDir))))
			mux.HandleFunc("/test", func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write(page)
				_, _ = fmt.Fprint(w, `<script>
					addEventListener("load", () => {
						const input = document.querySelector("#site-search");
						new MutationObserver(() => {
							document.body.dataset.links = Array.from(
								document.querySelectorAll("#search-results-list a"), a => a.pathname
							).join(" ");
						}).observe(document.querySelector("#search-results-list"), {childList: true});
						input.value = "Tide";
						input.dispatchEvent(new Event("input"));
					});
				</script>`)
			})
			server := httptest.NewServer(mux)
			defer server.Close()
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			args := []string{"--headless", "--disable-gpu", "--user-data-dir=" + t.TempDir()}
			if runtime.GOOS == "linux" && os.Getenv("GITHUB_ACTIONS") == "true" {
				// Match the graph test's runner options only for this local CI fixture.
				args = append(args, "--no-sandbox", "--disable-dev-shm-usage")
			}
			args = append(args, "--virtual-time-budget=5000", "--dump-dom", server.URL+"/test")
			// #nosec G204 -- local Chromium and a loopback fixture.
			cmd := exec.CommandContext(ctx, chrome, args...)
			var stderr strings.Builder
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("Chromium: %v\n%s", err, stderr.String())
			}
			_, result, ok := strings.Cut(string(out), `data-links="`)
			links, _, _ := strings.Cut(result, `"`)
			if !ok || links != "/port/high%20water/ /port/tags/mar%C3%A9e/" {
				t.Fatalf("search result and badge paths: %q", links)
			}
		})
	}
}
