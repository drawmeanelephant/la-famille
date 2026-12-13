package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/tbuddy/la-famille/internal/config"
	"github.com/tbuddy/la-famille/internal/generator"
)

// driveServe selects the highlighted menu entry and feeds the initial build
// result back through Update, mirroring the async tea.Sequence the program
// runs for Serve Site (#662).
func driveServe(t *testing.T, m model, cfg config.Config) model {
	t.Helper()
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}})
	m = updated.(model)
	if cmd == nil {
		t.Fatal("Serve Site did not schedule an async initial build")
	}
	res, err := generator.Build(cfg)
	if err != nil {
		t.Fatalf("initial build failed: %v", err)
	}
	updated, _ = m.Update(workResultMsg{msg: "Build complete (cache miss)", res: &res})
	return updated.(model)
}

func getFreePort() (int, error) {
	for i := 0; i < 20; i++ {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			continue
		}
		port := l.Addr().(*net.TCPAddr).Port
		_ = l.Close()
		time.Sleep(20 * time.Millisecond)

		l2, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err == nil {
			_ = l2.Close()
			return port, nil
		}
	}
	return 0, errors.New("failed to find free port")
}

func setupValidTestConfig(t *testing.T, port int) config.Config {
	t.Helper()
	tmpDir := t.TempDir()

	contentDir := filepath.Join(tmpDir, "content")
	if err := os.MkdirAll(contentDir, 0755); err != nil {
		t.Fatalf("Failed to create content dir: %v", err)
	}
	mdContent := []byte("---\ntitle: Test Page\n---\n# Hello World\n")
	if err := os.WriteFile(filepath.Join(contentDir, "index.md"), mdContent, 0600); err != nil {
		t.Fatalf("Failed to write index.md: %v", err)
	}

	templateDir := filepath.Join(tmpDir, "templates")
	if err := os.MkdirAll(templateDir, 0755); err != nil {
		t.Fatalf("Failed to create template dir: %v", err)
	}
	layoutPath := filepath.Join(templateDir, "layout.html")
	htmlContent := []byte("<!DOCTYPE html><html><body>{{.Content}}</body></html>")
	if err := os.WriteFile(layoutPath, htmlContent, 0600); err != nil {
		t.Fatalf("Failed to write layout.html: %v", err)
	}

	outputDir := filepath.Join(tmpDir, "public")
	assetDir := filepath.Join(tmpDir, "assets")
	ragDir := filepath.Join(tmpDir, "rag-archive")
	_ = os.MkdirAll(assetDir, 0755)

	cfg := config.DefaultConfig()
	cfg.ContentDir = contentDir
	cfg.OutputDir = outputDir
	cfg.Template = layoutPath
	cfg.AssetDir = assetDir
	cfg.RagDir = ragDir
	cfg.Port = port
	return cfg
}

func TestTUIWatcherLogsOnlyUnexpectedExit(t *testing.T) {
	var errorLog bytes.Buffer
	prev := slog.Default()
	t.Cleanup(func() { slog.SetDefault(prev) })
	slog.SetDefault(slog.New(slog.NewTextHandler(&errorLog, &slog.HandlerOptions{Level: slog.LevelError})))

	cfg := config.DefaultConfig()
	cfg.ContentDir = t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	runWatcher(ctx, cfg)
	if errorLog.Len() != 0 {
		t.Errorf("normal watch shutdown logged an error: %s", errorLog.String())
	}

	errorLog.Reset()
	cfg.ContentDir = filepath.Join(cfg.ContentDir, "missing-content")
	runWatcher(t.Context(), cfg)
	if !strings.Contains(errorLog.String(), "missing-content") {
		t.Errorf("watch setup failure did not identify the missing directory: %s", errorLog.String())
	}
}

func TestTUIServeShutdownAndRestart(t *testing.T) {
	port, err := getFreePort()
	if err != nil {
		t.Fatalf("Failed to get free port: %v", err)
	}

	cfg := setupValidTestConfig(t, port)

	m := initialModel(cfg)

	var serveIdx int
	for i, choice := range m.choices {
		if choice.label == "Serve Site" {
			serveIdx = i
			break
		}
	}
	m.cursor = serveIdx
	m = driveServe(t, m, cfg)

	if m.screen != screenServe {
		t.Fatalf("Expected screenServe, got %v (workErr=%v)", m.screen, m.workErr)
	}
	if m.server == nil {
		t.Fatalf("Expected m.server != nil")
	}

	newModel, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	m = newModel.(model)

	if m.screen != screenMenu {
		t.Fatalf("Expected screenMenu after 'q', got %v", m.screen)
	}
	if m.server != nil {
		t.Fatalf("Expected m.server == nil post-shutdown")
	}
}

func TestTUIServeInitialBuildFailure(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Template = "nonexistent/layout.html"

	m := initialModel(cfg)
	var serveIdx int
	for i, choice := range m.choices {
		if choice.label == "Serve Site" {
			serveIdx = i
			break
		}
	}
	m.cursor = serveIdx

	newModel, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}})
	m = newModel.(model)

	if cmd == nil {
		t.Errorf("Expected async build tea.Cmd on serve selection")
	}
	if m.screen != screenWorking {
		t.Errorf("Expected screenWorking while initial build runs, got %v", m.screen)
	}

	wantErr := errors.New("template missing")
	newModel, cmd = m.Update(workResultMsg{err: wantErr, msg: "Build failed"})
	m = newModel.(model)

	if cmd != nil {
		t.Errorf("Expected nil tea.Cmd on initial build failure, got %v", cmd)
	}
	if m.screen != screenWorking {
		t.Errorf("Expected screenWorking on initial build failure, got %v", m.screen)
	}
	if m.server != nil {
		t.Errorf("Expected m.server == nil on initial build failure")
	}
	if m.watcherCancel != nil {
		t.Errorf("Expected m.watcherCancel == nil on initial build failure")
	}
	if m.workErr == nil {
		t.Errorf("Expected m.workErr != nil on initial build failure")
	}
}

func TestTUIServeWatchModeEnabled(t *testing.T) {
	port, err := getFreePort()
	if err != nil {
		t.Fatalf("Failed to get free port: %v", err)
	}

	cfg := setupValidTestConfig(t, port)
	cfg.WatchMode = true

	m := initialModel(cfg)
	var serveIdx int
	for i, choice := range m.choices {
		if choice.label == "Serve Site" {
			serveIdx = i
			break
		}
	}
	m.cursor = serveIdx
	m = driveServe(t, m, cfg)

	if m.screen != screenServe {
		t.Fatalf("Expected screenServe, got %v (workErr: %v)", m.screen, m.workErr)
	}
	if m.server == nil {
		t.Fatalf("Expected m.server != nil when watch mode enabled")
	}
	if m.watcherCancel == nil {
		t.Fatalf("Expected m.watcherCancel != nil when watch mode enabled")
	}

	m.stopServing()
	if m.server != nil || m.watcherCancel != nil || m.serverCancel != nil {
		t.Fatalf("Expected lifecycle fields cleared after stopServing")
	}
}

func TestTUIServeCancellationKeys(t *testing.T) {
	testCases := []struct {
		name       string
		keyMsg     tea.KeyMsg
		wantScreen screen
	}{
		{
			name:       "quit via q key",
			keyMsg:     tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}},
			wantScreen: screenMenu,
		},
		{
			name:       "exit via esc key",
			keyMsg:     tea.KeyMsg{Type: tea.KeyEscape},
			wantScreen: screenMenu,
		},
		{
			name:       "force quit via ctrl+c key",
			keyMsg:     tea.KeyMsg{Type: tea.KeyCtrlC},
			wantScreen: screenServe,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			port, err := getFreePort()
			if err != nil {
				t.Fatalf("Failed to get free port: %v", err)
			}

			cfg := setupValidTestConfig(t, port)
			cfg.WatchMode = true

			m := initialModel(cfg)
			var serveIdx int
			for i, choice := range m.choices {
				if choice.label == "Serve Site" {
					serveIdx = i
					break
				}
			}
			m.cursor = serveIdx
			m = driveServe(t, m, cfg)

			if m.server == nil || m.watcherCancel == nil {
				t.Fatalf("Failed to start server/watcher")
			}
			if m.screen != screenServe {
				t.Fatalf("Expected screenServe, got %v", m.screen)
			}

			done := make(chan struct{})
			go func() {
				updated, _ := m.Update(tc.keyMsg)
				m = updated.(model)
				close(done)
			}()

			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatalf("Key handling/stopServing timed out")
			}

			if tc.keyMsg.Type != tea.KeyCtrlC && m.screen != tc.wantScreen {
				t.Errorf("Screen = %v, want %v", m.screen, tc.wantScreen)
			}

			if m.server != nil {
				t.Errorf("m.server != nil post-shutdown")
			}
			if m.watcherCancel != nil {
				t.Errorf("m.watcherCancel != nil post-shutdown")
			}
		})
	}
}

func TestRunServerReportsStartupError(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Reserve port: %v", err)
	}
	defer listener.Close()

	server := &http.Server{
		Addr:              listener.Addr().String(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	reported := make(chan tea.Msg, 1)
	runServer(server, func(msg tea.Msg) {
		reported <- msg
	})

	select {
	case msg := <-reported:
		serverErr, ok := msg.(serverErrorMsg)
		if !ok {
			t.Fatalf("Reported %T, want serverErrorMsg", msg)
		}
		if serverErr.err == nil {
			t.Fatal("Expected ListenAndServe error")
		}
	case <-time.After(time.Second):
		t.Fatal("ListenAndServe startup error was not reported")
	}
}

func TestTUIServerErrorReturnsToVisibleErrorState(t *testing.T) {
	serverCanceled := false
	watcherCanceled := false
	wantErr := errors.New("address already in use")
	m := initialModel(config.Config{})
	m.screen = screenServe
	m.server = &http.Server{ReadHeaderTimeout: 5 * time.Second}
	m.serverCancel = func() { serverCanceled = true }
	m.watcherCancel = func() { watcherCanceled = true }

	newModel, _ := m.Update(serverErrorMsg{err: wantErr})
	m = newModel.(model)

	if m.screen != screenWorking {
		t.Fatalf("Screen = %v, want %v", m.screen, screenWorking)
	}
	if !errors.Is(m.workErr, wantErr) {
		t.Fatalf("workErr = %v, want %v", m.workErr, wantErr)
	}
	if m.server != nil || m.serverCancel != nil || m.watcherCancel != nil {
		t.Fatal("Expected server lifecycle fields to be cleared")
	}
	if !serverCanceled || !watcherCanceled {
		t.Fatalf("Expected cancels to run, server=%t watcher=%t", serverCanceled, watcherCanceled)
	}
	if !strings.Contains(m.View(), wantErr.Error()) {
		t.Fatalf("Error view does not include server error: %q", m.View())
	}
}

func TestTUIStatsCacheStatus(t *testing.T) {
	m := initialModel(config.Config{})
	m.screen = screenStats

	// Test Cache Status: Hit
	m.stats = &generator.BuildResult{
		Duration:   10 * time.Millisecond,
		PageCount:  5,
		ErrorCount: 0,
		CacheHit:   true,
	}
	viewHit := m.View()
	if !strings.Contains(viewHit, "Cache Status: Hit") {
		t.Errorf("Expected view to contain 'Cache Status: Hit', got: %s", viewHit)
	}

	// Test Cache Status: Miss
	m.stats = &generator.BuildResult{
		Duration:   10 * time.Millisecond,
		PageCount:  5,
		ErrorCount: 0,
		CacheHit:   false,
	}
	viewMiss := m.View()
	if !strings.Contains(viewMiss, "Cache Status: Miss") {
		t.Errorf("Expected view to contain 'Cache Status: Miss', got: %s", viewMiss)
	}
}

func TestTUIStatsContentHealthRendering(t *testing.T) {
	m := initialModel(config.Config{})
	m.screen = screenStats

	m.stats = &generator.BuildResult{
		Duration:   15 * time.Millisecond,
		PageCount:  3,
		ErrorCount: 0,
		CacheHit:   true,
		Health: generator.ContentHealth{
			TotalWordCount:  450,
			AvgWordsPerPage: 150.0,
			TopTags: []generator.TagCount{
				{Tag: "go", Count: 3},
				{Tag: "tui", Count: 2},
			},
			OrphanedPages:       []string{"blog/orphan"},
			NodeCount:           5,
			EdgeCount:           4,
			MissingDescriptions: []string{"index", "blog/orphan"},
			MissingDates:        []string{"contact"},
		},
	}

	view := m.View()

	expectedSubstrings := []string{
		"Content Health & Observability",
		"Total Word Count: 450",
		"Average Words per Page: 150.0",
		"Top Tags: go (3), tui (2)",
		"Graph Nodes: 5 | Graph Edges: 4",
		"Orphaned Pages (1): blog/orphan",
		"Missing Descriptions (2): index, blog/orphan",
		"Missing Dates (1): contact",
	}

	for _, expected := range expectedSubstrings {
		if !strings.Contains(view, expected) {
			t.Errorf("Stats view missing expected content health string %q. Full view:\n%s", expected, view)
		}
	}
}

func TestTUICommandMenuOpenNavigationAndEscape(t *testing.T) {
	m := initialModel(config.Config{})
	if !m.menuOpen {
		t.Fatal("command menu should be open initially")
	}
	start := m.cursor
	newModel, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = newModel.(model)
	if m.cursor != start+1 {
		t.Fatalf("cursor = %d, want %d after down", m.cursor, start+1)
	}

	newModel, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = newModel.(model)
	if m.menuOpen {
		t.Fatal("escape should close the command menu")
	}
	newModel, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	m = newModel.(model)
	if !m.menuOpen {
		t.Fatal("m should reopen the command menu")
	}
}

func TestTUICommandMenuSelection(t *testing.T) {
	m := initialModel(config.Config{})
	for i, choice := range m.choices {
		if choice.label == "Diagnostics" {
			m.cursor = i
			break
		}
	}
	newModel, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = newModel.(model)
	if m.screen != screenDiagnostics {
		t.Fatalf("screen = %v, want diagnostics after selecting command", m.screen)
	}

	newModel, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = newModel.(model)
	if m.screen != screenMenu || !m.menuOpen {
		t.Fatalf("escape should return to open menu, screen=%v open=%t", m.screen, m.menuOpen)
	}
}

func TestTUICommandMenuToggleWatch(t *testing.T) {
	m := initialModel(config.Config{})
	for i, choice := range m.choices {
		if choice.label == "Toggle Watch Mode" {
			m.cursor = i
			break
		}
	}
	newModel, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = newModel.(model)
	if !m.cfg.WatchMode {
		t.Fatal("watch mode should be enabled after first toggle")
	}
}

func TestTUIBuildProgressTransitions(t *testing.T) {
	m := initialModel(config.Config{})
	m.screen = screenWorking
	m.workTotal = 4

	for _, progress := range []workProgressMsg{
		{phase: "Preparing build", completed: 1, total: 4},
		{phase: "Rendering pages", completed: 2, total: 4},
		{phase: "Writing assets and indexes", completed: 3, total: 4},
	} {
		updated, _ := m.Update(progress)
		m = updated.(model)
		if m.workPhase != progress.phase || m.workCompleted != progress.completed || m.workTotal != progress.total {
			t.Fatalf("progress state = (%q, %d/%d), want (%q, %d/%d)", m.workPhase, m.workCompleted, m.workTotal, progress.phase, progress.completed, progress.total)
		}
	}
	view := m.View()
	if !strings.Contains(view, "Phase: Writing assets and indexes (3/4)") {
		t.Fatalf("progress view missing current phase: %q", view)
	}
}

func TestTUIBuildProgressCompletionAndWarning(t *testing.T) {
	m := initialModel(config.Config{})
	m.screen = screenWorking
	m.workTotal = 4
	updated, _ := m.Update(workResultMsg{
		msg: "Build complete (cache miss)",
		res: &generator.BuildResult{ErrorCount: 2},
	})
	m = updated.(model)
	if m.workPhase != "Complete" || m.workCompleted != 4 {
		t.Fatalf("completion state = (%q, %d/%d), want Complete 4/4", m.workPhase, m.workCompleted, m.workTotal)
	}
	view := m.View()
	if !strings.Contains(view, "Warning: 2 build errors reported") {
		t.Fatalf("completion view missing warning: %q", view)
	}
}

func TestTUIBuildProgressFailure(t *testing.T) {
	m := initialModel(config.Config{})
	m.screen = screenWorking
	m.workTotal = 4
	wantErr := errors.New("render failed")
	updated, _ := m.Update(workResultMsg{err: wantErr, msg: "Build failed"})
	m = updated.(model)
	if m.workPhase != "Build failed" || m.workCompleted != 4 {
		t.Fatalf("failure state = (%q, %d/%d), want Build failed 4/4", m.workPhase, m.workCompleted, m.workTotal)
	}
	if !strings.Contains(m.View(), "Error: render failed") {
		t.Fatalf("failure view missing error: %q", m.View())
	}
}

func TestTUIDiagnosticsDrawerNavigationAndClear(t *testing.T) {
	m := initialModel(config.Config{})
	m.addDiagnostic("error", errors.New("content/about.md:12:3: bad link"))
	m.diagnostics = append(m.diagnostics, diagnostic{level: "warning", message: "watcher warning"})
	m.screen = screenStats
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	m = updated.(model)
	if m.screen != screenDiagnostics || !strings.Contains(m.View(), "content/about.md:12:3") {
		t.Fatalf("diagnostics view missing source: %s", m.View())
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = updated.(model)
	if m.diagnosticCursor != 1 {
		t.Fatalf("cursor = %d, want 1", m.diagnosticCursor)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	m = updated.(model)
	if len(m.diagnostics) != 0 || !strings.Contains(m.View(), "No diagnostics recorded") {
		t.Fatalf("clear/empty state failed: %s", m.View())
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEscape})
	m = updated.(model)
	if m.screen != screenStats {
		t.Fatalf("screen after escape = %v, want stats", m.screen)
	}
}

func TestTUIWorkErrorPopulatesDiagnostics(t *testing.T) {
	m := initialModel(config.Config{})
	wantErr := errors.New("content/index.md:7: render failed")
	updated, _ := m.Update(workResultMsg{err: wantErr, msg: "Build failed"})
	m = updated.(model)
	if len(m.diagnostics) != 1 || m.diagnostics[0].source != "content/index.md:7" {
		t.Fatalf("diagnostics = %#v", m.diagnostics)
	}
}

func TestTUIDashboardLayoutWidths(t *testing.T) {
	m := initialModel(config.Config{
		WatchMode: true,
	})
	m.stats = &generator.BuildResult{
		Duration:   120 * time.Millisecond,
		PageCount:  12,
		ErrorCount: 0,
		CacheHit:   true,
	}

	// 1. Test WindowSizeMsg updates model
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 50, Height: 24})
	mNarrow := updated.(model)
	if mNarrow.width != 50 || mNarrow.height != 24 {
		t.Fatalf("WindowSizeMsg did not set dimensions: width=%d height=%d", mNarrow.width, mNarrow.height)
	}

	// 2. Test narrow view (50 cols)
	narrowView := mNarrow.View()
	if !strings.Contains(narrowView, "OCTOBURGER MENU") {
		t.Errorf("narrow view missing OCTOBURGER MENU header: %s", narrowView)
	}
	if !strings.Contains(narrowView, "DASHBOARD STATUS") {
		t.Errorf("narrow view missing DASHBOARD STATUS header: %s", narrowView)
	}
	if !strings.Contains(narrowView, "Watch Mode:") || !strings.Contains(narrowView, "ENABLED") {
		t.Errorf("narrow view missing watch mode status: %s", narrowView)
	}
	if !strings.Contains(narrowView, "Cache Status:") || !strings.Contains(narrowView, "HIT") {
		t.Errorf("narrow view missing cache status: %s", narrowView)
	}

	// 3. Test wide view (100 cols)
	updatedWide, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	mWide := updatedWide.(model)
	wideView := mWide.View()
	if !strings.Contains(wideView, "OCTOBURGER MENU") {
		t.Errorf("wide view missing OCTOBURGER MENU header: %s", wideView)
	}
	if !strings.Contains(wideView, "DASHBOARD STATUS") {
		t.Errorf("wide view missing DASHBOARD STATUS header: %s", wideView)
	}
	if !strings.Contains(wideView, "12 pages") {
		t.Errorf("wide view missing page count stats: %s", wideView)
	}
}

func TestTUIRecoveryGuidance(t *testing.T) {
	tests := []struct {
		err  error
		want string
	}{
		{errors.New("listen tcp 127.0.0.1:8080: bind: address already in use"), "Port conflict"},
		{errors.New("template: layout.html:12: unclosed tag"), "Template syntax error"},
		{errors.New("yaml: unmarshal error in frontmatter"), "Content syntax error"},
		{errors.New("open public/index.html: no such file or directory"), "Path missing"},
		{errors.New("unknown error"), "Check configuration in config.yaml"},
	}

	for _, tt := range tests {
		got := getRecoveryGuidance(tt.err)
		if !strings.Contains(got, tt.want) {
			t.Errorf("getRecoveryGuidance(%v) = %q, want substring %q", tt.err, got, tt.want)
		}
	}
}

func TestTUIServeScreenDetails(t *testing.T) {
	m := initialModel(config.Config{
		Port:      8088,
		WatchMode: true,
	})
	m.screen = screenServe

	view := m.View()
	if !strings.Contains(view, "http://127.0.0.1:8088") {
		t.Errorf("serve view missing server URL: %s", view)
	}
	if !strings.Contains(view, "Watch Mode: ENABLED (Live Reload active)") {
		t.Errorf("serve view missing watch mode enabled badge: %s", view)
	}
	if !strings.Contains(view, "Server Status: RUNNING") {
		t.Errorf("serve view missing server status badge: %s", view)
	}

	m.cfg.WatchMode = false
	viewDisabled := m.View()
	if !strings.Contains(viewDisabled, "Watch Mode: DISABLED") {
		t.Errorf("serve view missing watch mode disabled badge: %s", viewDisabled)
	}
}

func TestTUIWorkErrorRecoveryGuidanceRendering(t *testing.T) {
	m := initialModel(config.Config{})
	m.screen = screenWorking
	m.workErr = errors.New("address already in use")
	m.workMsg = "Unable to start server"

	view := m.View()
	if !strings.Contains(view, "Error: address already in use") {
		t.Errorf("working view missing error: %s", view)
	}
	if !strings.Contains(view, "Recovery Guidance: Port conflict") {
		t.Errorf("working view missing recovery guidance: %s", view)
	}
	if !strings.Contains(view, "Press Enter or Esc to return") {
		t.Errorf("working view missing return path guidance: %s", view)
	}
}

func TestTUIStatsNextStepGuidance(t *testing.T) {
	m := initialModel(config.Config{})
	m.screen = screenStats

	// 1. With health issues
	m.stats = &generator.BuildResult{
		Duration:   10 * time.Millisecond,
		PageCount:  2,
		ErrorCount: 1,
		Health: generator.ContentHealth{
			OrphanedPages:       []string{"draft"},
			MissingDescriptions: []string{"index"},
			MissingDates:        []string{"about"},
		},
	}

	viewWithIssues := m.View()
	if !strings.Contains(viewWithIssues, "Next-Step Guidance") {
		t.Errorf("stats view missing Next-Step Guidance header: %s", viewWithIssues)
	}
	if !strings.Contains(viewWithIssues, "Orphaned pages detected") {
		t.Errorf("stats view missing orphaned guidance: %s", viewWithIssues)
	}
	if !strings.Contains(viewWithIssues, "Missing descriptions") {
		t.Errorf("stats view missing description guidance: %s", viewWithIssues)
	}
	if !strings.Contains(viewWithIssues, "Missing dates") {
		t.Errorf("stats view missing date guidance: %s", viewWithIssues)
	}
	if !strings.Contains(viewWithIssues, "Build warnings/errors") {
		t.Errorf("stats view missing error guidance: %s", viewWithIssues)
	}

	// 2. Clean health
	m.stats = &generator.BuildResult{
		Duration:   10 * time.Millisecond,
		PageCount:  2,
		ErrorCount: 0,
		Health:     generator.ContentHealth{},
	}
	viewClean := m.View()
	if !strings.Contains(viewClean, "Content health is optimal") {
		t.Errorf("stats view missing optimal health badge: %s", viewClean)
	}
}

func TestTUIDiagnosticsRecoveryActionRendering(t *testing.T) {
	m := initialModel(config.Config{})
	m.screen = screenDiagnostics
	m.diagnostics = []diagnostic{
		{level: "error", message: "content/post.md:5: yaml error", source: "content/post.md:5"},
	}

	view := m.View()
	if !strings.Contains(view, "Diagnostics & Recovery Guidance [") {
		t.Errorf("diagnostics view missing title with version: %s", view)
	}
	if !strings.Contains(view, "Source: content/post.md:5") {
		t.Errorf("diagnostics view missing source line: %s", view)
	}
	if !strings.Contains(view, "Action: Content syntax error") {
		t.Errorf("diagnostics view missing action guidance line: %s", view)
	}
}

func TestTUIHelpScreenFormatting(t *testing.T) {
	m := initialModel(config.Config{})
	m.screen = screenHelp

	view := m.View()
	if !strings.Contains(view, "La Famille Help & Keybindings") {
		t.Errorf("help view missing title: %s", view)
	}
	if !strings.Contains(view, "Navigation & Commands") {
		t.Errorf("help view missing Navigation section: %s", view)
	}
	if !strings.Contains(view, "Global Shortcuts") {
		t.Errorf("help view missing Global Shortcuts section: %s", view)
	}
	if !strings.Contains(view, "Workflow Hints") {
		t.Errorf("help view missing Workflow Hints section: %s", view)
	}
}

func TestTUIReturnPathFromFailedWork(t *testing.T) {
	m := initialModel(config.Config{})
	m.screen = screenWorking
	m.workErr = errors.New("build error")

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	mRes := updated.(model)
	if mRes.screen != screenMenu {
		t.Fatalf("q key on failed work screen = %v, want screenMenu", mRes.screen)
	}

	m.screen = screenWorking
	m.workErr = errors.New("build error")
	updatedEsc, _ := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	mResEsc := updatedEsc.(model)
	if mResEsc.screen != screenMenu {
		t.Fatalf("esc key on failed work screen = %v, want screenMenu", mResEsc.screen)
	}
}

func TestTUIHelpToggleViaQuestionAndH(t *testing.T) {
	m := initialModel(config.Config{})
	m.screen = screenMenu
	// ? should open help
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
	mHelp := updated.(model)
	if mHelp.screen != screenHelp {
		t.Fatalf("'?': screen = %v, want screenHelp", mHelp.screen)
	}
	// ? again should return to menu
	updated, _ = mHelp.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
	mBack := updated.(model)
	if mBack.screen != screenMenu {
		t.Fatalf("second '?': screen = %v, want screenMenu", mBack.screen)
	}
	// h from menu should open help
	updated, _ = mBack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'h'}})
	mHelp2 := updated.(model)
	if mHelp2.screen != screenHelp {
		t.Fatalf("'h': screen = %v, want screenHelp", mHelp2.screen)
	}
	// h on help should return
	updated, _ = mHelp2.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'h'}})
	mBack2 := updated.(model)
	if mBack2.screen != screenMenu {
		t.Fatalf("second 'h': screen = %v, want screenMenu", mBack2.screen)
	}
	// ? from stats should open help and remember return
	m.screen = screenStats
	m.stats = &generator.BuildResult{PageCount: 1}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
	mHelpStats := updated.(model)
	if mHelpStats.screen != screenHelp {
		t.Fatalf("'?'' from stats: screen = %v, want screenHelp", mHelpStats.screen)
	}
	if mHelpStats.helpReturn != screenStats {
		t.Fatalf("helpReturn = %v, want screenStats", mHelpStats.helpReturn)
	}
	updated, _ = mHelpStats.Update(tea.KeyMsg{Type: tea.KeyEscape})
	mBackStats := updated.(model)
	if mBackStats.screen != screenStats {
		t.Fatalf("Esc from help should return to stats, got %v", mBackStats.screen)
	}
}

func TestTUIWatchToggleViaWKey(t *testing.T) {
	m := initialModel(config.Config{})
	m.screen = screenMenu
	m.cfg.WatchMode = false
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'w'}})
	mOn := updated.(model)
	if !mOn.cfg.WatchMode {
		t.Fatal("w should enable watch mode from menu")
	}
	if !strings.Contains(mOn.workMsg, "enabled") {
		t.Fatalf("workMsg = %q, want contains 'enabled'", mOn.workMsg)
	}
	updated, _ = mOn.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'w'}})
	mOff := updated.(model)
	if mOff.cfg.WatchMode {
		t.Fatal("second w should disable watch mode")
	}
	// w from stats should also toggle
	mOff.screen = screenStats
	updated, _ = mOff.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'w'}})
	mStatsToggled := updated.(model)
	if !mStatsToggled.cfg.WatchMode {
		t.Fatal("w should toggle watch mode from stats")
	}
	// w from diagnostics as well
	mStatsToggled.screen = screenDiagnostics
	mStatsToggled.cfg.WatchMode = true
	updated, _ = mStatsToggled.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'w'}})
	mDiag := updated.(model)
	if mDiag.cfg.WatchMode {
		t.Fatal("w should toggle watch mode from diagnostics")
	}
}

func TestTUIMenuFooterShowsAllKeys(t *testing.T) {
	normalize := func(s string) string {
		s = strings.ReplaceAll(s, "\n", " ")
		s = strings.ReplaceAll(s, "│", " ")
		return strings.Join(strings.Fields(s), " ")
	}
	m := initialModel(config.Config{})
	m.screen = screenMenu
	m.menuOpen = true
	m.width = 200 // wide to avoid line wrap breaking substring checks
	view := normalize(m.View())
	for _, want := range []string{"Diagnostics", "Watch", "Help", "Quit", "↑/k", "Enter/Space"} {
		if !strings.Contains(view, want) {
			t.Errorf("menu open footer missing %q in view: %s", want, view)
		}
	}
	// Also ensure key prefixes present (d:, w:, ?:)
	for _, want := range []string{"d:", "w:", "?:"} {
		if !strings.Contains(view, want) {
			t.Errorf("menu open footer missing key prefix %q in view: %s", want, view)
		}
	}
	m.menuOpen = false
	m.width = 200
	viewClosed := normalize(m.View())
	for _, want := range []string{"Press m to open", "Diagnostics", "Watch", "Help"} {
		if !strings.Contains(viewClosed, want) {
			t.Errorf("menu closed footer missing %q: %s", want, viewClosed)
		}
	}
	for _, want := range []string{"d:", "w:", "?:"} {
		if !strings.Contains(viewClosed, want) {
			t.Errorf("menu closed footer missing key prefix %q: %s", want, viewClosed)
		}
	}
	// Every other screen should show its valid keys including d and ?
	for _, tc := range []struct {
		screen screen
		wants  []string
	}{
		{screenStats, []string{"d for diagnostics", "?/h for help"}},
		{screenWorking, []string{"d for diagnostics", "?/h for help"}},
		{screenServe, []string{"d for diagnostics", "?/h for help"}},
		{screenRaoul, []string{"d for diagnostics", "?/h for help"}},
		{screenHelp, []string{"d for diagnostics", "w: Toggle watch"}},
		{screenDiagnostics, []string{"c: Clear", "?: Help", "w: Watch"}},
	} {
		m.screen = tc.screen
		m.width = 200
		// ensure diagnostics has entry so footer shows c: Clear
		if tc.screen == screenDiagnostics {
			m.diagnostics = []diagnostic{{level: "warning", message: "sample warning", nextAction: "run check"}}
		} else {
			m.diagnostics = nil
		}
		// ensure stats not nil for stats screen rendering
		if tc.screen == screenStats {
			m.stats = &generator.BuildResult{PageCount: 1, Health: generator.ContentHealth{}}
		}
		v := normalize(m.View())
		for _, want := range tc.wants {
			if !strings.Contains(strings.ToLower(v), strings.ToLower(want)) {
				t.Errorf("screen %v missing footer %q in view: %s", tc.screen, want, v)
			}
		}
	}
}

func TestTUIHelpScreenShowsWatchAndDiagnostics(t *testing.T) {
	m := initialModel(config.Config{})
	m.screen = screenHelp
	view := m.View()
	for _, want := range []string{"w            Toggle Watch Mode", "? / h", "d            Toggle Diagnostics"} {
		if !strings.Contains(view, want) {
			t.Errorf("help view missing %q: %s", want, view)
		}
	}
}

func TestTUIWorkResultWarningsPopulateDiagnostics(t *testing.T) {
	m := initialModel(config.Config{})
	m.screen = screenWorking
	m.workTotal = 4
	warnings := []string{
		"frontmatter parse warning in broken.md: yaml: unmarshal errors, falling back to raw markdown",
		"output path warning: the page \"one.md\" maps to \"Foo/index.html\" and the page \"two.md\" maps to \"foo/index.html\", which would be the same file on a case-insensitive filesystem",
		"missing referenced asset \"/assets/ghost.png\"",
	}
	res := &generator.BuildResult{
		Warnings:   warnings,
		PageCount:  2,
		ErrorCount: 0,
	}
	updated, _ := m.Update(workResultMsg{msg: "Build complete (cache miss)", res: res})
	m = updated.(model)
	if len(m.diagnostics) != len(warnings)+0 { // No ErrorCount warning, only warnings themselves
		t.Fatalf("diagnostics count = %d, want %d: %#v", len(m.diagnostics), len(warnings), m.diagnostics)
	}
	// Check each warning has nextAction mapping
	expectNext := map[string]string{
		"broken.md":                "fix frontmatter in broken.md",
		"case-insensitive":         "see docs/issues-420-422.md",
		"missing referenced asset": "la-famille check --asset-health",
	}
	for i, diag := range m.diagnostics {
		if diag.level != "warning" {
			t.Errorf("diag %d level = %q, want warning", i, diag.level)
		}
		found := false
		for substr, wantNext := range expectNext {
			if strings.Contains(strings.ToLower(diag.message), strings.ToLower(substr)) {
				if !strings.Contains(diag.nextAction, wantNext) {
					t.Errorf("diag %d message %q nextAction=%q want contains %q", i, diag.message, diag.nextAction, wantNext)
				}
				found = true
				break
			}
		}
		if !found {
			t.Errorf("unexpected diag message %q with nextAction %q", diag.message, diag.nextAction)
		}
	}
	view := m.View()
	// Diagnostics drawer should show Next hints via View even when not on drawer? Check drawer view itself:
	m.screen = screenDiagnostics
	viewDiag := m.View()
	for _, want := range []string{"Next: fix frontmatter in broken.md", "Next: see docs/issues-420-422.md", "Next: run `la-famille check --asset-health`"} {
		if !strings.Contains(viewDiag, want) {
			t.Errorf("diagnostics view missing Next hint %q: %s", want, viewDiag)
		}
	}
	if !strings.Contains(view, "warning(s) — open diagnostics") {
		t.Errorf("working view missing warning event hint: %s", view)
	}
}

func TestTUIDiagnosticNextActionMapping(t *testing.T) {
	tests := []struct {
		msg  string
		want string
	}{
		{"frontmatter parse warning in foo/bar.md: bad yaml, falling back to raw markdown", "fix frontmatter in foo/bar.md"},
		{"broken internal link \"missing.md\" -> \"missing.md\"", "la-famille check"},
		{"missing referenced asset \"/assets/x.png\"", "la-famille check --asset-health"},
		{"unusually large raster asset (200 B > 100 B threshold)", "la-famille check --asset-health"},
		{"suspicious image extension \".psd\"", "la-famille check --asset-health"},
		{"output path warning: a maps to \"a\" and b maps to \"b\", which would be the same file on a case-insensitive filesystem", "see docs/issues-420-422.md"},
		{"output path collision: \"a\" and \"b\" both map to \"x\"", "la-famille check"},
	}
	for _, tt := range tests {
		got := diagnosticNextAction(tt.msg)
		if !strings.Contains(got, tt.want) {
			t.Errorf("diagnosticNextAction(%q)=%q want contains %q", tt.msg, got, tt.want)
		}
	}
}

func TestTUIDiagnosticWarningLevelColor(t *testing.T) {
	m := initialModel(config.Config{})
	m.diagnostics = []diagnostic{
		{level: "warning", message: "warn msg", nextAction: "run check"},
		{level: "WARN", message: "upper warn", nextAction: "run check"},
		{level: "error", message: "err msg", nextAction: "fix tmpl"},
		{level: "ERROR", message: "upper err"},
	}
	m.screen = screenDiagnostics
	view := m.View()
	// Should contain both WARNING and ERROR labels (uppercased) but colors differ internally - just ensure both render
	if !strings.Contains(view, "WARNING") {
		t.Errorf("diagnostics view should render WARNING label: %s", view)
	}
	if !strings.Contains(view, "ERROR") {
		t.Errorf("diagnostics view should render ERROR label: %s", view)
	}
	// Ensure nextAction renders for both warning levels
	if !strings.Contains(view, "Next: run check") {
		t.Errorf("diagnostics view missing Next for warnings: %s", view)
	}
}

// Issue #660: while a build is in flight the working screen footer must
// not promise Enter/Esc return keys that the update loop swallows.
func TestTUIWorkingFooterDuringActiveBuild(t *testing.T) {
	m := initialModel(config.Config{})
	m.screen = screenWorking
	m.workMsg = "Building site..."
	m.workPhase = "Rendering pages"
	m.workCompleted, m.workTotal = 2, 4

	if view := m.View(); strings.Contains(view, "Press Enter or Esc to return to menu") {
		t.Fatalf("mid-build footer advertises inert keys: %s", view)
	}

	// Esc/Enter remain inert mid-build (kept behavior; footer just stops lying).
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEscape})
	if mEsc := updated.(model); mEsc.screen != screenWorking {
		t.Fatalf("esc mid-build: screen = %v, want screenWorking", mEsc.screen)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if mEnter := updated.(model); mEnter.screen != screenWorking {
		t.Fatalf("enter mid-build: screen = %v, want screenWorking", mEnter.screen)
	}

	// Once work is done the return hint is advertised again.
	m.workMsg = "Build complete (cache hit)"
	m.workPhase = "Complete"
	if view := m.View(); !strings.Contains(view, "Press Enter or Esc to return to menu") {
		t.Fatalf("completed-work footer missing return hint: %s", view)
	}
}

// Issue #661: selecting Build Site while a build is in flight must not
// reset the shared work state — the running build keeps ownership of it.
func TestTUIBuildSiteReentryMidBuild(t *testing.T) {
	m := initialModel(config.Config{})

	buildIdx, exportIdx := -1, -1
	for i, choice := range m.choices {
		switch choice.label {
		case "Build Site":
			buildIdx = i
		case "RAG Export":
			exportIdx = i
		}
	}
	if buildIdx < 0 || exportIdx < 0 {
		t.Fatal("menu missing Build Site / RAG Export entries")
	}

	// Start a build for real.
	m.cursor = buildIdx
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(model)
	if m.screen != screenWorking {
		t.Fatalf("build start: screen = %v, want screenWorking", m.screen)
	}

	// Mark in-flight state that a second task must not clobber.
	m.workMsg = "first build marker"
	m.workPhase = "Rendering pages"
	m.workEvents = []string{"first build event"}

	// Wander away mid-build via the issue's repro path: d → l → esc.
	for _, key := range []tea.KeyMsg{
		{Type: tea.KeyRunes, Runes: []rune{'d'}},
		{Type: tea.KeyRunes, Runes: []rune{'l'}},
		{Type: tea.KeyEscape},
	} {
		updated, _ = m.Update(key)
		m = updated.(model)
	}
	if m.screen != screenMenu {
		t.Fatalf("repro path should land on menu, got %v", m.screen)
	}

	// Trigger Build Site again — must not reset the running build's state.
	m.cursor = buildIdx
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(model)
	if m.workMsg != "first build marker" || m.workPhase != "Rendering pages" || len(m.workEvents) != 1 {
		t.Fatalf("second Build Site reset in-flight state: msg=%q phase=%q events=%v", m.workMsg, m.workPhase, m.workEvents)
	}
	if m.screen != screenWorking {
		t.Fatalf("second Build Site should surface the running build, got %v", m.screen)
	}

	// RAG Export shares the same async work state — guard it identically.
	m.screen = screenMenu
	m.cursor = exportIdx
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(model)
	if m.workMsg != "first build marker" || m.workPhase != "Rendering pages" {
		t.Fatalf("RAG Export mid-build reset in-flight state: msg=%q phase=%q", m.workMsg, m.workPhase)
	}
	if m.screen != screenWorking {
		t.Fatalf("RAG Export mid-build should surface the running task, got %v", m.screen)
	}
}

// Issue #663: starting a build or export must clear leftover confetti so
// the new run shows only its own animation.
func TestTUIBuildStartResetsConfetti(t *testing.T) {
	buildIdx, exportIdx := -1, -1
	for i, choice := range initialModel(config.Config{}).choices {
		switch choice.label {
		case "Build Site":
			buildIdx = i
		case "RAG Export":
			exportIdx = i
		}
	}

	for _, tc := range []struct {
		name   string
		cursor int
	}{
		{"build site", buildIdx},
		{"rag export", exportIdx},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := initialModel(config.Config{})
			m.confetti = confettiTotalFrames - 3 // leftover frozen rain
			m.cursor = tc.cursor
			updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
			m = updated.(model)
			if m.confetti != 0 {
				t.Fatalf("confetti after task start = %d, want 0", m.confetti)
			}
		})
	}
}

// Issue #663: leftover confetti must never paint over a running build.
func TestTUIConfettiNotRenderedMidBuild(t *testing.T) {
	m := initialModel(config.Config{})
	m.screen = screenWorking
	m.workMsg = "Building site..."
	m.confetti = confettiTotalFrames / 2
	if view := m.View(); strings.Contains(view, "✧") {
		t.Fatalf("confetti rendered while build still running: %s", view)
	}
	m.workMsg = "Build complete (cache hit)"
	if view := m.View(); !strings.Contains(view, "✧") {
		t.Fatalf("confetti missing after successful build: %s", view)
	}
}

// Issue #664: a server failure while the user is off the serve screen
// must not yank them to the working screen or stamp a wrong message.
func TestTUIServerErrorOnUnrelatedScreenStaysPut(t *testing.T) {
	m := initialModel(config.Config{})
	m.screen = screenChanges
	m.workMsg = "Build complete (cache hit)"

	wantErr := errors.New("listener blew up mid-run")
	updated, _ := m.Update(serverErrorMsg{err: wantErr})
	m = updated.(model)

	if m.screen != screenChanges {
		t.Fatalf("screen = %v, want %v (user should stay put)", m.screen, screenChanges)
	}
	if m.workMsg != "Build complete (cache hit)" {
		t.Fatalf("workMsg clobbered: %q", m.workMsg)
	}
	if m.workErr != nil {
		t.Fatalf("workErr stamped on unrelated screen: %v", m.workErr)
	}
	found := false
	for _, d := range m.diagnostics {
		if strings.Contains(d.message, wantErr.Error()) {
			found = true
		}
	}
	if !found {
		t.Fatal("server error missing from diagnostics")
	}
}

// Issue #664: on the serve screen the error still surfaces (the screen
// would otherwise claim RUNNING for a dead server), but the headline
// must reflect the actual failure, not a fixed startup message.
func TestTUIServerErrorOnServeScreenMessage(t *testing.T) {
	m := initialModel(config.Config{})
	m.screen = screenServe
	m.server = &http.Server{ReadHeaderTimeout: 5 * time.Second}

	wantErr := errors.New("listener blew up mid-run")
	updated, _ := m.Update(serverErrorMsg{err: wantErr})
	m = updated.(model)

	if m.screen != screenWorking {
		t.Fatalf("screen = %v, want screenWorking", m.screen)
	}
	if !errors.Is(m.workErr, wantErr) {
		t.Fatalf("workErr = %v, want %v", m.workErr, wantErr)
	}
	if strings.Contains(m.workMsg, "Unable to start server") {
		t.Fatalf("workMsg = %q, still the wrong startup-failure text", m.workMsg)
	}
	if !strings.Contains(m.workMsg, wantErr.Error()) {
		t.Fatalf("workMsg = %q, want it to reflect %q", m.workMsg, wantErr)
	}
}

func TestTUIServeServesUnderSiteURLBasePath(t *testing.T) {
	port, err := getFreePort()
	if err != nil {
		t.Fatalf("Failed to get free port: %v", err)
	}
	cfg := setupValidTestConfig(t, port)
	cfg.SiteURL = "https://example.com/repo"
	cfg.WatchMode = true

	m := initialModel(cfg)
	var serveIdx int
	for i, choice := range m.choices {
		if choice.label == "Serve Site" {
			serveIdx = i
			break
		}
	}
	m.cursor = serveIdx
	m = driveServe(t, m, cfg)
	if m.screen != screenServe || m.server == nil {
		t.Fatalf("serve did not start: screen=%v server=%v workErr=%v", m.screen, m.server, m.workErr)
	}
	defer m.stopServing()

	origin := fmt.Sprintf("http://127.0.0.1:%d", port)
	waitForServe(t, origin+"/")

	noRedirect := &http.Client{
		Timeout: 2 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	resp, err := noRedirect.Get(origin + "/")
	if err != nil {
		t.Fatalf("GET / failed: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Errorf("GET / = %d, want %d (redirect to base path)", resp.StatusCode, http.StatusFound)
	} else if loc := resp.Header.Get("Location"); loc != "/repo/" {
		t.Errorf("GET / Location = %q, want /repo/", loc)
	}

	resp, err = noRedirect.Get(origin + "/repo/")
	if err != nil {
		t.Fatalf("GET /repo/ failed: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("GET /repo/ = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	resp, err = noRedirect.Get(origin + "/repo/livereload")
	if err != nil {
		t.Fatalf("GET /repo/livereload failed: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("GET /repo/livereload = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	resp, err = noRedirect.Get(origin + "/livereload")
	if err != nil {
		t.Fatalf("GET /livereload failed: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("GET /livereload = %d, want %d under a base-path siteurl", resp.StatusCode, http.StatusNotFound)
	}
}

func waitForServe(t *testing.T, url string) {
	t.Helper()
	client := &http.Client{Timeout: 250 * time.Millisecond}
	deadline := time.Now().Add(5 * time.Second)
	for {
		resp, err := client.Get(url)
		if err == nil {
			_ = resp.Body.Close()
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("server did not come up at %s: %v", url, err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestTUIServeInitialBuildRunsAsync(t *testing.T) {
	port, err := getFreePort()
	if err != nil {
		t.Fatalf("Failed to get free port: %v", err)
	}
	cfg := setupValidTestConfig(t, port)

	m := initialModel(cfg)
	var serveIdx int
	for i, choice := range m.choices {
		if choice.label == "Serve Site" {
			serveIdx = i
			break
		}
	}
	m.cursor = serveIdx

	newModel, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}})
	m = newModel.(model)
	if cmd == nil {
		t.Fatal("Serve Site returned no command; the initial build still runs synchronously in Update")
	}
	if m.screen != screenWorking {
		t.Fatalf("screen = %v, want screenWorking while the initial build runs", m.screen)
	}
	if m.server != nil || m.serverCancel != nil {
		t.Fatal("server started before the initial build finished")
	}

	// The event loop stays live while the build runs: ctrl+c must still quit.
	if _, quitCmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC}); quitCmd == nil {
		t.Fatal("ctrl+c during the initial build produced no quit command")
	}

	res, berr := generator.Build(cfg)
	if berr != nil {
		t.Fatalf("initial build failed: %v", berr)
	}
	newModel, _ = m.Update(workResultMsg{msg: "Build complete (cache miss)", res: &res})
	m = newModel.(model)
	defer m.stopServing()
	if m.screen != screenServe || m.server == nil {
		t.Fatalf("screen=%v server=%v, want running server on screenServe", m.screen, m.server)
	}
}

func TestTUIWatchRebuildFailureKeepsStatsAndRecordsDiagnostic(t *testing.T) {
	m := initialModel(config.Config{})
	m.stats = &generator.BuildResult{PageCount: 7, Duration: 5 * time.Millisecond}

	newModel, _ := m.Update(statsUpdateMsg{err: errors.New("rebuild exploded")})
	m = newModel.(model)

	if m.stats == nil || m.stats.PageCount != 7 {
		t.Fatalf("failed rebuild clobbered the last good stats: %#v", m.stats)
	}
	if len(m.diagnostics) == 0 {
		t.Fatal("failed rebuild recorded no diagnostic")
	}
	last := m.diagnostics[len(m.diagnostics)-1]
	if last.level != "error" || !strings.Contains(last.message, "rebuild exploded") {
		t.Fatalf("diagnostic = %#v, want an error naming the failure", last)
	}
}

func TestTUIServeFooterDoesNotAdvertiseDeadWatchKey(t *testing.T) {
	m := initialModel(config.Config{WatchMode: true})
	m.screen = screenServe
	view := m.View()
	if strings.Contains(view, "w to toggle watch") || strings.Contains(view, "Press w") {
		t.Errorf("serve footer advertises the 'w' key but it is a no-op on this screen: %s", view)
	}
}
