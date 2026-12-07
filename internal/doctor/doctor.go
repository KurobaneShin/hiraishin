package doctor

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/KurobaneShin/hiraishin/internal/config"
	"github.com/KurobaneShin/hiraishin/internal/dispatch"
	"github.com/KurobaneShin/hiraishin/internal/ledger"
	"github.com/KurobaneShin/hiraishin/internal/scheduler"
)

type Deps struct {
	Now          func() time.Time
	LookPath     func(string) (string, error)
	ReadFile     func(string) ([]byte, error)
	Stat         func(string) (fs.FileInfo, error)
	Getenv       func(string) string
	HTTPGet      func(ctx context.Context, url string) error
	Exec         func(ctx context.Context, name string, args ...string) error
	WatchRunning func() bool
}

func DefaultDeps() Deps {
	return Deps{
		Now:      time.Now,
		LookPath: exec.LookPath,
		ReadFile: os.ReadFile,
		Stat:     os.Stat,
		Getenv:   os.Getenv,
		HTTPGet: func(ctx context.Context, url string) error {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
			if err != nil {
				return err
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return err
			}
			_ = resp.Body.Close()
			if resp.StatusCode >= 400 && resp.StatusCode != http.StatusMethodNotAllowed && resp.StatusCode != http.StatusNotAcceptable {
				return fmt.Errorf("HTTP %d", resp.StatusCode)
			}
			return nil
		},
		Exec: func(ctx context.Context, name string, args ...string) error {
			return exec.CommandContext(ctx, name, args...).Run()
		},
	}
}

type Finding struct {
	Category string `json:"category"`
	Provider string `json:"provider,omitempty"`
	Name     string `json:"name"`
	OK       bool   `json:"ok"`
	Detail   string `json:"detail,omitempty"`
}

type Report struct {
	Healthy  bool      `json:"healthy"`
	Findings []Finding `json:"findings"`
}

func Check(ctx context.Context, cfg *config.Config, r *ledger.Tx, deps Deps) (Report, error) {
	if deps.Now == nil {
		deps.Now = time.Now
	}
	rows, err := r.Providers(ctx)
	if err != nil {
		return Report{}, fmt.Errorf("load providers: %w", err)
	}
	state := map[string]ledger.ProviderRow{}
	for _, p := range rows {
		state[p.ID] = p
	}
	windows, err := r.Windows(ctx)
	if err != nil {
		return Report{}, fmt.Errorf("load windows: %w", err)
	}
	sampled := map[string]time.Time{}
	for _, w := range windows {
		if w.Confidence != ledger.ConfidenceInferred && w.SampledAt.After(sampled[w.ProviderID]) {
			sampled[w.ProviderID] = w.SampledAt
		}
	}
	jobs, err := r.Jobs(ctx, ledger.JobRunningState, ledger.JobDispatchingState, ledger.JobFailingOverState)
	if err != nil {
		return Report{}, fmt.Errorf("load jobs: %w", err)
	}
	checks := []Finding{}
	checks = append(checks, binaryFindings(cfg, deps.LookPath)...)
	checks = append(checks, authFindings(cfg, state, deps)...)
	checks = append(checks, modelFindings(cfg, deps)...)
	checks = append(checks, accountFindings(cfg, rows, windows)...)
	checks = append(checks, sensorFindings(cfg, sampled, deps.Now)...)
	if deps.WatchRunning != nil {
		checks = append(checks, watchFinding(deps.WatchRunning()))
	}
	checks = append(checks, worktreeFindings(ctx, jobs)...)
	checks = append(checks, integrationFindings(ctx, cfg, jobs, deps)...)
	healthy := true
	for _, c := range checks {
		if !c.OK {
			healthy = false
			break
		}
	}
	return Report{Healthy: healthy, Findings: checks}, nil
}

func accountFindings(cfg *config.Config, rows []ledger.ProviderRow, windows []ledger.WindowRow) []Finding {
	var out []Finding
	firstOnAccount := map[[2]string]string{}
	for _, p := range scheduler.Snapshot(cfg, rows, windows) {
		a := p.Config.Account
		if a == nil || !p.Config.IsEnabled() {
			continue
		}
		poolFrom := config.WindowFromConfig
		if p.Config.PoolFromAccount {
			poolFrom = "account"
		}
		var ws []string
		for _, w := range p.Windows {
			ws = append(ws, w.Name+" "+w.Source)
		}
		detail := fmt.Sprintf("%s · org %s · tier %s · pool %s (from %s) · windows %s", a.MaskedEmail(), a.ShortOrg(), cmp.Or(a.Tier, "unknown"), p.Config.SharedQuotaPool, poolFrom, cmp.Or(strings.Join(ws, ", "), "none"))
		out = append(out, Finding{Category: "account", Provider: p.ID, Name: cmp.Or(a.Plan, "unknown plan"), OK: true, Detail: detail})
		if f, ok := hiddenWindows(p.ID, p.Config, windows); ok {
			out = append(out, f)
		}
		key := [2]string{a.OrgID, a.AccountID}
		first, seen := firstOnAccount[key]
		if !seen {
			firstOnAccount[key] = p.ID
			continue
		}
		if pool := cfg.Providers[first].SharedQuotaPool; pool != p.Config.SharedQuotaPool {
			out = append(out, Finding{Category: "account", Provider: p.ID, Name: "shared pool", Detail: fmt.Sprintf("same Claude account as %s but shared_quota_pool %q (%s has %q), so the quota counts twice: remove shared_quota_pool from both", first, p.Config.SharedQuotaPool, first, pool)})
		}
	}
	return out
}

func hiddenWindows(id string, p config.Provider, windows []ledger.WindowRow) (Finding, bool) {
	var listed, missing []string
	for _, w := range p.Windows {
		if w.Source != "" {
			return Finding{}, false
		}
		listed = append(listed, w.Name)
	}
	known := config.PlanWindows(p.Account.Plan)
	for _, w := range windows {
		if w.ProviderID == id {
			known = append(known, config.Window{Name: w.Name})
		}
	}
	for _, w := range known {
		if !slices.Contains(listed, w.Name) && !slices.Contains(missing, w.Name) {
			missing = append(missing, w.Name)
		}
	}
	if len(listed) == 0 || len(missing) == 0 {
		return Finding{}, false
	}
	names := strings.Join(missing, ", ")
	return Finding{Category: "account", Provider: id, Name: "windows", Detail: fmt.Sprintf("the %s account has %s but [[providers.%s.windows]] lists only %s, so the quota brake ignores %s: remove the windows list or add %s", p.Account.Plan, names, id, strings.Join(listed, ", "), names, names)}, true
}

func binaryFindings(cfg *config.Config, lookPath func(string) (string, error)) []Finding {
	var out []Finding
	for _, id := range cfg.ProviderIDs() {
		p := cfg.Providers[id]
		if !p.IsEnabled() {
			continue
		}
		bin := binaryForHarness(p.Harness)
		_, err := lookPath(bin)
		c := Finding{Category: "binary", Provider: id, Name: bin}
		if err != nil {
			c.Detail = "not found in PATH"
		} else {
			c.OK = true
			c.Detail = "found"
		}
		out = append(out, c)
	}
	return out
}

func binaryForHarness(harness string) string {
	switch harness {
	case config.HarnessClaudeCode, config.HarnessGLMClaude:
		return "claude"
	case config.HarnessKimiNative:
		return "kimi"
	case config.HarnessOpenCode:
		return "opencode"
	case config.HarnessAgy:
		return "agy"
	case config.HarnessCodex:
		return "codex"
	case config.HarnessGeminiCLI:
		return "gemini"
	case config.HarnessGrokBuild:
		return "grok"
	}
	return harness
}

func authFindings(cfg *config.Config, state map[string]ledger.ProviderRow, deps Deps) []Finding {
	var out []Finding
	for _, id := range cfg.ProviderIDs() {
		p := cfg.Providers[id]
		if !p.IsEnabled() {
			continue
		}
		row, hasRow := state[id]
		if hasRow && row.State == ledger.StateAuthError {
			out = append(out, Finding{Category: "auth", Provider: id, Name: "provider state", Detail: row.LastError})
		}
		if p.Harness == config.HarnessClaudeCode || p.Harness == config.HarnessGLMClaude {
			out = append(out, claudeTokenFinding(id, p, deps))
		}
		if p.Harness == config.HarnessGrokBuild {
			out = append(out, grokAuthFinding(id, deps))
		}
		if p.Harness == config.HarnessGLMClaude && p.APIKeyEnv != "" {
			out = append(out, envFinding(id, p.APIKeyEnv, deps.Getenv))
		}
		if p.APIKeyEnv != "" && p.Harness != config.HarnessGLMClaude {
			out = append(out, envFinding(id, p.APIKeyEnv, deps.Getenv))
		}
	}
	return out
}

func claudeTokenFinding(id string, p config.Provider, deps Deps) Finding {
	dir := claudeDir(p, deps.Getenv)
	valid, expiresAt, refreshable, err := readClaudeToken(dir, deps.Now(), deps.ReadFile)
	c := Finding{Category: "auth", Provider: id, Name: "claude token"}
	switch {
	case err != nil:
		c.Detail = err.Error()
	case refreshable && (!valid || (!expiresAt.IsZero() && deps.Now().After(expiresAt.Add(-time.Hour)))):
		c.OK = true
		c.Detail = "access token expired or expiring; Claude Code refreshes it on next use"
	case !valid:
		c.Detail = "missing or expired"
	case !expiresAt.IsZero() && deps.Now().After(expiresAt.Add(-time.Hour)):
		c.Detail = fmt.Sprintf("expires at %s", expiresAt.UTC().Format(time.RFC3339))
	default:
		c.OK = true
		if expiresAt.IsZero() {
			c.Detail = "valid, no expiry recorded"
		} else {
			c.Detail = fmt.Sprintf("valid until %s", expiresAt.UTC().Format(time.RFC3339))
		}
	}
	return c
}

func claudeDir(p config.Provider, getenv func(string) string) string {
	home := getenv("HOME")
	if p.ConfigDir == "" {
		return filepath.Join(home, ".claude")
	}
	return config.ExpandHome(p.ConfigDir, home)
}

func readClaudeToken(dir string, now time.Time, readFile func(string) ([]byte, error)) (bool, time.Time, bool, error) {
	b, err := readFile(filepath.Join(dir, ".credentials.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return false, time.Time{}, false, nil
	}
	if err != nil {
		return false, time.Time{}, false, err
	}
	var doc struct {
		OAuth struct {
			AccessToken  string `json:"accessToken"`
			RefreshToken string `json:"refreshToken"`
			ExpiresAt    int64  `json:"expiresAt"`
		} `json:"claudeAiOauth"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return false, time.Time{}, false, fmt.Errorf("parse credentials: %w", err)
	}
	refreshable := doc.OAuth.RefreshToken != ""
	if doc.OAuth.AccessToken == "" {
		return false, time.Time{}, refreshable, nil
	}
	if doc.OAuth.ExpiresAt > 0 && !now.Before(time.UnixMilli(doc.OAuth.ExpiresAt)) {
		return false, time.Time{}, refreshable, nil
	}
	var at time.Time
	if doc.OAuth.ExpiresAt > 0 {
		at = time.UnixMilli(doc.OAuth.ExpiresAt)
	}
	return true, at, refreshable, nil
}

func envFinding(id, name string, getenv func(string) string) Finding {
	c := Finding{Category: "auth", Provider: id, Name: name}
	if getenv(name) == "" {
		c.Detail = "not set"
	} else {
		c.OK = true
		c.Detail = "set"
	}
	return c
}

func grokAuthFinding(id string, deps Deps) Finding {
	c := Finding{Category: "auth", Provider: id, Name: "grok login"}
	home := ""
	if deps.Getenv != nil {
		home = deps.Getenv("HOME")
	}
	now := time.Now()
	if deps.Now != nil {
		now = deps.Now()
	}
	loggedIn, expiresAt, refreshable, err := readGrokAuth(home, deps.ReadFile)
	valid := loggedIn && (expiresAt.IsZero() || now.Before(expiresAt))
	expiringSoon := !expiresAt.IsZero() && now.After(expiresAt.Add(-time.Hour))
	switch {
	case err != nil:
		c.Detail = err.Error()
	case refreshable && (!valid || expiringSoon):
		c.OK = true
		c.Detail = "access expired or expiring; Grok refreshes it"
	case !loggedIn:
		c.Detail = "not logged in"
	case !valid:
		c.Detail = "expired"
	case expiringSoon:
		c.Detail = fmt.Sprintf("expires at %s", expiresAt.UTC().Format(time.RFC3339))
	default:
		c.OK = true
		if expiresAt.IsZero() {
			c.Detail = "logged in, no expiry recorded"
		} else {
			c.Detail = fmt.Sprintf("valid until %s", expiresAt.UTC().Format(time.RFC3339))
		}
	}
	return c
}

func readGrokAuth(home string, readFile func(string) ([]byte, error)) (bool, time.Time, bool, error) {
	if readFile == nil {
		return false, time.Time{}, false, errors.New("read grok auth: no reader")
	}
	b, err := readFile(filepath.Join(home, ".grok", "auth.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return false, time.Time{}, false, nil
	}
	if err != nil {
		return false, time.Time{}, false, err
	}
	type cred struct {
		Key     string `json:"key"`
		Refresh string `json:"refresh_token"`
		Expires string `json:"expires_at"`
	}
	var doc map[string]cred
	if json.Unmarshal(b, &doc) != nil || len(doc) == 0 {
		var one cred
		if json.Unmarshal(b, &one) != nil {
			return false, time.Time{}, false, errors.New("parse grok auth")
		}
		doc = map[string]cred{"one": one}
	}
	var loggedIn, refreshable bool
	var best time.Time
	var any bool
	for _, c := range doc {
		if c.Key == "" && c.Refresh == "" {
			continue
		}
		any = true
		if c.Key != "" {
			loggedIn = true
		}
		if c.Refresh != "" {
			refreshable = true
			loggedIn = true
		}
		for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
			t, err := time.Parse(layout, c.Expires)
			if err != nil {
				continue
			}
			if best.IsZero() || t.After(best) {
				best = t
			}
			break
		}
	}
	if !any {
		return false, time.Time{}, false, nil
	}
	return loggedIn, best, refreshable, nil
}

func modelFindings(cfg *config.Config, deps Deps) []Finding {
	var out []Finding
	for _, id := range cfg.ProviderIDs() {
		p := cfg.Providers[id]
		if !p.IsEnabled() || p.Harness != config.HarnessGrokBuild {
			continue
		}
		out = append(out, grokModelFinding(id, p, deps))
	}
	return out
}

func grokModelFinding(id string, p config.Provider, deps Deps) Finding {
	c := Finding{Category: "model", Provider: id, Name: "model", OK: true}
	if p.Model == "" {
		c.Detail = "CLI default"
		return c
	}
	c.Detail = p.Model
	if deps.ReadFile == nil {
		return c
	}
	home := ""
	if deps.Getenv != nil {
		home = deps.Getenv("HOME")
	}
	b, err := deps.ReadFile(filepath.Join(home, ".grok", "models_cache.json"))
	if err != nil {
		return c
	}
	ids := grokModelIDs(b)
	if len(ids) == 0 {
		return c
	}
	if !slices.Contains(ids, p.Model) {
		c.OK = false
		c.Detail = fmt.Sprintf("%s is not in ~/.grok/models_cache.json", p.Model)
	}
	return c
}

func grokModelIDs(b []byte) []string {
	var top map[string]json.RawMessage
	if json.Unmarshal(b, &top) != nil {
		return nil
	}
	raw, ok := top["models"]
	if !ok {
		return nil
	}
	var asStrings []string
	if json.Unmarshal(raw, &asStrings) == nil {
		var out []string
		for _, id := range asStrings {
			if id != "" {
				out = append(out, id)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	var list []struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Model   string `json:"model"`
		ModelID string `json:"model_id"`
	}
	if json.Unmarshal(raw, &list) == nil {
		var out []string
		for _, m := range list {
			if id := cmp.Or(m.ID, m.ModelID, m.Model, m.Name); id != "" {
				out = append(out, id)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil || len(obj) == 0 {
		return nil
	}
	var out []string
	for k, v := range obj {
		body := strings.TrimSpace(string(v))
		if k == "" || body == "" || body == "null" {
			continue
		}
		if strings.HasPrefix(body, "{") || strings.HasPrefix(body, "\"") {
			out = append(out, k)
		}
	}
	if len(out) == 0 {
		return nil
	}
	slices.Sort(out)
	return out
}

func sensorFindings(cfg *config.Config, sampled map[string]time.Time, now func() time.Time) []Finding {
	var out []Finding
	for _, id := range cfg.ProviderIDs() {
		p := cfg.Providers[id]
		if !p.IsEnabled() {
			continue
		}
		interval := time.Duration(p.Sensor.PollIntervalSec) * time.Second
		at, ok := sampled[id]
		c := Finding{Category: "sensor", Provider: id, Name: "freshness"}
		switch {
		case !ok && p.Sensor.Mode == "output_regex":
			c.OK = true
			c.Detail = "no percentage sample; limits come from output"
		case !ok:
			c.Detail = "no sample recorded"
		case now().Sub(at) > 2*interval:
			c.Detail = fmt.Sprintf("stale: last sample %s ago", now().Sub(at).Round(time.Second))
		default:
			c.OK = true
			c.Detail = fmt.Sprintf("last sample %s ago", now().Sub(at).Round(time.Second))
		}
		out = append(out, c)
	}
	return out
}

func watchFinding(running bool) Finding {
	if running {
		return Finding{Category: "watch", Name: "running", OK: true, Detail: "hiraishin watch holds the watch lock"}
	}
	return Finding{Category: "watch", Name: "running", Detail: "not running: no usage sampling and no failover; run it as a service: hiraishin watch --install"}
}

func worktreeFindings(ctx context.Context, jobs []ledger.JobRow) []Finding {
	var out []Finding
	for _, j := range jobs {
		c := Finding{Category: "worktree", Provider: j.CurrentProvider, Name: j.ID}
		cp, err := dispatch.ReadCheckpoint(ctx, j.WorktreePath)
		if err != nil {
			c.Detail = err.Error()
			out = append(out, c)
			continue
		}
		if j.Branch != "" && cp.Branch != j.Branch {
			c.Detail = fmt.Sprintf("branch %s, want %s", cp.Branch, j.Branch)
			out = append(out, c)
			continue
		}
		c.OK = true
		c.Detail = fmt.Sprintf("HEAD %s branch %s dirty=%d", shortSHA(cp.Head), cp.Branch, len(cp.Dirty))
		out = append(out, c)
	}
	return out
}

func shortSHA(s string) string {
	if len(s) > 8 {
		return s[:8]
	}
	return s
}

func integrationFindings(ctx context.Context, cfg *config.Config, jobs []ledger.JobRow, deps Deps) []Finding {
	var out []Finding
	if cfg.Integrations.AIMemory != nil && cfg.Integrations.AIMemory.Enabled {
		out = append(out, aiMemoryFinding(ctx, cfg.Integrations.AIMemory, deps))
	}
	if cfg.Integrations.QMD != nil && cfg.Integrations.QMD.Enabled {
		out = append(out, qmdFinding(ctx, deps))
	}
	if cfg.Integrations.Graphify != nil && cfg.Integrations.Graphify.Enabled {
		out = append(out, graphifyFinding(deps, jobs))
	}
	return out
}

func aiMemoryFinding(ctx context.Context, m *config.AIMemory, deps Deps) Finding {
	c := Finding{Category: "integration", Name: "ai-memory"}
	if m.Transport == "" || m.Transport == "http" {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		if err := deps.HTTPGet(ctx, cmp.Or(m.URL, config.DefaultAIMemoryURL)); err != nil {
			c.Detail = err.Error()
			return c
		}
		c.OK = true
		c.Detail = "reachable"
		return c
	}
	if _, err := deps.LookPath("ai-memory"); err != nil {
		c.Detail = "ai-memory not on PATH"
		return c
	}
	c.OK = true
	c.Detail = "binary on PATH"
	return c
}

func qmdFinding(ctx context.Context, deps Deps) Finding {
	c := Finding{Category: "integration", Name: "qmd"}
	if _, err := deps.LookPath("qmd"); err != nil {
		c.Detail = "qmd not on PATH"
		return c
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := deps.Exec(ctx, "qmd", "status"); err != nil {
		c.Detail = err.Error()
		return c
	}
	c.OK = true
	c.Detail = "ok"
	return c
}

func graphifyFinding(deps Deps, jobs []ledger.JobRow) Finding {
	c := Finding{Category: "integration", Name: "graphify"}
	if _, err := deps.LookPath("graphify"); err == nil {
		c.OK = true
		c.Detail = "binary on PATH"
		return c
	}
	for _, j := range jobs {
		root := filepath.Join(j.WorktreePath, "graphify-out", "graph.json")
		if _, err := deps.Stat(root); err == nil {
			c.OK = true
			c.Detail = "graph.json present"
			return c
		}
	}
	if cwd, err := os.Getwd(); err == nil {
		if _, err := deps.Stat(filepath.Join(cwd, "graphify-out", "graph.json")); err == nil {
			c.OK = true
			c.Detail = "graph.json present"
			return c
		}
	}
	c.Detail = "graphify not on PATH and graphify-out/graph.json not found"
	return c
}

func RenderText(out *strings.Builder, r Report) {
	for _, c := range r.Findings {
		status := "FAIL"
		if c.OK {
			status = "ok"
		}
		line := fmt.Sprintf("[%s] %s", status, c.Category)
		if c.Provider != "" {
			line += ":" + c.Provider
		}
		line += "/" + c.Name
		if c.Detail != "" {
			line += " - " + c.Detail
		}
		out.WriteString(line + "\n")
	}
	if r.Healthy {
		out.WriteString("doctor: healthy\n")
	} else {
		out.WriteString("doctor: problems detected\n")
	}
}
