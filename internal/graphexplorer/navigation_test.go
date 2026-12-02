package graphexplorer

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tbuddy/la-famille/internal/graph"
)

// Exercise the shipped controller and SVG when a local browser is available.
func TestExplorerNavigationInChromium(t *testing.T) {
	var chrome string
	for _, name := range []string{"chromium", "chromium-browser", "google-chrome", "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"} {
		path, err := exec.LookPath(name)
		if err == nil {
			chrome = path
			break
		}
	}
	if chrome == "" {
		t.Skip("Chromium is unavailable")
	}

	dir := t.TempDir()
	cfg := writeMinimumSite(t, dir)
	input := sampleInput(cfg)
	input.Graph.Edges = append(input.Graph.Edges, [2]string{"about", "index"}, [2]string{"about", "missing"})
	for i := 0; i < 25; i++ {
		id := fmt.Sprintf("chapter-%02d", i)
		input.Graph.Nodes[id] = graph.Node{Type: "page", Render: true}
		input.Meta[id] = map[string]interface{}{"title": "A guide chapter"}
	}
	input.Graph.Nodes["z-guide"] = graph.Node{Type: "page", Render: true}
	input.Meta["z-guide"] = map[string]interface{}{"title": "Guide"}
	res, err := Write(input)
	if err != nil {
		t.Fatal(err)
	}
	page := strings.Replace(string(mustRead(t, res.IndexPath)), "</body>", `<script src="/navigation.js" defer></script></body>`, 1)
	largePage := strings.Replace(page, `data-graph-data="data.json"`, `data-graph-data="data.json?large"`, 1)
	// Drive overview frames explicitly so the check does not depend on how
	// many frames headless Chromium paints before dumping the DOM.
	largePage = strings.Replace(largePage, "</head>", `<script>
		const graphFrames = new Map();
		let nextGraphFrame = 0;
		window.requestAnimationFrame = callback => {
			graphFrames.set(++nextGraphFrame, callback);
			return nextGraphFrame;
		};
		window.cancelAnimationFrame = id => graphFrames.delete(id);
		window.stepGraphFrame = () => {
			const callbacks = Array.from(graphFrames.values());
			graphFrames.clear();
			callbacks.forEach(callback => callback());
		};
	</script></head>`, 1)
	for i := 0; i < 490; i++ {
		input.Graph.Nodes[fmt.Sprintf("archive-%03d", i)] = graph.Node{Type: "page", Render: true}
	}
	largeData, err := json.Marshal(BuildData(cfg, input.Graph, input.Meta, input.PageOutputs))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/graph/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/graph/data.json" {
			if r.URL.Query().Has("large") {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write(largeData)
			} else {
				http.ServeFile(w, r, res.DataPath)
			}
			return
		}
		w.Header().Set("Content-Type", "text/html")
		if r.URL.Query().Has("large") {
			_, _ = fmt.Fprint(w, largePage)
			return
		}
		_, _ = fmt.Fprint(w, page)
	})
	mux.Handle("/assets/", http.StripPrefix("/assets/", http.FileServer(http.Dir(filepath.Join(repoRoot(t), "assets")))))
	mux.HandleFunc("/navigation.js", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "testdata/navigation.js")
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	t.Run("navigation", func(t *testing.T) {
		runNavigationCheck(t, chrome, server.URL+"/graph/")
	})
	t.Run("large overview", func(t *testing.T) {
		runNavigationCheck(t, chrome, server.URL+"/graph/?large&node=index&focus=true")
	})
}

func runNavigationCheck(t *testing.T, chrome, url string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	// #nosec G204 -- chrome comes from exec.LookPath and the URL is local test data.
	cmd := exec.CommandContext(ctx, chrome, "--headless", "--disable-gpu", "--no-sandbox", "--disable-dev-shm-usage",
		"--user-data-dir="+t.TempDir(), "--virtual-time-budget=5000", "--dump-dom", url)
	output, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(output), `data-navigation-result="passed"`) {
		result := strings.SplitN(string(output), "<body", 2)
		if len(result) == 2 {
			t.Fatalf("browser check: %s", strings.SplitN(result[1], ">", 2)[0])
		}
		t.Fatalf("browser returned %d bytes without a body", len(output))
	}
}
