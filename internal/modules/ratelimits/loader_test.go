package ratelimits

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cezarychodun/freellms/internal/modules/models"
)

type fakeModelRepo struct {
	nextID   int
	byKey    map[string]*models.Model
	usage    map[int]bool
	upserted int
	pruned   bool
}

func newFakeModelRepo() *fakeModelRepo {
	return &fakeModelRepo{
		byKey: make(map[string]*models.Model),
		usage: make(map[int]bool),
	}
}

func (f *fakeModelRepo) Upsert(m *models.Model) (int, error) {
	f.upserted++
	key := m.Provider + "/" + m.Name
	if existing, ok := f.byKey[key]; ok {
		m.ID = existing.ID
		return existing.ID, nil
	}
	f.nextID++
	copied := *m
	copied.ID = f.nextID
	f.byKey[key] = &copied
	m.ID = f.nextID
	return f.nextID, nil
}

func (f *fakeModelRepo) DeleteExcept(keepIDs []int) error {
	f.pruned = true
	keep := make(map[int]bool, len(keepIDs))
	for _, id := range keepIDs {
		keep[id] = true
	}
	for key, model := range f.byKey {
		if !keep[model.ID] {
			delete(f.byKey, key)
			delete(f.usage, model.ID)
		}
	}
	return nil
}

type fakeRateLimitRepo struct {
	limits [][2]string
	values []RateLimit
	clears int
}

func (f *fakeRateLimitRepo) Clear() error {
	f.clears++
	f.limits = nil
	f.values = nil
	return nil
}

func (f *fakeRateLimitRepo) Create(rl *RateLimit) error {
	f.limits = append(f.limits, [2]string{rl.ModelProvider, rl.ModelName})
	f.values = append(f.values, *rl)
	return nil
}

type fakeGroupRepo struct {
	nextID  int
	groups  map[string]int
	members map[int][]int
	clears  int
}

func newFakeGroupRepo() *fakeGroupRepo {
	return &fakeGroupRepo{
		groups:  make(map[string]int),
		members: make(map[int][]int),
	}
}

func (f *fakeGroupRepo) Clear() error {
	f.clears++
	f.groups = make(map[string]int)
	f.members = make(map[int][]int)
	return nil
}

func (f *fakeGroupRepo) Create(name string) (int, error) {
	if id, ok := f.groups[name]; ok {
		return id, nil
	}
	f.nextID++
	f.groups[name] = f.nextID
	return f.nextID, nil
}

func (f *fakeGroupRepo) AddMember(groupID, modelID int) error {
	f.members[groupID] = append(f.members[groupID], modelID)
	return nil
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("creating directory: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writing %s: %v", path, err)
	}
}

func setupConfig(t *testing.T, configYAML, geminiDefaults, groqDefaults string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.yml")
	defaultsDir := filepath.Join(dir, "defaults")
	writeFile(t, configPath, configYAML)
	if geminiDefaults != "" {
		writeFile(t, filepath.Join(defaultsDir, "gemini.yml"), geminiDefaults)
	}
	if groqDefaults != "" {
		writeFile(t, filepath.Join(defaultsDir, "groq.yml"), groqDefaults)
	}
	return configPath, defaultsDir
}

const geminiDefaultsYAML = `- name: gemini-flash
  TPM: 100000
  RPM: 5
  RPD: 20
- name: gemma-4
  TPM: 0
  RPM: 15
  RPD: 1500
`

const groqDefaultsYAML = `- name: openai/gpt-oss-120b
  TPM: 8000
  RPM: 10
  RPD: 100
`

func TestLoadConfigResolvesModelsRateLimitsAndGroups(t *testing.T) {
	configYAML := `models:
  - model: gemini/gemini-flash
  - model: gemini/gemma-4
  - model: groq/openai/gpt-oss-120b
model_groups:
  - name: fast
    models:
      - gemini/gemini-flash
      - groq/openai/gpt-oss-120b
`
	configPath, defaultsDir := setupConfig(t, configYAML, geminiDefaultsYAML, groqDefaultsYAML)

	modelRepo := newFakeModelRepo()
	modelRepo.byKey["gemini/gemini-flash"] = &models.Model{ID: 42, Name: "gemini-flash", Provider: "gemini", Instance: 1}
	modelRepo.byKey["stale/old-model"] = &models.Model{ID: 99, Name: "old-model", Provider: "stale", Instance: 1}
	modelRepo.usage[42] = true
	modelRepo.usage[99] = true
	modelRepo.nextID = 100

	rateLimitRepo := &fakeRateLimitRepo{}
	groupRepo := newFakeGroupRepo()

	if err := LoadConfig(modelRepo, rateLimitRepo, groupRepo, configPath, defaultsDir); err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}

	if len(modelRepo.byKey) != 3 {
		t.Fatalf("models = %d, want 3: %+v", len(modelRepo.byKey), modelRepo.byKey)
	}
	if got := modelRepo.byKey["gemini/gemini-flash"].ID; got != 42 {
		t.Fatalf("existing model ID = %d, want preserved ID 42", got)
	}
	if !modelRepo.usage[42] {
		t.Fatal("usage for existing model was not preserved")
	}
	if _, ok := modelRepo.byKey["stale/old-model"]; ok {
		t.Fatal("stale model was not pruned")
	}
	if modelRepo.usage[99] {
		t.Fatal("usage for stale model should be pruned")
	}
	if _, ok := modelRepo.byKey["groq/openai/gpt-oss-120b"]; !ok {
		t.Fatal("model name containing a slash was not loaded")
	}

	if rateLimitRepo.clears != 1 || len(rateLimitRepo.values) != 3 {
		t.Fatalf("rate limit clear=%d values=%d", rateLimitRepo.clears, len(rateLimitRepo.values))
	}
	values := make(map[string]RateLimit)
	for _, value := range rateLimitRepo.values {
		values[value.ModelProvider+"/"+value.ModelName] = value
	}
	geminiRL := values["gemini/gemini-flash"]
	if geminiRL.InputTokensPerMinute != 100000 || geminiRL.RequestsPerMinute != 5 || geminiRL.RequestsPerDay != 20 {
		t.Fatalf("unexpected gemini rate limit: %+v", geminiRL)
	}
	groqRL := values["groq/openai/gpt-oss-120b"]
	if groqRL.InputTokensPerMinute != 8000 || groqRL.RequestsPerMinute != 10 || groqRL.RequestsPerDay != 100 {
		t.Fatalf("unexpected groq rate limit: %+v", groqRL)
	}

	if groupRepo.clears != 1 {
		t.Fatalf("group clears = %d, want 1", groupRepo.clears)
	}
	fastID := groupRepo.groups["fast"]
	members := groupRepo.members[fastID]
	if len(members) != 2 {
		t.Fatalf("fast group members = %v, want 2", members)
	}
	if members[0] != 42 || members[1] == 0 {
		t.Fatalf("unexpected group member IDs: %v", members)
	}
}

func TestLoadConfigIsIdempotentAndKeepsModelIDs(t *testing.T) {
	configYAML := `models:
  - model: gemini/gemini-flash
`
	configPath, defaultsDir := setupConfig(t, configYAML, geminiDefaultsYAML, "")

	modelRepo := newFakeModelRepo()
	rateLimitRepo := &fakeRateLimitRepo{}
	groupRepo := newFakeGroupRepo()

	if err := LoadConfig(modelRepo, rateLimitRepo, groupRepo, configPath, defaultsDir); err != nil {
		t.Fatalf("first LoadConfig: %v", err)
	}
	firstID := modelRepo.byKey["gemini/gemini-flash"].ID

	if err := LoadConfig(modelRepo, rateLimitRepo, groupRepo, configPath, defaultsDir); err != nil {
		t.Fatalf("second LoadConfig: %v", err)
	}
	if secondID := modelRepo.byKey["gemini/gemini-flash"].ID; secondID != firstID {
		t.Fatalf("model ID changed after reload: %d -> %d", firstID, secondID)
	}
	if len(rateLimitRepo.values) != 1 {
		t.Fatalf("rate limit values = %d, want 1", len(rateLimitRepo.values))
	}
}

func TestLoadConfigValidationErrorsDoNotMutateStorage(t *testing.T) {
	tests := []struct {
		name           string
		configYAML     string
		geminiDefaults string
		wantErr        string
	}{
		{
			name: "invalid model reference",
			configYAML: `models:
  - model: gemini
`,
			geminiDefaults: geminiDefaultsYAML,
			wantErr:        "expected provider/model",
		},
		{
			name: "duplicate model",
			configYAML: `models:
  - model: gemini/gemini-flash
  - model: gemini/gemini-flash
`,
			geminiDefaults: geminiDefaultsYAML,
			wantErr:        "duplicate model",
		},
		{
			name: "missing model defaults entry",
			configYAML: `models:
  - model: gemini/unknown-model
`,
			geminiDefaults: geminiDefaultsYAML,
			wantErr:        "no rate limit defaults",
		},
		{
			name: "missing provider defaults file",
			configYAML: `models:
  - model: groq/openai/gpt-oss-120b
`,
			geminiDefaults: geminiDefaultsYAML,
			wantErr:        "loading defaults for groq",
		},
		{
			name: "duplicate group",
			configYAML: `models:
  - model: gemini/gemini-flash
model_groups:
  - name: fast
    models: []
  - name: fast
    models: []
`,
			geminiDefaults: geminiDefaultsYAML,
			wantErr:        "duplicate model group",
		},
		{
			name: "empty group name",
			configYAML: `models:
  - model: gemini/gemini-flash
model_groups:
  - name: " "
    models: []
`,
			geminiDefaults: geminiDefaultsYAML,
			wantErr:        "cannot be empty",
		},
		{
			name: "group references unknown model",
			configYAML: `models:
  - model: gemini/gemini-flash
model_groups:
  - name: fast
    models:
      - gemini/gemma-4
`,
			geminiDefaults: geminiDefaultsYAML,
			wantErr:        "not listed in models",
		},
		{
			name: "group references invalid model",
			configYAML: `models:
  - model: gemini/gemini-flash
model_groups:
  - name: fast
    models:
      - gemini
`,
			geminiDefaults: geminiDefaultsYAML,
			wantErr:        "expected provider/model",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			configPath, defaultsDir := setupConfig(t, tt.configYAML, tt.geminiDefaults, "")
			modelRepo := newFakeModelRepo()
			modelRepo.byKey["gemini/existing"] = &models.Model{ID: 1, Name: "existing", Provider: "gemini", Instance: 1}
			rateLimitRepo := &fakeRateLimitRepo{}
			groupRepo := newFakeGroupRepo()

			err := LoadConfig(modelRepo, rateLimitRepo, groupRepo, configPath, defaultsDir)
			if err == nil {
				t.Fatal("expected error")
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error = %q, want substring %q", err.Error(), tt.wantErr)
			}
			if rateLimitRepo.clears != 0 || groupRepo.clears != 0 || modelRepo.upserted != 0 || modelRepo.pruned {
				t.Fatalf("storage was mutated on validation failure: rateClears=%d groupClears=%d upserts=%d pruned=%v",
					rateLimitRepo.clears, groupRepo.clears, modelRepo.upserted, modelRepo.pruned)
			}
		})
	}
}

func TestLoadConfigWithEmptyConfigPrunesModels(t *testing.T) {
	configPath, defaultsDir := setupConfig(t, "models: []\n", "", "")
	modelRepo := newFakeModelRepo()
	modelRepo.byKey["gemini/old"] = &models.Model{ID: 1, Name: "old", Provider: "gemini", Instance: 1}
	rateLimitRepo := &fakeRateLimitRepo{}
	groupRepo := newFakeGroupRepo()

	if err := LoadConfig(modelRepo, rateLimitRepo, groupRepo, configPath, defaultsDir); err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if len(modelRepo.byKey) != 0 {
		t.Fatalf("models = %+v, want empty", modelRepo.byKey)
	}
	if len(rateLimitRepo.values) != 0 || len(groupRepo.groups) != 0 {
		t.Fatalf("expected empty rate limits and groups")
	}
}
