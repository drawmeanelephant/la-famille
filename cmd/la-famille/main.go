package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/tbuddy/la-famille/internal/logger"

	"github.com/spf13/cobra"

	"github.com/tbuddy/la-famille/internal/config"
	"github.com/tbuddy/la-famille/internal/generator"
	"github.com/tbuddy/la-famille/internal/ragexport"
	"github.com/tbuddy/la-famille/internal/runtimeassets"
	"github.com/tbuddy/la-famille/internal/watcher"
)

// cliState carries the cobra flag values and process-lifetime handles for one
// command tree. Flags are bound to its fields instead of package globals, so
// setupRootCmd, its handlers and main share state through the struct rather
// than through mutable package variables (#547).
type cliState struct {
	globalLogFile string
	contentDir    string
	outputDir     string
	assetDir      string
	templateFile  string
	siteURL       string
	configPath    string
	showVersion   bool
	versionJSON   bool
	// logFile holds the *os.File opened by logger.Setup during the CLI
	// persistent pre-run hook so main can close it before the process exits
	// (#546).
	logFile *os.File
}

// closeLogFile releases the file handle opened for --log-file once the process
// is done. It is a no-op when no log file was opened (#546).
func (st *cliState) closeLogFile() {
	if st.logFile != nil {
		_ = st.logFile.Close()
	}
}

func setupRootCmd(cfg config.Config) *cobra.Command {
	cmd, _ := setupRootCmdState(cfg)
	return cmd
}

// setupRootCmdState builds the command tree and returns the state it is bound
// to, so main can close process-lifetime handles. Tests that only need the
// tree keep calling setupRootCmd.
func setupRootCmdState(cfg config.Config) (*cobra.Command, *cliState) {
	st := &cliState{
		contentDir:   cfg.ContentDir,
		outputDir:    cfg.OutputDir,
		assetDir:     cfg.AssetDir,
		templateFile: cfg.Template,
		siteURL:      cfg.SiteURL,
		configPath:   cfg.ConfigPath,
	}

	// The TUI command is shared for historical reasons, so pass the same
	// bootstrapped configuration to it when the real binary constructs the
	// command tree. Unit tests that call setupRootCmd with an ad-hoc Config keep
	// the old direct-CWD loading behavior.
	tuiCfg := config.Config{}
	tuiCfgSet := false
	if cfg.ConfigPath != "" {
		tuiCfg = cfg
		tuiCfgSet = true
	}

	var rootCmd = &cobra.Command{
		Use:          "la-famille",
		Short:        "La Famille is a static site generator",
		SilenceUsage: true,
		// Errors are reported exactly once, by main, as a structured slog line.
		// Without this, cobra prints its own "Error: ..." for every failure in
		// a different shape, so a normal failure produced two lines in two
		// formats on stderr (#534).
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !st.showVersion && st.versionJSON {
				return fmt.Errorf("--json is only valid together with --version")
			}
			if st.showVersion {
				return writeBuildInfo(cmd.OutOrStdout(), st.versionJSON)
			}
			return cmd.Help()
		},
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			if cmd.Name() != "tui" {
				f, setupErr := logger.Setup(st.globalLogFile, false)
				if setupErr != nil {
					// Non-fatal: Setup falls back to os.Stderr, so the operator just
					// loses the file, not all output. Say so instead of dropping it.
					slog.Warn("Failed to open log file; falling back to stderr", "path", st.globalLogFile, "error", setupErr)
				}
				if f != nil {
					st.logFile = f
				}
			}
			return nil
		},
	}

	var buildCmd = &cobra.Command{
		Use:   "build",
		Short: "Build the static site",
		RunE: func(cmd *cobra.Command, _ []string) error {
			// loadProjectConfig already resolved --project-root from the
			// invocation directory; resolving the flag again would nest a
			// relative root under itself.
			cfg.ContentDir = resolveProjectPath(cfg.ProjectRoot, st.contentDir)
			cfg.OutputDir = resolveProjectPath(cfg.ProjectRoot, st.outputDir)
			cfg.AssetDir = resolveProjectPath(cfg.ProjectRoot, st.assetDir)
			cfg.Template = resolveProjectPath(cfg.ProjectRoot, st.templateFile)
			if cmd.Flags().Changed("site-url") || cmd.Flags().Changed("siteurl") {
				cfg.SiteURL = st.siteURL
				if err := cfg.ValidateSiteURL(); err != nil {
					return fmt.Errorf("invalid configuration: %w", err)
				}
			} else if cfg.SiteURL == "" {
				if envURL := os.Getenv("SITE_URL"); envURL != "" {
					cfg.SiteURL = envURL
					if err := cfg.ValidateSiteURL(); err != nil {
						return fmt.Errorf("invalid configuration: %w", err)
					}
				} else if envURL := os.Getenv("LA_FAMILLE_SITE_URL"); envURL != "" {
					cfg.SiteURL = envURL
					if err := cfg.ValidateSiteURL(); err != nil {
						return fmt.Errorf("invalid configuration: %w", err)
					}
				}
			}
			if err := cfg.ValidateResolved(); err != nil {
				return fmt.Errorf("invalid configuration: %w", err)
			}
			res, err := generator.Build(cfg)
			if err != nil {
				return err
			}
			cacheStatus := "miss"
			if res.CacheHit {
				cacheStatus = "hit"
			}
			// Content warnings are collected into BuildResult and cached, but
			// nothing reported them: a page whose frontmatter failed to parse
			// was published with its metadata cleared and its YAML showing as
			// body text, and the build said only "Build complete". On a cache
			// hit not even the per-file parse warning was re-emitted, so the
			// problem became invisible after the first run.
			for _, w := range res.Warnings {
				slog.Warn("Content warning", "detail", w)
			}
			slog.Info("Build complete", "pages", res.PageCount, "duration", res.Duration,
				"cache", cacheStatus, "warnings", len(res.Warnings))
			if len(res.Warnings) > 0 {
				slog.Info("Run `la-famille check` to see these as validation errors")
			}
			return nil
		},
	}

	buildCmd.Flags().StringVarP(&st.contentDir, "content", "c", cfg.ContentDir, "Directory containing markdown files")
	buildCmd.Flags().StringVarP(&st.outputDir, "output", "o", cfg.OutputDir, "Directory for generated static site")
	buildCmd.Flags().StringVar(&st.assetDir, "asset-dir", cfg.AssetDir, "Directory containing static assets")
	buildCmd.Flags().StringVarP(&st.templateFile, "template", "t", cfg.Template, "Path to HTML layout template")
	buildCmd.Flags().StringVarP(&st.siteURL, "site-url", "s", cfg.SiteURL, "Public base URL of the site")
	buildCmd.Flags().StringVar(&st.siteURL, "siteurl", cfg.SiteURL, "Public base URL of the site (alias for --site-url)")

	var initForce bool
	var initTheme string
	var initCmd = &cobra.Command{
		Use:   "init",
		Short: "Initialize default configuration",
		RunE: func(cmd *cobra.Command, _ []string) error {
			root := cfg.ProjectRoot
			if root == "" {
				root = "."
			}
			root, err := absolutePath(".", root)
			if err != nil {
				return fmt.Errorf("resolve project root: %w", err)
			}
			configFile := cfg.ConfigPath
			if configFile == "" {
				configFile = filepath.Join(root, "config.yaml")
			}
			if err := os.MkdirAll(filepath.Dir(configFile), 0755); err != nil {
				return fmt.Errorf("failed to create configuration directory: %w", err)
			}
			// Writing unconditionally replaced a customized config.yaml with
			// defaults and reported success, losing siteurl, output_dir and
			// every other setting the operator had chosen. Overwriting is now
			// something you ask for.
			if err := writeInitialConfig(configFile, initForce, initTheme); err != nil {
				return err
			}

			// --force replaces the selected config with the defaults. Use that
			// same default configuration for the scaffold paths below; otherwise
			// a previously customized or malformed config could cause init to
			// create directories that the newly written config does not use.
			initCfg, err := config.DefaultConfig().ResolvePaths(root)
			if err != nil {
				return fmt.Errorf("resolve default project paths: %w", err)
			}

			// The log names the template the chosen configuration actually
			// points at: a themed init used to say "Created default template"
			// while config.yaml referenced the theme layout (#513).
			tmplPath, themed := initTemplateTarget(initCfg.Template, initTheme)
			if _, err := os.Stat(tmplPath); os.IsNotExist(err) {
				if _, readErr := runtimeassets.DefaultTemplate(); readErr != nil {
					return fmt.Errorf("read embedded default template: %w", readErr)
				}
				if err := os.MkdirAll(filepath.Dir(tmplPath), 0755); err != nil {
					return fmt.Errorf("failed to create template directory: %w", err)
				}
				if themed {
					slog.Info("Created template", "theme", initTheme, "path", tmplPath)
				} else {
					slog.Info("Created default template", "path", tmplPath)
				}
			} else if err != nil {
				return fmt.Errorf("inspect default template %s: %w", tmplPath, err)
			}
			// The whole bundled packet is installed missing-only so frontmatter
			// `layout:` switching works across themes without a source checkout.
			bundled, err := runtimeassets.CuratedLayouts()
			if err != nil {
				return fmt.Errorf("read embedded bundled layouts: %w", err)
			}
			bundledFiles := make(map[string][]byte, len(bundled))
			for name, data := range bundled {
				bundledFiles[name+".html"] = data
			}
			if err := runtimeassets.InstallMissing(filepath.Dir(tmplPath), bundledFiles, 0600); err != nil {
				return fmt.Errorf("install bundled layouts: %w", err)
			}
			partials, err := runtimeassets.DefaultPartials()
			if err != nil {
				return fmt.Errorf("read embedded template partials: %w", err)
			}
			if err := runtimeassets.InstallMissing(filepath.Dir(tmplPath), partials, 0600); err != nil {
				return fmt.Errorf("install default template partials: %w", err)
			}

			cDir := initCfg.ContentDir
			if err := os.MkdirAll(cDir, 0755); err != nil {
				return fmt.Errorf("failed to create content directory: %w", err)
			}

			aDir := initCfg.AssetDir
			if err := os.MkdirAll(aDir, 0755); err != nil {
				return fmt.Errorf("failed to create assets directory: %w", err)
			}
			assetFiles, err := runtimeassets.DefaultAssetFiles()
			if err != nil {
				return fmt.Errorf("read embedded default assets: %w", err)
			}
			// The compiler publishes graph assets with its matching template.
			delete(assetFiles, "graph/explorer.css")
			delete(assetFiles, "graph/explorer.js")
			if err := runtimeassets.InstallMissing(aDir, assetFiles, 0644); err != nil {
				return fmt.Errorf("install default assets: %w", err)
			}

			// Starter pages are missing-only: a re-run or an init over an
			// existing site must never touch content the operator wrote.
			demos := demoContentFiles(initTheme, time.Now())
			created, err := scaffoldDemoContent(cDir, demos)
			if err != nil {
				return err
			}
			if len(created) > 0 {
				slog.Info("Scaffolded demo content", "files", strings.Join(created, ", "))
			}

			// Developer and agent guidance files are missing-only.
			rootCreated, err := scaffoldProjectRootFiles(root)
			if err != nil {
				return err
			}
			if len(rootCreated) > 0 {
				slog.Info("Scaffolded project files", "files", strings.Join(rootCreated, ", "))
			}

			out := cmd.OutOrStdout()
			displayRoot := displayPathFromCwd(root)
			if displayRoot == "" || displayRoot == "." {
				displayRoot = "the current directory"
			}
			fmt.Fprintln(out, "🐙 🍔 Welcome to La Famille!")
			fmt.Fprintf(out, "Your cozy corner of the web is ready in %s.\n\n", displayRoot)
			fmt.Fprintln(out, "Next steps to make it your home:")
			serveCmd := "la-famille serve --watch"
			newCmd := `la-famille new hello --title "Hello World"`
			checkCmd := "la-famille check"
			buildCmd := "la-famille build"
			if rootHint := projectRootHint(root); rootHint != "" {
				serveCmd = fmt.Sprintf("la-famille --project-root %s serve --watch", rootHint)
				newCmd = fmt.Sprintf(`la-famille --project-root %s new hello --title "Hello World"`, rootHint)
				checkCmd = fmt.Sprintf("la-famille --project-root %s check", rootHint)
				buildCmd = fmt.Sprintf("la-famille --project-root %s build", rootHint)
			}
			fmt.Fprintf(out, "  1. Preview your new space:   %s\n", serveCmd)
			fmt.Fprintf(out, "  2. Write your first story:   %s\n", newCmd)
			fmt.Fprintf(out, "  3. Tend your links & garden: %s\n", checkCmd)
			fmt.Fprintf(out, "  4. Bake the static site:     %s\n\n", buildCmd)
			fmt.Fprintln(out, "Tip: Open http://localhost:8080 once served — Raoul has the burgers ready.")

			return nil
		},
	}

	var ragOutputDir, ragContentDir, ragAssetDir, ragTemplateFile string
	var ragCmd = &cobra.Command{
		Use:   "rag",
		Short: "Export project files into RAG-friendly markdown bundles",
		RunE: func(_ *cobra.Command, _ []string) error {
			ragCfg := cfg
			if ragContentDir != "" {
				ragCfg.ContentDir = resolveProjectPath(ragCfg.ProjectRoot, ragContentDir)
			}
			if ragAssetDir != "" {
				ragCfg.AssetDir = resolveProjectPath(ragCfg.ProjectRoot, ragAssetDir)
			}
			if ragTemplateFile != "" {
				ragCfg.Template = resolveProjectPath(ragCfg.ProjectRoot, ragTemplateFile)
			}
			if ragOutputDir != "" {
				ragCfg.RagDir = resolveProjectPath(ragCfg.ProjectRoot, ragOutputDir)
			}
			if err := ragCfg.ValidateResolved(); err != nil {
				return fmt.Errorf("invalid configuration: %w", err)
			}
			slog.Info("Writing RAG archive", "output", ragCfg.RagDir)
			return ragexport.RunExport(ragCfg)
		},
	}
	ragCmd.Flags().StringVar(&ragOutputDir, "output", cfg.RagDir, "Directory for the RAG archive")
	ragCmd.Flags().StringVar(&ragContentDir, "content", cfg.ContentDir, "Directory containing Markdown files")
	ragCmd.Flags().StringVar(&ragAssetDir, "asset-dir", cfg.AssetDir, "Directory containing static assets")
	ragCmd.Flags().StringVar(&ragTemplateFile, "template", cfg.Template, "Path to the HTML layout template")

	var servePort int
	var watchMode bool
	var serveCmd = &cobra.Command{
		Use:   "serve",
		Short: "Start a local web server to serve the generated site",
		RunE: func(_ *cobra.Command, _ []string) error {
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
			defer stop()

			// Serve OutputDir
			dir := cfg.OutputDir
			port := servePort
			if port == 0 {
				port = cfg.Port
				if port == 0 {
					port = config.DefaultConfig().Port
				}
			}

			if watchMode {
				slog.Info("Starting watch mode...")
				cfg.WatchMode = true
			}

			slog.Info("Building site...")
			if _, err := generator.Build(cfg); err != nil {
				slog.Error("Initial build failed", "error", err)
				return fmt.Errorf("initial build failed: %w", err)
			}

			if watchMode {
				go func() {
					// The error was discarded, so a watcher that stopped —
					// failing to register a directory, say — left the server
					// running and serving while silently no longer rebuilding
					// anything. Losing the watch is worth saying out loud.
					if err := watcher.Watch(ctx, cfg, nil); err != nil && !errors.Is(err, context.Canceled) {
						slog.Error("File watcher stopped; edits will no longer rebuild the site", "error", err)
					}
				}()
			}

			slog.Info(fmt.Sprintf("Serving %s on http://localhost:%d", dir, port))
			slog.Info("Press Ctrl+C to stop")

			mux := http.NewServeMux()
			// When siteurl points at a subpath (a GitHub Pages project site), the
			// rendered pages carry that base path on every root-relative URL, so
			// the preview server must serve them under it too — otherwise the
			// local preview 404s exactly like the hosted copy (#528). Root and
			// `/`-rooted previews keep the historical behavior.
			base := cfg.BasePath()
			if base != "" && base != "/" {
				cleanBase := strings.TrimSuffix(base, "/")
				fileServer := http.StripPrefix(cleanBase, http.FileServer(http.Dir(dir)))
				mux.Handle(cleanBase+"/", fileServer)
				mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == "/" {
						http.Redirect(w, r, cleanBase+"/", http.StatusFound)
						return
					}
					http.NotFound(w, r)
				})
			} else {
				mux.Handle("/", http.FileServer(http.Dir(dir)))
			}

			if watchMode {
				mux.HandleFunc(strings.TrimSuffix(base, "/")+"/livereload", watcher.LiveReloadHandler)
			}

			server := &http.Server{
				Addr:              fmt.Sprintf("127.0.0.1:%d", port),
				Handler:           mux,
				ReadHeaderTimeout: 5 * time.Second,
				ReadTimeout:       10 * time.Second,
				WriteTimeout:      10 * time.Second,
			}

			errChan := make(chan error, 1)
			go func() {
				if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
					errChan <- err
				}
			}()

			select {
			case err := <-errChan:
				return serveBindHint(err, port)
			case <-ctx.Done():
				shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				return server.Shutdown(shutdownCtx)
			}
		},
	}
	serveCmd.Flags().IntVarP(&servePort, "port", "p", 0, "Port to run the server on (overrides config)")
	serveCmd.Flags().BoolVarP(&watchMode, "watch", "w", false, "Watch for file changes and auto-rebuild")

	initCmd.Flags().BoolVarP(&initForce, "force", "f", false, "Replace an existing config.yaml, keeping the current one as config.yaml.bak")
	initCmd.Flags().StringVar(&initTheme, "theme", "", fmt.Sprintf("Bundled theme to set as the site default (one of: %s; run 'la-famille themes' for descriptions)", strings.Join(runtimeassets.CuratedLayoutNames, ", ")))

	themesCmd := &cobra.Command{
		Use:   "themes",
		Short: "List the bundled themes with one-line descriptions",
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()
			for _, theme := range runtimeassets.CuratedThemes() {
				fmt.Fprintf(out, "%s\t%s\n", theme.Name, theme.Description)
			}
			return nil
		},
	}

	rootCmd.AddCommand(buildCmd)
	rootCmd.AddCommand(initCmd)
	rootCmd.AddCommand(themesCmd)
	rootCmd.AddCommand(ragCmd)
	rootCmd.AddCommand(setupPrCmd(cfg))
	rootCmd.AddCommand(setupTUICmd(st, tuiCfg, tuiCfgSet))
	rootCmd.PersistentFlags().StringVar(&st.globalLogFile, "log-file", "", "Path to log file (default is stderr for CLI, la-famille.log for TUI)")
	// The bootstrapper applies --project-root before constructing the command
	// tree; Cobra still parses the flag, but must not apply it a second time.
	rootCmd.PersistentFlags().String("project-root", cfg.ProjectRoot, "Project root for config-relative paths (default: the current directory)")
	rootCmd.PersistentFlags().StringVar(&st.configPath, "config", cfg.ConfigPath, "Path to config.yaml (default: <project-root>/config.yaml)")
	rootCmd.PersistentFlags().BoolVar(&st.showVersion, "version", false, "Print build identity and exit")
	rootCmd.PersistentFlags().BoolVar(&st.versionJSON, "json", false, "Print machine-readable output (use with --version)")

	rootCmd.AddCommand(serveCmd)
	rootCmd.AddCommand(setupCheckCmd(cfg))
	rootCmd.AddCommand(setupPublishCheckCmd(cfg))
	rootCmd.AddCommand(setupDiffCmd(cfg))
	rootCmd.AddCommand(setupNewCmd(cfg))
	rootCmd.AddCommand(setupPackCmd(cfg))

	return rootCmd, st
}

// configIndependentCommands lists the top-level commands that stay available
// when config.yaml is unusable. "init" is how a broken config.yaml gets
// regenerated, so blocking it would block the repair path; "pr" never reads
// the site configuration at all. The rest are cobra's own built-ins.
var configIndependentCommands = map[string]bool{
	"init":             true,
	"pr":               true,
	"diff":             true,
	"themes":           true,
	"help":             true,
	"completion":       true,
	"__complete":       true,
	"__completeNoDesc": true,
}

func requiresSiteConfig(cmd *cobra.Command) bool {
	for c := cmd; c != nil && c.HasParent(); c = c.Parent() {
		if c.Parent().Name() == "pack" && (c.Name() == "verify" || c.Name() == "diff" || c.Name() == "apply" || c.Name() == "pull" || c.Name() == "watch") {
			return false
		}
		if configIndependentCommands[c.Name()] {
			return false
		}
	}
	return true
}

// loadSiteConfig resolves config.yaml into a configuration that is safe to
// build with. A missing file is not an error (defaults apply), but a file that
// cannot be read, cannot be parsed, or does not validate yields the zero
// Config and a reason. It never substitutes defaults for a config file that
// exists: that is precisely how a malformed config.yaml used to produce a
// silently mis-configured but exit-0 build.
func loadSiteConfig(path string) (config.Config, error) {
	cfg, err := config.Load(path)
	if err != nil {
		return config.Config{}, fmt.Errorf("failed to load %s: %w", path, err)
	}
	if err := cfg.Validate(); err != nil {
		return config.Config{}, fmt.Errorf("invalid %s: %w", path, err)
	}
	return cfg, nil
}

// guardUnusableConfig makes every command that consumes the site configuration
// fail loudly when configErr is non-nil, while leaving the commands that
// repair or do not need config.yaml reachable. Cobra handles --help and a bare
// invocation before persistent hooks run, so help output stays available too.
func guardUnusableConfig(rootCmd *cobra.Command, st *cliState, configErr error) {
	if configErr == nil {
		return
	}
	inner := rootCmd.PersistentPreRunE
	rootCmd.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
		if inner != nil {
			if err := inner(cmd, args); err != nil {
				return err
			}
		}
		if st.showVersion {
			return nil
		}
		if requiresSiteConfig(cmd) {
			return fmt.Errorf("%w (run `la-famille init` to regenerate config.yaml, or fix it by hand)", configErr)
		}
		return nil
	}
}

func main() {
	args := os.Args[1:]

	// The CLI logger is normally configured in the root command's persistent
	// pre-run hook, but that hook never runs when cobra itself rejects the
	// invocation (an unknown flag, a wrong arg count). Without this, errors
	// from those paths were the first slog output of the process and surfaced
	// in the stdlib log format beside everything else's slog format. Setting
	// up the default here makes every error line uniform; PersistentPreRunE
	// re-applies the --log-file path once flags are parsed (blank path so it
	// writes to stderr and never opens a file). A signalled os.Exit can skip
	// the deferred close in cliState.closeLogFile; that is acceptable since
	// the process is terminating.
	if _, setupErr := logger.Setup("", false); setupErr != nil {
		slog.Warn("Failed to initialize logging", "error", setupErr)
	}

	// Version output is intentionally independent of project state. This is
	// what makes an unpacked release archive identifiable in an empty directory
	// with no source tree, Go module, or network access.
	if argsRequestVersion(args) {
		rootCmd := setupRootCmd(config.DefaultConfig())
		versionArgs := []string{"--version"}
		for _, arg := range args {
			if arg == "--json" {
				versionArgs = append(versionArgs, "--json")
				break
			}
		}
		rootCmd.SetArgs(versionArgs)
		if err := rootCmd.Execute(); err != nil {
			slog.Error("Application error", "error", err)
			os.Exit(1)
		}
		return
	}

	// Load config first to set path-aware command defaults. On failure the
	// bootstrapper still returns the selected project root/config path so
	// `init --force` remains available as the repair path.
	cfg, configErr := loadProjectConfig(args)
	if configErr != nil {
		// main reports the wrapped failure once via its single canonical
		// slog.Error below; guardUnusableConfig already tells the operator the
		// config is unusable and that init repairs it. Logging it again here
		// tripled the output on stderr and left run before the CLI logger was
		// set up, so it appeared in the stdlib log format next to the slog
		// lines (#534).
		fallback := config.DefaultConfig()
		fallback.ProjectRoot = cfg.ProjectRoot
		fallback.ConfigPath = cfg.ConfigPath
		cfg = fallback
	}

	rootCmd, st := setupRootCmdState(cfg)
	defer st.closeLogFile()
	guardUnusableConfig(rootCmd, st, configErr)

	if err := rootCmd.Execute(); err != nil {
		slog.Error("Application error", "error", err)
		os.Exit(1)
	}
}

// initTemplateTarget resolves which installed layout file the selected theme
// points at and whether that theme was explicitly named. A themed init must
// report its own template rather than the default one (#513).
func initTemplateTarget(defaultTemplate, theme string) (path string, themed bool) {
	if theme == "" {
		return defaultTemplate, false
	}
	return filepath.Join(filepath.Dir(defaultTemplate), theme+".html"), true
}

// initConfigBackup is where `init --force` moves an existing config.yaml. The
// name is fixed rather than timestamped so repeated runs stay predictable and
// the workspace does not accumulate copies.
const initConfigBackup = "config.yaml.bak"

// writeInitialConfig writes the default configuration, refusing by default to
// replace one that is already there.
//
// `init` used to write unconditionally, so running it a second time replaced a
// customized config.yaml with defaults and reported success — siteurl,
// output_dir and theme silently gone, and the next build publishing to the
// wrong place. The CLI guide had always described it as creating the file only
// when absent; this makes the behaviour match.
//
// The recovery path stays open: a config.yaml too broken to parse is repaired
// with `init --force`, which keeps the old file as config.yaml.bak so even a
// broken one can still be read back by hand.
//
// The pre-write inspection is an Lstat on purpose: projects that symlink
// config.yaml at a shared team file were silently clobbered, because os.Stat
// follows the link and os.WriteFile truncates through it. --force means
// "replace the file you named", never "follow this link and truncate whatever
// is on the other end" — the same refusal `new` applies (#641). A dangling
// link is refused too: writing through it would *create* the link's target.
func writeInitialConfig(path string, force bool, theme string) error {
	layoutPath := ""
	if theme != "" && !isBundledTheme(theme) {
		return fmt.Errorf("unknown theme %q; available themes:\n%s", theme, formatThemeChoices())
	}
	if theme != "" {
		layoutPath = "templates/" + theme + ".html"
	}
	backupPath := filepath.Join(filepath.Dir(path), initConfigBackup)
	info, statErr := os.Lstat(path)
	switch {
	case statErr == nil && info.Mode()&os.ModeSymlink != 0:
		return fmt.Errorf("%s is a symlink; refusing to write through it even with --force, because the file it points to would be replaced by defaults — remove the link or pick another file with --config", path)
	case statErr == nil && !force:
		return fmt.Errorf("%s already exists; refusing to overwrite it. Edit it directly, or run `la-famille init --force` to replace it (the current file is kept as %s)", path, initConfigBackup)
	case statErr == nil:
		existing, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("failed to read existing %s before replacing it: %w", path, err)
		}
		if err := os.WriteFile(backupPath, existing, 0600); err != nil {
			return fmt.Errorf("failed to back up %s to %s: %w", path, backupPath, err)
		}
		slog.Info("Backed up existing configuration", "from", path, "to", backupPath)
	case !os.IsNotExist(statErr):
		return fmt.Errorf("failed to inspect %s: %w", path, statErr)
	}

	if layoutPath == "" {
		if err := config.WriteDefault(path); err != nil {
			return fmt.Errorf("failed to write %s: %w", path, err)
		}
		return nil
	}
	if err := config.WriteDefaultWithLayout(path, layoutPath); err != nil {
		return fmt.Errorf("failed to write %s: %w", path, err)
	}
	return nil
}

// serveBindHint decorates the common "port already in use" failure with the
// recovery paths the quickstart advertises, so `./la-famille serve` dying on a
// busy 8080 tells the operator how to recover instead of ending at "address
// already in use" (#525).
func serveBindHint(err error, port int) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, syscall.EADDRINUSE) || strings.Contains(err.Error(), "address already in use") || strings.Contains(err.Error(), "bind:") {
		return fmt.Errorf("cannot bind to port %d (%w); free the port, or use `serve -p <port>` (or set `port:` in config.yaml) to pick another", port, err)
	}
	return err
}

// isBundledTheme reports whether name is one of the release packet layouts.
func isBundledTheme(name string) bool {
	for _, candidate := range runtimeassets.CuratedLayoutNames {
		if candidate == name {
			return true
		}
	}
	return false
}
