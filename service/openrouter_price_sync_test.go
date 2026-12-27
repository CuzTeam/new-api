package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBuildOpenRouterReferencePriceUsesEndpointMedian(t *testing.T) {
	up1, up2 := 100.0, 50.0
	m := openRouterModel{ID: "test/model-a", ContextLength: 128000}
	m.TopProvider.MaxCompletionTokens = 8192
	endpoints := []openRouterEndpoint{
		{ProviderName: "A", Pricing: openRouterPricing{Prompt: "0.000001", Completion: "0.00001"}, UptimeLast30M: &up1},
		{ProviderName: "B", Pricing: openRouterPricing{Prompt: "0.000003", Completion: "0.00003"}},
		{ProviderName: "C", Pricing: openRouterPricing{Prompt: "0.000002", Completion: "0.00002"}, UptimeLast30M: &up2},
	}

	row := buildOpenRouterReferencePrice(m, endpoints, 1234)
	assert.Equal(t, "test/model-a", row.ModelName)
	assert.Equal(t, "openrouter", row.Source)
	assert.Equal(t, 3, row.ProviderCount)
	assert.InDelta(t, 2.0, row.InputPer1M, 1e-9)   // median of 1, 2, 3 USD/1M
	assert.InDelta(t, 20.0, row.OutputPer1M, 1e-9) // median of 10, 20, 30 USD/1M
	assert.InDelta(t, 75.0, row.UptimeLast30M, 1e-9)
	assert.Equal(t, 128000, row.ContextLength)
	assert.Equal(t, 8192, row.MaxCompletionTokens)
	assert.Equal(t, int64(1234), row.UpdatedAt)

	// Even endpoint count: median averages the two middle values.
	row = buildOpenRouterReferencePrice(m, endpoints[:2], 1)
	assert.InDelta(t, 2.0, row.InputPer1M, 1e-9) // (1 + 3) / 2
}

func TestBuildOpenRouterReferencePriceFallsBackToModelPricing(t *testing.T) {
	m := openRouterModel{ID: "test/model-b", ContextLength: 32000}
	m.Pricing = openRouterPricing{
		Prompt:       "0.000002",
		Completion:   "0.000008",
		CacheRead:    "0.0000005",
		CacheWrite:   "0.0000025",
		WebSearch:    "0.01",
	}
	row := buildOpenRouterReferencePrice(m, nil, 99)
	assert.Equal(t, 1, row.ProviderCount)
	assert.InDelta(t, 2.0, row.InputPer1M, 1e-9)
	assert.InDelta(t, 8.0, row.OutputPer1M, 1e-9)
	assert.InDelta(t, 0.5, row.CacheReadPer1M, 1e-9)
	assert.InDelta(t, 2.5, row.CacheWritePer1M, 1e-9)
	assert.InDelta(t, 0.01, row.WebSearchPrice, 1e-9)
}
