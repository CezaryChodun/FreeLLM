package proxy

import (
	"errors"
	"testing"
	"time"

	"github.com/cezarychodun/freellms/internal/modules/models"
	"github.com/cezarychodun/freellms/internal/modules/ratelimits"
	"github.com/cezarychodun/freellms/internal/modules/usage"
)

type fakeModelLister struct {
	models []models.Model
	err    error
}

func (f *fakeModelLister) List() ([]models.Model, error) {
	return f.models, f.err
}

type fakeRateLimitFinder struct {
	limits map[string]*ratelimits.RateLimit
	err    error
}

func (f *fakeRateLimitFinder) FindByModel(name, provider string) (*ratelimits.RateLimit, error) {
	if f.err != nil {
		return nil, f.err
	}
	limit, ok := f.limits[provider+"/"+name]
	if !ok {
		return nil, ratelimits.ErrRateLimitNotFound
	}
	return limit, nil
}

type fakeUsageFinder struct {
	resources map[int]*usage.ModelResources
	err       error
}

func (f *fakeUsageFinder) FindByModelID(modelID int) (*usage.ModelResources, error) {
	if f.err != nil {
		return nil, f.err
	}
	resources, ok := f.resources[modelID]
	if !ok {
		return nil, usage.ErrModelResourcesNotFound
	}
	copied := *resources
	return &copied, nil
}

type fakeModelGroupFinder struct {
	groups map[string][]models.Model
	err    error
}

func (f *fakeModelGroupFinder) GroupExists(name string) (bool, error) {
	if f.err != nil {
		return false, f.err
	}
	_, ok := f.groups[name]
	return ok, nil
}

func (f *fakeModelGroupFinder) FindModelsByGroupName(name string) ([]models.Model, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.groups[name], nil
}

func testSelector(now time.Time, modelList []models.Model, limits map[string]*ratelimits.RateLimit, resources map[int]*usage.ModelResources, groups map[string][]models.Model) *ModelSelector {
	selector := NewModelSelector(
		&fakeModelLister{models: modelList},
		&fakeRateLimitFinder{limits: limits},
		&fakeUsageFinder{resources: resources},
		&fakeModelGroupFinder{groups: groups},
	)
	selector.now = func() time.Time { return now }
	return selector
}

func TestSelectPicksModelFurthestFromLimit(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	modelA := models.Model{ID: 1, Name: "model-a", Provider: "p"}
	modelB := models.Model{ID: 2, Name: "model-b", Provider: "p"}

	selector := testSelector(now,
		[]models.Model{modelA, modelB},
		map[string]*ratelimits.RateLimit{
			"p/model-a": {ModelName: "model-a", ModelProvider: "p", InputTokensPerMinute: 1000, RequestsPerMinute: 10, RequestsPerDay: 100},
			"p/model-b": {ModelName: "model-b", ModelProvider: "p", InputTokensPerMinute: 1000, RequestsPerMinute: 10, RequestsPerDay: 100},
		},
		map[int]*usage.ModelResources{
			1: {ModelID: 1, RequestsPerMinute: 5, RequestsPerDay: 10, LastUsed: now},
			2: {ModelID: 2, RequestsPerMinute: 2, RequestsPerDay: 10, LastUsed: now},
		},
		nil,
	)

	selected, err := selector.Select("")
	if err != nil {
		t.Fatalf("Select: %v", err)
	}
	if selected.ID != 2 {
		t.Fatalf("selected model ID = %d, want 2", selected.ID)
	}
}

func TestSelectUsesMostConstrainedMetric(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	modelA := models.Model{ID: 1, Name: "model-a", Provider: "p"}
	modelB := models.Model{ID: 2, Name: "model-b", Provider: "p"}

	selector := testSelector(now,
		[]models.Model{modelA, modelB},
		map[string]*ratelimits.RateLimit{
			"p/model-a": {ModelName: "model-a", ModelProvider: "p", InputTokensPerMinute: 100, RequestsPerMinute: 10, RequestsPerDay: 100},
			"p/model-b": {ModelName: "model-b", ModelProvider: "p", InputTokensPerMinute: 100, RequestsPerMinute: 10, RequestsPerDay: 100},
		},
		map[int]*usage.ModelResources{
			// A: max(90%, 10%) = 90%
			1: {ModelID: 1, InputTokensPerMinute: 90, RequestsPerMinute: 1, LastUsed: now},
			// B: max(20%, 60%) = 60%
			2: {ModelID: 2, InputTokensPerMinute: 20, RequestsPerMinute: 6, LastUsed: now},
		},
		nil,
	)

	selected, err := selector.Select("")
	if err != nil {
		t.Fatalf("Select: %v", err)
	}
	if selected.ID != 2 {
		t.Fatalf("selected model ID = %d, want 2", selected.ID)
	}
}

func TestSelectExcludesBlacklistedModels(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	modelA := models.Model{ID: 1, Name: "model-a", Provider: "p"}
	modelB := models.Model{ID: 2, Name: "model-b", Provider: "p"}

	selector := testSelector(now,
		[]models.Model{modelA, modelB},
		map[string]*ratelimits.RateLimit{
			"p/model-a": {ModelName: "model-a", ModelProvider: "p", RequestsPerMinute: 10},
			"p/model-b": {ModelName: "model-b", ModelProvider: "p", RequestsPerMinute: 10},
		},
		nil,
		nil,
	)

	selected, err := selector.SelectExcluding("", []int{1})
	if err != nil {
		t.Fatalf("SelectExcluding: %v", err)
	}
	if selected.ID != 2 {
		t.Fatalf("selected model ID = %d, want 2", selected.ID)
	}

	if _, err := selector.SelectExcluding("", []int{1, 2}); !errors.Is(err, ErrNoAvailableModel) {
		t.Fatalf("error = %v, want ErrNoAvailableModel", err)
	}
}

func TestSelectSkipsModelWithoutRateLimit(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	modelA := models.Model{ID: 1, Name: "model-a", Provider: "p"}
	modelB := models.Model{ID: 2, Name: "model-b", Provider: "p"}

	selector := testSelector(now,
		[]models.Model{modelA, modelB},
		map[string]*ratelimits.RateLimit{
			"p/model-b": {ModelName: "model-b", ModelProvider: "p", RequestsPerMinute: 10},
		},
		nil,
		nil,
	)

	selected, err := selector.Select("")
	if err != nil {
		t.Fatalf("Select: %v", err)
	}
	if selected.ID != 2 {
		t.Fatalf("selected model ID = %d, want 2", selected.ID)
	}
}

func TestSelectResetsExpiredMinuteCounters(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 5, 0, 0, time.UTC)
	modelA := models.Model{ID: 1, Name: "model-a", Provider: "p"}
	modelB := models.Model{ID: 2, Name: "model-b", Provider: "p"}

	selector := testSelector(now,
		[]models.Model{modelA, modelB},
		map[string]*ratelimits.RateLimit{
			"p/model-a": {ModelName: "model-a", ModelProvider: "p", RequestsPerMinute: 5, RequestsPerDay: 20},
			"p/model-b": {ModelName: "model-b", ModelProvider: "p", RequestsPerMinute: 5, RequestsPerDay: 20},
		},
		map[int]*usage.ModelResources{
			// A hit its RPM limit in a previous minute and should be eligible again.
			1: {ModelID: 1, RequestsPerMinute: 5, RequestsPerDay: 10, LastUsed: now.Add(-2 * time.Minute)},
			2: {ModelID: 2, RequestsPerMinute: 4, RequestsPerDay: 10, LastUsed: now.Add(-10 * time.Second)},
		},
		nil,
	)

	selected, err := selector.Select("")
	if err != nil {
		t.Fatalf("Select: %v", err)
	}
	if selected.ID != 1 {
		t.Fatalf("selected model ID = %d, want 1 (expired RPM should reset)", selected.ID)
	}
}

func TestSelectResetsExpiredDayCounters(t *testing.T) {
	now := time.Date(2026, 12, 28, 0, 5, 0, 0, time.UTC)
	modelA := models.Model{ID: 1, Name: "model-a", Provider: "p"}
	modelB := models.Model{ID: 2, Name: "model-b", Provider: "p"}

	selector := testSelector(now,
		[]models.Model{modelA, modelB},
		map[string]*ratelimits.RateLimit{
			"p/model-a": {ModelName: "model-a", ModelProvider: "p", RequestsPerMinute: 50, RequestsPerDay: 20},
			"p/model-b": {ModelName: "model-b", ModelProvider: "p", RequestsPerMinute: 50, RequestsPerDay: 20},
		},
		map[int]*usage.ModelResources{
			1: {ModelID: 1, RequestsPerMinute: 1, RequestsPerDay: 20, LastUsed: now.Add(-time.Hour)},
			2: {ModelID: 2, RequestsPerMinute: 1, RequestsPerDay: 19, LastUsed: now.Add(-10 * time.Second)},
		},
		nil,
	)

	selected, err := selector.Select("")
	if err != nil {
		t.Fatalf("Select: %v", err)
	}
	if selected.ID != 1 {
		t.Fatalf("selected model ID = %d, want 1 (expired RPD should reset)", selected.ID)
	}
}

func TestSelectDropsExhaustedModels(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	modelA := models.Model{ID: 1, Name: "model-a", Provider: "p"}
	modelB := models.Model{ID: 2, Name: "model-b", Provider: "p"}

	selector := testSelector(now,
		[]models.Model{modelA, modelB},
		map[string]*ratelimits.RateLimit{
			"p/model-a": {ModelName: "model-a", ModelProvider: "p", InputTokensPerMinute: 100, RequestsPerMinute: 5, RequestsPerDay: 20},
			"p/model-b": {ModelName: "model-b", ModelProvider: "p", InputTokensPerMinute: 100, RequestsPerMinute: 5, RequestsPerDay: 20},
		},
		map[int]*usage.ModelResources{
			1: {ModelID: 1, RequestsPerMinute: 5, LastUsed: now},
			2: {ModelID: 2, InputTokensPerMinute: 100, LastUsed: now},
		},
		nil,
	)

	if _, err := selector.Select(""); !errors.Is(err, ErrNoAvailableModel) {
		t.Fatalf("error = %v, want ErrNoAvailableModel", err)
	}
}

func TestSelectGroupBehavior(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	modelA := models.Model{ID: 1, Name: "model-a", Provider: "p"}
	modelB := models.Model{ID: 2, Name: "model-b", Provider: "p"}
	limits := map[string]*ratelimits.RateLimit{
		"p/model-a": {ModelName: "model-a", ModelProvider: "p", RequestsPerMinute: 10},
		"p/model-b": {ModelName: "model-b", ModelProvider: "p", RequestsPerMinute: 10},
	}
	groups := map[string][]models.Model{
		"only-b": {modelB},
		"empty":  {},
		"stale":  {},
	}

	selector := testSelector(now, []models.Model{modelA, modelB}, limits, nil, groups)

	t.Run("existing group restricts candidates", func(t *testing.T) {
		selected, err := selector.Select("only-b")
		if err != nil {
			t.Fatalf("Select: %v", err)
		}
		if selected.ID != 2 {
			t.Fatalf("selected model ID = %d, want 2", selected.ID)
		}
	})

	t.Run("unknown group falls back to all models", func(t *testing.T) {
		selected, err := selector.Select("unknown")
		if err != nil {
			t.Fatalf("Select: %v", err)
		}
		if selected.ID != 1 {
			t.Fatalf("selected model ID = %d, want 1", selected.ID)
		}
	})

	t.Run("existing empty group has no available models", func(t *testing.T) {
		if _, err := selector.Select("empty"); !errors.Is(err, ErrNoAvailableModel) {
			t.Fatalf("error = %v, want ErrNoAvailableModel", err)
		}
	})
}

func TestSelectPropagatesRepositoryErrors(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	modelA := models.Model{ID: 1, Name: "model-a", Provider: "p"}

	t.Run("model list error", func(t *testing.T) {
		selector := NewModelSelector(
			&fakeModelLister{err: errors.New("boom")},
			&fakeRateLimitFinder{},
			&fakeUsageFinder{},
			&fakeModelGroupFinder{},
		)
		if _, err := selector.Select(""); err == nil {
			t.Fatal("expected error")
		}
	})

	t.Run("rate limit error", func(t *testing.T) {
		selector := NewModelSelector(
			&fakeModelLister{models: []models.Model{modelA}},
			&fakeRateLimitFinder{err: errors.New("boom")},
			&fakeUsageFinder{},
			&fakeModelGroupFinder{},
		)
		selector.now = func() time.Time { return now }
		if _, err := selector.Select(""); err == nil {
			t.Fatal("expected error")
		}
	})

	t.Run("usage error", func(t *testing.T) {
		selector := NewModelSelector(
			&fakeModelLister{models: []models.Model{modelA}},
			&fakeRateLimitFinder{limits: map[string]*ratelimits.RateLimit{
				"p/model-a": {ModelName: "model-a", ModelProvider: "p", RequestsPerMinute: 10},
			}},
			&fakeUsageFinder{err: errors.New("boom")},
			&fakeModelGroupFinder{},
		)
		selector.now = func() time.Time { return now }
		if _, err := selector.Select(""); err == nil {
			t.Fatal("expected error")
		}
	})

	t.Run("group lookup error", func(t *testing.T) {
		selector := NewModelSelector(
			&fakeModelLister{models: []models.Model{modelA}},
			&fakeRateLimitFinder{},
			&fakeUsageFinder{},
			&fakeModelGroupFinder{err: errors.New("boom")},
		)
		if _, err := selector.Select("group"); err == nil {
			t.Fatal("expected error")
		}
	})
}
