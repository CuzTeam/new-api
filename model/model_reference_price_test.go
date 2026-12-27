package model

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestReplaceModelReferencePrices(t *testing.T) {
	previousDB := DB
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&ModelReferencePrice{}))
	DB = db
	InvalidateModelReferencePriceCache()
	t.Cleanup(func() {
		DB = previousDB
		InvalidateModelReferencePriceCache()
		_ = sqlDB.Close()
	})

	require.NoError(t, ReplaceModelReferencePrices("openrouter", []*ModelReferencePrice{
		{ModelName: "anthropic/claude-a", InputPer1M: 3, OutputPer1M: 15, ProviderCount: 2, UpdatedAt: 10},
		{ModelName: "openai/gpt-b", InputPer1M: 1, OutputPer1M: 4, ProviderCount: 1, UpdatedAt: 10},
	}))
	row, ok := GetModelReferencePrice("anthropic/claude-a")
	require.True(t, ok)
	assert.InDelta(t, 3.0, row.InputPer1M, 1e-9)
	assert.Equal(t, "openrouter", row.Source)

	// Upsert existing + delete stale, while another source stays untouched.
	require.NoError(t, ReplaceModelReferencePrices("other", []*ModelReferencePrice{{ModelName: "other/model"}}))
	require.NoError(t, ReplaceModelReferencePrices("openrouter", []*ModelReferencePrice{
		{ModelName: "anthropic/claude-a", InputPer1M: 4, OutputPer1M: 20, ProviderCount: 3, UpdatedAt: 20},
	}))
	row, ok = GetModelReferencePrice("anthropic/claude-a")
	require.True(t, ok)
	assert.InDelta(t, 4.0, row.InputPer1M, 1e-9)
	assert.Equal(t, 3, row.ProviderCount)
	_, ok = GetModelReferencePrice("openai/gpt-b")
	assert.False(t, ok)
	_, ok = GetModelReferencePrice("other/model")
	assert.True(t, ok)
}

func TestValidateModelPricingAllowsUsageCostMode(t *testing.T) {
	err := ValidateModelPricing("test/usage-cost-model", PricingValues{
		"billing_setting.billing_mode": "usage_cost",
	})
	require.NoError(t, err)

	err = ValidateModelPricing("test/usage-cost-model", PricingValues{
		"billing_setting.billing_mode": "something_else",
	})
	require.Error(t, err)
}
