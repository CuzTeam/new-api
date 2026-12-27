package service

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestParseUsageCostValue(t *testing.T) {
	cases := []struct {
		name string
		in   any
		want float64
		ok   bool
	}{
		{"float", float64(0.0123), 0.0123, true},
		{"zero", float64(0), 0, true},
		{"string", "0.5", 0.5, true},
		{"jsonNumber", json.Number("0.25"), 0.25, true},
		{"nil", nil, 0, false},
		{"emptyString", "  ", 0, false},
		{"negative", float64(-1), 0, false},
		{"nan", math.NaN(), 0, false},
		{"other", true, 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := parseUsageCostValue(tc.in)
			assert.Equal(t, tc.ok, ok)
			assert.InDelta(t, tc.want, got, 1e-12)
		})
	}
}

func TestResolveUsageCostQuotaReportedCost(t *testing.T) {
	oldQuotaPerUnit := common.QuotaPerUnit
	common.QuotaPerUnit = 500_000
	t.Cleanup(func() { common.QuotaPerUnit = oldQuotaPerUnit })

	usage := &dto.Usage{PromptTokens: 100, CompletionTokens: 50, TotalTokens: 150, Cost: 0.0123}
	quota, cost, source, ok := ResolveUsageCostQuota("anthropic/model-x", 1.5, usage)
	require.True(t, ok)
	assert.Equal(t, UsageCostSourceReported, source)
	assert.InDelta(t, 0.0123, cost, 1e-12)
	assert.Equal(t, 9225, quota) // 0.0123 * 500000 * 1.5

	// A reported zero is an authoritative free response (no reference fallback).
	usage.Cost = 0.0
	quota, cost, source, ok = ResolveUsageCostQuota("anthropic/model-x", 1, usage)
	require.True(t, ok)
	assert.Equal(t, UsageCostSourceReported, source)
	assert.Equal(t, 0, quota)
	assert.Equal(t, 0.0, cost)
}

func TestResolveUsageCostQuotaFallbackToReferencePrice(t *testing.T) {
	oldDB := model.DB
	oldQuotaPerUnit := common.QuotaPerUnit
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&model.ModelReferencePrice{}))
	model.DB = db
	common.QuotaPerUnit = 500_000
	model.InvalidateModelReferencePriceCache()
	t.Cleanup(func() {
		model.DB = oldDB
		common.QuotaPerUnit = oldQuotaPerUnit
		model.InvalidateModelReferencePriceCache()
		_ = sqlDB.Close()
	})

	require.NoError(t, model.ReplaceModelReferencePrices("openrouter", []*model.ModelReferencePrice{{
		ModelName:      "openrouter/model-a",
		InputPer1M:     2,
		OutputPer1M:    10,
		CacheReadPer1M: 0.5,
	}}))

	// No usage.cost -> estimate: uncached 0.5M * $2/1M + cached 0.5M * $0.5/1M + 0.1M * $10/1M
	usage := &dto.Usage{
		PromptTokens:        1_000_000,
		CompletionTokens:    100_000,
		TotalTokens:         1_100_000,
		PromptTokensDetails: dto.InputTokenDetails{CachedTokens: 500_000},
	}
	quota, cost, source, ok := ResolveUsageCostQuota("openrouter/model-a", 1, usage)
	require.True(t, ok)
	assert.Equal(t, UsageCostSourceReference, source)
	assert.InDelta(t, 1.0+0.25+1.0, cost, 1e-9)
	assert.Equal(t, 1_125_000, quota)

	// No cost and no reference row -> not resolvable.
	_, _, _, ok = ResolveUsageCostQuota("openrouter/missing", 1, usage)
	assert.False(t, ok)
}
