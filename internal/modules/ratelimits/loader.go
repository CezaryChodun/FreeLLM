package ratelimits

import (
	"fmt"
	"os"
	"strings"

	"github.com/cezarychodun/freellms/internal/modules/models"
	"gopkg.in/yaml.v3"
)

type modelEntry struct {
	Model string `yaml:"model"`
}

type modelGroupEntry struct {
	Name   string   `yaml:"name"`
	Models []string `yaml:"models"`
}

type modelsConfig struct {
	Models      []modelEntry      `yaml:"models"`
	ModelGroups []modelGroupEntry `yaml:"model_groups"`
}

type defaultEntry struct {
	Name string `yaml:"name"`
	TPM  int    `yaml:"TPM"`
	RPM  int    `yaml:"RPM"`
	RPD  int    `yaml:"RPD"`
}

type modelRepository interface {
	Upsert(m *models.Model) (int, error)
	DeleteExcept(keepIDs []int) error
}

type rateLimitRepository interface {
	Clear() error
	Create(rl *RateLimit) error
}

type modelGroupRepository interface {
	Clear() error
	Create(name string) (int, error)
	AddMember(groupID, modelID int) error
}

type resolvedModel struct {
	provider string
	name     string
	defaults defaultEntry
}

type resolvedGroup struct {
	name   string
	models []string
}

func LoadConfig(modelRepo modelRepository, rateLimitRepo rateLimitRepository, modelGroupRepo modelGroupRepository, configPath, defaultsDir string) error {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return fmt.Errorf("reading config: %w", err)
	}

	var cfg modelsConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return fmt.Errorf("parsing config: %w", err)
	}

	resolvedModels, err := resolveModels(cfg.Models, defaultsDir)
	if err != nil {
		return err
	}
	resolvedGroups, err := resolveGroups(cfg.ModelGroups, resolvedModels)
	if err != nil {
		return err
	}

	if err := modelGroupRepo.Clear(); err != nil {
		return fmt.Errorf("clearing model_groups: %w", err)
	}
	if err := rateLimitRepo.Clear(); err != nil {
		return fmt.Errorf("clearing rate_limits: %w", err)
	}

	modelIDs := make(map[string]int, len(resolvedModels))
	keepIDs := make([]int, 0, len(resolvedModels))
	for _, rm := range resolvedModels {
		model := &models.Model{Name: rm.name, Provider: rm.provider, Instance: 1}
		id, err := modelRepo.Upsert(model)
		if err != nil {
			return fmt.Errorf("upserting model %s/%s: %w", rm.provider, rm.name, err)
		}
		modelIDs[rm.provider+"/"+rm.name] = id
		keepIDs = append(keepIDs, id)

		rl := &RateLimit{
			ModelName:            rm.name,
			ModelProvider:        rm.provider,
			InputTokensPerMinute: rm.defaults.TPM,
			RequestsPerMinute:    rm.defaults.RPM,
			RequestsPerDay:       rm.defaults.RPD,
		}
		if err := rateLimitRepo.Create(rl); err != nil {
			return fmt.Errorf("inserting rate limit for %s/%s: %w", rm.provider, rm.name, err)
		}
	}

	if err := modelRepo.DeleteExcept(keepIDs); err != nil {
		return fmt.Errorf("removing stale models: %w", err)
	}

	for _, group := range resolvedGroups {
		groupID, err := modelGroupRepo.Create(group.name)
		if err != nil {
			return fmt.Errorf("creating model group %s: %w", group.name, err)
		}

		for _, modelRef := range group.models {
			modelID, ok := modelIDs[modelRef]
			if !ok {
				return fmt.Errorf("model group %s references unknown model %s", group.name, modelRef)
			}
			if err := modelGroupRepo.AddMember(groupID, modelID); err != nil {
				return fmt.Errorf("adding model %s to group %s: %w", modelRef, group.name, err)
			}
		}
	}

	return nil
}

func resolveModels(entries []modelEntry, defaultsDir string) ([]resolvedModel, error) {
	defaultsCache := make(map[string]map[string]defaultEntry)
	seen := make(map[string]bool, len(entries))
	resolved := make([]resolvedModel, 0, len(entries))

	for _, entry := range entries {
		provider, name, ok := splitModelRef(entry.Model)
		if !ok {
			return nil, fmt.Errorf("invalid model entry %q: expected provider/model", entry.Model)
		}

		ref := provider + "/" + name
		if seen[ref] {
			return nil, fmt.Errorf("duplicate model entry %q", ref)
		}
		seen[ref] = true

		defaultsMap, ok := defaultsCache[provider]
		if !ok {
			defaults, err := loadDefaults(defaultsDir, provider)
			if err != nil {
				return nil, fmt.Errorf("loading defaults for %s: %w", provider, err)
			}
			defaultsMap = make(map[string]defaultEntry, len(defaults))
			for _, d := range defaults {
				defaultsMap[d.Name] = d
			}
			defaultsCache[provider] = defaultsMap
		}

		d, ok := defaultsMap[name]
		if !ok {
			return nil, fmt.Errorf("model %q has no rate limit defaults in %s/%s.yml", ref, defaultsDir, provider)
		}

		resolved = append(resolved, resolvedModel{
			provider: provider,
			name:     name,
			defaults: d,
		})
	}

	return resolved, nil
}

func resolveGroups(entries []modelGroupEntry, resolvedModels []resolvedModel) ([]resolvedGroup, error) {
	knownModels := make(map[string]bool, len(resolvedModels))
	for _, m := range resolvedModels {
		knownModels[m.provider+"/"+m.name] = true
	}

	seenGroups := make(map[string]bool, len(entries))
	resolved := make([]resolvedGroup, 0, len(entries))

	for _, entry := range entries {
		name := strings.TrimSpace(entry.Name)
		if name == "" {
			return nil, fmt.Errorf("model group name cannot be empty")
		}
		if seenGroups[name] {
			return nil, fmt.Errorf("duplicate model group %q", name)
		}
		seenGroups[name] = true

		members := make([]string, 0, len(entry.Models))
		for _, ref := range entry.Models {
			provider, modelName, ok := splitModelRef(ref)
			if !ok {
				return nil, fmt.Errorf("model group %q has invalid model reference %q: expected provider/model", name, ref)
			}
			canonicalRef := provider + "/" + modelName
			if !knownModels[canonicalRef] {
				return nil, fmt.Errorf("model group %q references model %q that is not listed in models", name, canonicalRef)
			}
			members = append(members, canonicalRef)
		}

		resolved = append(resolved, resolvedGroup{name: name, models: members})
	}

	return resolved, nil
}

func splitModelRef(ref string) (string, string, bool) {
	parts := strings.SplitN(strings.TrimSpace(ref), "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", false
	}
	return parts[0], parts[1], true
}

func loadDefaults(dir, provider string) ([]defaultEntry, error) {
	data, err := os.ReadFile(fmt.Sprintf("%s/%s.yml", dir, provider))
	if err != nil {
		return nil, err
	}

	var entries []defaultEntry
	if err := yaml.Unmarshal(data, &entries); err != nil {
		return nil, err
	}
	return entries, nil
}
