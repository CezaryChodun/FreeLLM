//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	defaultFreeLLMURL = "http://localhost:3000"
	requestTimeout    = 120 * time.Second
	composeUpTimeout  = 10 * time.Minute
	readinessTimeout  = 2 * time.Minute
)

type modelSpec struct {
	Provider string
	Model    string
}

func (m modelSpec) ID() string {
	return m.Provider + "/" + m.Model
}

type yamlModelEntry struct {
	Model string `yaml:"model"`
}

type yamlGroupEntry struct {
	Name   string   `yaml:"name"`
	Models []string `yaml:"models"`
}

type yamlConfig struct {
	Models      []yamlModelEntry `yaml:"models"`
	ModelGroups []yamlGroupEntry `yaml:"model_groups,omitempty"`
}

type modelResult struct {
	Provider   string `json:"provider"`
	Model      string `json:"model"`
	ID         string `json:"id"`
	Status     string `json:"status"`
	HTTPStatus int    `json:"http_status,omitempty"`
	LatencyMS  int64  `json:"latency_ms,omitempty"`
	Error      string `json:"error,omitempty"`
	UpdatedAt  string `json:"updated_at"`
}

type providerResult struct {
	Provider  string `json:"provider"`
	Status    string `json:"status"`
	Passing   int    `json:"passing"`
	Total     int    `json:"total"`
	UpdatedAt string `json:"updated_at"`
}

type resultsDocument struct {
	UpdatedAt string                    `json:"updated_at"`
	Providers map[string]providerResult `json:"providers"`
	Models    []modelResult             `json:"models"`
}

type badge struct {
	SchemaVersion int    `json:"schemaVersion"`
	Label         string `json:"label"`
	Message       string `json:"message"`
	Color         string `json:"color"`
}

type composeStack struct {
	dir        string
	configPath string
	outputDir  string
}

func TestModels(t *testing.T) {
	repoRoot, err := findRepoRoot()
	if err != nil {
		t.Fatalf("locating repository root: %v", err)
	}

	outputDir := os.Getenv("INTEGRATION_RESULTS_DIR")
	if outputDir == "" {
		outputDir = filepath.Join(repoRoot, "integration-results")
	}
	outputDir, err = filepath.Abs(outputDir)
	if err != nil {
		t.Fatalf("resolving results directory: %v", err)
	}
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		t.Fatalf("creating results directory: %v", err)
	}

	configPath := filepath.Join(outputDir, "test-config.yml")
	specs, err := prepareTestConfig(repoRoot, configPath)
	if err != nil {
		t.Fatalf("preparing test-only model config: %v", err)
	}
	if len(specs) == 0 {
		t.Fatal("no models found in config.yml")
	}

	results := newResults(specs, time.Now().UTC())
	persist := func() {
		if err := writeStatusFiles(outputDir, results); err != nil {
			t.Errorf("writing status files: %v", err)
		}
	}

	masterKey := resolveMasterKey(repoRoot)
	if masterKey == "" {
		results.failAll("LITELLM_MASTER_KEY is not configured")
		persist()
		t.Fatal("LITELLM_MASTER_KEY must be set or present in deploy/.env")
	}

	baseURL := os.Getenv("FREELLM_URL")
	if baseURL == "" {
		baseURL = defaultFreeLLMURL
	}
	baseURL = strings.TrimRight(baseURL, "/")

	stack := &composeStack{
		dir:        filepath.Join(repoRoot, "deploy"),
		configPath: configPath,
		outputDir:  outputDir,
	}
	defer func() {
		logs := stack.captureLogs()
		if t.Failed() && len(logs) > 0 {
			t.Logf("Docker Compose logs (tail):\n%s", truncateTail(string(logs), 4000))
		}
		if err := stack.down(); err != nil {
			t.Logf("docker compose down failed: %v", err)
		}
	}()

	t.Log("Starting FreeLLM stack with Docker Compose")
	upCtx, cancelUp := context.WithTimeout(context.Background(), composeUpTimeout)
	err = stack.up(upCtx)
	cancelUp()
	if err != nil {
		results.failAll(truncateTail(err.Error(), 1000))
		persist()
		t.Fatalf("starting FreeLLM stack: %v", err)
	}

	client := &http.Client{}
	readyCtx, cancelReady := context.WithTimeout(context.Background(), readinessTimeout)
	err = waitForReadiness(readyCtx, baseURL, client)
	cancelReady()
	if err != nil {
		results.failAll(err.Error())
		persist()
		t.Fatalf("waiting for FreeLLM readiness: %v", err)
	}

	for i, spec := range specs {
		t.Logf("Testing model %s", spec.ID())
		result := probeModel(context.Background(), client, baseURL, masterKey, spec, time.Now().UTC())
		results.Models[i] = result

		if result.Status == "pass" {
			t.Logf("%s: working (HTTP %d, %dms)", spec.ID(), result.HTTPStatus, result.LatencyMS)
		} else {
			t.Logf("%s: failing: %s", spec.ID(), result.Error)
		}
	}

	persist()

	for _, result := range results.Models {
		if result.Status != "pass" {
			t.Errorf("model %s failed: %s", result.ID, result.Error)
		}
	}
}

func findRepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}

	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("go.mod not found in any parent directory")
		}
		dir = parent
	}
}

func prepareTestConfig(repoRoot, outputPath string) ([]modelSpec, error) {
	data, err := os.ReadFile(filepath.Join(repoRoot, "config.yml"))
	if err != nil {
		return nil, fmt.Errorf("reading config.yml: %w", err)
	}

	var cfg yamlConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parsing config.yml: %w", err)
	}

	existingGroups := make(map[string]bool, len(cfg.ModelGroups))
	for _, group := range cfg.ModelGroups {
		existingGroups[group.Name] = true
	}

	specs := make([]modelSpec, 0, len(cfg.Models))
	for _, entry := range cfg.Models {
		parts := strings.SplitN(entry.Model, "/", 2)
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			return nil, fmt.Errorf("invalid model entry %q: expected provider/model", entry.Model)
		}

		spec := modelSpec{Provider: parts[0], Model: parts[1]}
		specs = append(specs, spec)

		groupName := spec.ID()
		if existingGroups[groupName] {
			return nil, fmt.Errorf("model group %q already exists and conflicts with generated test group", groupName)
		}
		existingGroups[groupName] = true

		cfg.ModelGroups = append(cfg.ModelGroups, yamlGroupEntry{
			Name:   groupName,
			Models: []string{groupName},
		})
	}

	out, err := yaml.Marshal(&cfg)
	if err != nil {
		return nil, fmt.Errorf("serializing test config: %w", err)
	}
	if err := os.WriteFile(outputPath, out, 0o644); err != nil {
		return nil, fmt.Errorf("writing test config: %w", err)
	}

	return specs, nil
}

func resolveMasterKey(repoRoot string) string {
	if value := strings.TrimSpace(os.Getenv("LITELLM_MASTER_KEY")); value != "" {
		return value
	}

	data, err := os.ReadFile(filepath.Join(repoRoot, "deploy", ".env"))
	if err != nil {
		return ""
	}

	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		key, value, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(key) != "LITELLM_MASTER_KEY" {
			continue
		}
		return strings.Trim(strings.TrimSpace(value), `"'`)
	}

	return ""
}

func newResults(specs []modelSpec, now time.Time) *resultsDocument {
	updatedAt := now.UTC().Format(time.RFC3339)
	results := &resultsDocument{
		UpdatedAt: updatedAt,
		Providers: map[string]providerResult{},
		Models:    make([]modelResult, 0, len(specs)),
	}

	for _, spec := range specs {
		results.Models = append(results.Models, modelResult{
			Provider:  spec.Provider,
			Model:     spec.Model,
			ID:        spec.ID(),
			Status:    "fail",
			Error:     "not tested",
			UpdatedAt: updatedAt,
		})
	}

	return results
}

func (r *resultsDocument) failAll(message string) {
	for i := range r.Models {
		r.Models[i].Status = "fail"
		r.Models[i].Error = message
		r.Models[i].UpdatedAt = r.UpdatedAt
	}
}

func (r *resultsDocument) finalizeProviders() {
	r.Providers = make(map[string]providerResult)

	for _, model := range r.Models {
		provider := r.Providers[model.Provider]
		if provider.Provider == "" {
			provider = providerResult{
				Provider:  model.Provider,
				Status:    "fail",
				UpdatedAt: r.UpdatedAt,
			}
		}

		provider.Total++
		if model.Status == "pass" {
			provider.Passing++
		}
		if provider.Total > 0 && provider.Passing == provider.Total {
			provider.Status = "pass"
		} else {
			provider.Status = "fail"
		}

		r.Providers[model.Provider] = provider
	}
}

func (c *composeStack) run(ctx context.Context, args ...string) ([]byte, error) {
	composeArgs := append([]string{"compose", "-f", "docker-compose.yml"}, args...)
	cmd := exec.CommandContext(ctx, "docker", composeArgs...)
	cmd.Dir = c.dir
	cmd.Env = append(os.Environ(), "FREELLM_CONFIG_PATH="+c.configPath)
	return cmd.CombinedOutput()
}

func (c *composeStack) up(ctx context.Context) error {
	out, err := c.run(ctx, "up", "-d", "--build", "app")
	if err != nil {
		return fmt.Errorf("docker compose up failed: %w\n%s", err, truncateTail(string(out), 4000))
	}
	return nil
}

func (c *composeStack) captureLogs() []byte {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	out, err := c.run(ctx, "logs", "--no-color")
	if len(out) == 0 && err != nil {
		out = []byte(err.Error())
	}
	_ = os.WriteFile(filepath.Join(c.outputDir, "docker-compose.log"), out, 0o644)
	return out
}

func (c *composeStack) down() error {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	out, err := c.run(ctx, "down", "-v", "--remove-orphans")
	if err != nil {
		return fmt.Errorf("%w: %s", err, truncate(string(out), 1000))
	}
	return nil
}

func waitForReadiness(ctx context.Context, baseURL string, client *http.Client) error {
	endpoint := baseURL + "/v1/models"
	var lastErr error

	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return err
		}

		resp, err := client.Do(req)
		if err == nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
			lastErr = fmt.Errorf("GET /v1/models returned HTTP %d", resp.StatusCode)
		} else {
			lastErr = err
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("FreeLLM did not become ready: %w (last error: %v)", ctx.Err(), lastErr)
		case <-time.After(2 * time.Second):
		}
	}
}

func probeModel(ctx context.Context, client *http.Client, baseURL, masterKey string, spec modelSpec, now time.Time) modelResult {
	result := modelResult{
		Provider:  spec.Provider,
		Model:     spec.Model,
		ID:        spec.ID(),
		Status:    "fail",
		UpdatedAt: now.UTC().Format(time.RFC3339),
	}

	payload, err := json.Marshal(map[string]any{
		"model": spec.ID(),
		"messages": []map[string]string{
			{"role": "user", "content": "Reply with exactly: OK"},
		},
	})
	if err != nil {
		result.Error = fmt.Sprintf("building request: %v", err)
		return result
	}

	reqCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(
		reqCtx,
		http.MethodPost,
		baseURL+"/v1/chat/completions",
		bytes.NewReader(payload),
	)
	if err != nil {
		result.Error = fmt.Sprintf("creating request: %v", err)
		return result
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+masterKey)

	start := time.Now()
	resp, err := client.Do(req)
	result.LatencyMS = time.Since(start).Milliseconds()
	if err != nil {
		result.Error = fmt.Sprintf("request failed: %v", err)
		return result
	}
	defer func() { _ = resp.Body.Close() }()

	result.HTTPStatus = resp.StatusCode
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		result.Error = fmt.Sprintf("reading response: %v", err)
		return result
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		result.Error = fmt.Sprintf("HTTP %d: %s", resp.StatusCode, truncate(strings.TrimSpace(string(body)), 500))
		return result
	}

	content, err := extractContent(body)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	if strings.TrimSpace(content) == "" {
		result.Error = "empty response content"
		return result
	}

	result.Status = "pass"
	return result
}

func extractContent(body []byte) (string, error) {
	var envelope struct {
		Error   json.RawMessage `json:"error"`
		Choices []struct {
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}

	if err := json.Unmarshal(body, &envelope); err != nil {
		return "", fmt.Errorf("invalid JSON response: %w", err)
	}

	errorText := strings.TrimSpace(string(envelope.Error))
	if errorText != "" && errorText != "null" && errorText != `""` && errorText != "{}" {
		return "", fmt.Errorf("API error: %s", truncate(errorText, 300))
	}

	if len(envelope.Choices) == 0 {
		return "", fmt.Errorf("response has no choices")
	}

	raw := envelope.Choices[0].Message.Content
	if len(raw) == 0 || strings.TrimSpace(string(raw)) == "null" {
		return "", nil
	}

	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return text, nil
	}

	var parts []struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &parts); err == nil {
		var content strings.Builder
		for _, part := range parts {
			content.WriteString(part.Text)
		}
		return content.String(), nil
	}

	return "", fmt.Errorf("unexpected content format: %s", truncate(string(raw), 200))
}

func writeStatusFiles(outputDir string, results *resultsDocument) error {
	results.finalizeProviders()

	badgesDir := filepath.Join(outputDir, "badges")
	if err := os.RemoveAll(badgesDir); err != nil {
		return fmt.Errorf("clearing badges directory: %w", err)
	}
	if err := os.MkdirAll(badgesDir, 0o755); err != nil {
		return fmt.Errorf("creating badges directory: %w", err)
	}

	for providerName, provider := range results.Providers {
		color := "red"
		if provider.Status == "pass" {
			color = "brightgreen"
		}

		badgeFile := badge{
			SchemaVersion: 1,
			Label:         displayProvider(providerName),
			Message:       fmt.Sprintf("%d/%d passing", provider.Passing, provider.Total),
			Color:         color,
		}
		path := filepath.Join(badgesDir, "providers", safeFilename(providerName)+".json")
		if err := writeJSONFile(path, badgeFile, false); err != nil {
			return err
		}
	}

	for _, model := range results.Models {
		color := "red"
		message := "failing"
		if model.Status == "pass" {
			color = "brightgreen"
			message = "working"
		}

		badgeFile := badge{
			SchemaVersion: 1,
			Label:         "status",
			Message:       message,
			Color:         color,
		}
		path := filepath.Join(
			badgesDir,
			"models",
			safeFilename(model.Provider),
			safeFilename(model.Model)+".json",
		)
		if err := writeJSONFile(path, badgeFile, false); err != nil {
			return err
		}
	}

	if err := writeJSONFile(filepath.Join(outputDir, "results.json"), results, true); err != nil {
		return err
	}

	summary := buildSummary(results)
	if err := os.WriteFile(filepath.Join(outputDir, "summary.md"), []byte(summary), 0o644); err != nil {
		return fmt.Errorf("writing summary: %w", err)
	}

	return nil
}

func writeJSONFile(path string, value any, indent bool) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	var (
		data []byte
		err  error
	)
	if indent {
		data, err = json.MarshalIndent(value, "", "  ")
	} else {
		data, err = json.Marshal(value)
	}
	if err != nil {
		return err
	}
	data = append(data, '\n')

	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	return nil
}

func buildSummary(results *resultsDocument) string {
	var b strings.Builder

	b.WriteString("## Model integration status\n\n")
	b.WriteString("| Provider | Passing |\n")
	b.WriteString("|----------|--------|\n")
	for _, providerName := range sortedProviderNames(results.Providers) {
		provider := results.Providers[providerName]
		fmt.Fprintf(&b, "| %s | %d/%d |\n", displayProvider(providerName), provider.Passing, provider.Total)
	}

	b.WriteString("\n| Provider | Model | Status | HTTP | Latency (ms) | Details |\n")
	b.WriteString("|----------|-------|--------|------|--------------|--------|\n")
	for _, model := range results.Models {
		status := "❌ failing"
		if model.Status == "pass" {
			status = "✅ working"
		}
		details := strings.NewReplacer("|", "\\|", "\n", " ").Replace(model.Error)
		fmt.Fprintf(
			&b,
			"| %s | `%s` | %s | %d | %d | %s |\n",
			displayProvider(model.Provider),
			model.Model,
			status,
			model.HTTPStatus,
			model.LatencyMS,
			truncate(details, 200),
		)
	}

	return b.String()
}

func sortedProviderNames(providers map[string]providerResult) []string {
	names := make([]string, 0, len(providers))
	for name := range providers {
		names = append(names, name)
	}
	for i := 1; i < len(names); i++ {
		for j := i; j > 0 && names[j] < names[j-1]; j-- {
			names[j], names[j-1] = names[j-1], names[j]
		}
	}
	return names
}

func displayProvider(provider string) string {
	if provider == "" {
		return provider
	}
	return strings.ToUpper(provider[:1]) + provider[1:]
}

func safeFilename(name string) string {
	replacer := strings.NewReplacer("/", "_", "\\", "_", " ", "_")
	result := replacer.Replace(name)
	if result == "" || result == "." || result == ".." {
		return "unknown"
	}
	return result
}

func truncate(value string, maxRunes int) string {
	runes := []rune(value)
	if len(runes) <= maxRunes {
		return value
	}
	return string(runes[:maxRunes]) + "... (truncated)"
}

func truncateTail(value string, maxRunes int) string {
	runes := []rune(value)
	if len(runes) <= maxRunes {
		return value
	}
	return "... (truncated)\n" + string(runes[len(runes)-maxRunes:])
}
