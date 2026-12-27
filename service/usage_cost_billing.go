package service

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/shopspring/decimal"
)

// Sources reported on the consume log for usage_cost billing.
const (
	UsageCostSourceReported  = "usage.cost"
	UsageCostSourceReference = "reference_price_estimate"
)

// parseUsageCostValue normalizes the upstream `usage.cost` value to USD.
// OpenRouter sends a JSON number, but some relays serialize it as a string.
func parseUsageCostValue(value any) (float64, bool) {
	if value == nil {
		return 0, false
	}
	var f float64
	switch v := value.(type) {
	case float64:
		f = v
	case float32:
		f = float64(v)
	case int:
		f = float64(v)
	case int64:
		f = float64(v)
	case json.Number:
		parsed, err := v.Float64()
		if err != nil {
			return 0, false
		}
		f = parsed
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return 0, false
		}
		parsed, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return 0, false
		}
		f = parsed
	default:
		return 0, false
	}
	if math.IsNaN(f) || math.IsInf(f, 0) || f < 0 {
		return 0, false
	}
	return f, true
}

// ReportedUsageCostUSD returns the upstream-reported cost (`usage.cost`) in USD.
// ok is true when the upstream reported a usable cost (including a reported 0).
func ReportedUsageCostUSD(usage *dto.Usage) (float64, bool) {
	if usage == nil {
		return 0, false
	}
	return parseUsageCostValue(usage.Cost)
}

// EstimateUsageCostFromReference estimates the USD cost from the synced
// reference price (OpenRouter endpoint median) and the token usage. Used when
// the upstream response carries no usage.cost.
func EstimateUsageCostFromReference(modelName string, usage *dto.Usage) (float64, bool) {
	if usage == nil {
		return 0, false
	}
	ref, ok := model.GetModelReferencePrice(modelName)
	if !ok || ref == nil {
		return 0, false
	}
	inputPrice := ref.InputPer1M / 1_000_000
	outputPrice := ref.OutputPer1M / 1_000_000
	cacheReadPrice := ref.CacheReadPer1M / 1_000_000
	if cacheReadPrice <= 0 {
		cacheReadPrice = inputPrice
	}

	promptTokens := usage.PromptTokens
	if promptTokens == 0 && usage.InputTokens > 0 {
		promptTokens = usage.InputTokens
	}
	completionTokens := usage.CompletionTokens
	if completionTokens == 0 && usage.OutputTokens > 0 {
		completionTokens = usage.OutputTokens
	}
	cachedTokens := usage.PromptTokensDetails.CachedTokens
	if cachedTokens < 0 {
		cachedTokens = 0
	}
	if cachedTokens > promptTokens {
		cachedTokens = promptTokens
	}
	if inputPrice == 0 && outputPrice == 0 {
		return 0, false
	}
	uncached := promptTokens - cachedTokens
	cost := float64(uncached)*inputPrice + float64(cachedTokens)*cacheReadPrice + float64(completionTokens)*outputPrice
	if cost < 0 || math.IsNaN(cost) || math.IsInf(cost, 0) {
		return 0, false
	}
	return cost, true
}

// UsageCostQuota converts a billed USD cost to quota applying the group ratio.
func UsageCostQuota(costUSD, groupRatio float64) int {
	if costUSD <= 0 || math.IsNaN(costUSD) || math.IsInf(costUSD, 0) {
		return 0
	}
	if groupRatio < 0 || math.IsNaN(groupRatio) || math.IsInf(groupRatio, 0) {
		groupRatio = 1
	}
	value := decimal.NewFromFloat(costUSD).
		Mul(decimal.NewFromFloat(common.QuotaPerUnit)).
		Mul(decimal.NewFromFloat(groupRatio))
	quota, _ := common.QuotaFromDecimalChecked(value)
	return quota
}

// ResolveUsageCostQuota resolves the final quota for a usage_cost model:
// upstream-reported usage.cost first, synced reference price estimate second.
func ResolveUsageCostQuota(modelName string, groupRatio float64, usage *dto.Usage) (quota int, costUSD float64, source string, ok bool) {
	if cost, reported := ReportedUsageCostUSD(usage); reported {
		return UsageCostQuota(cost, groupRatio), cost, UsageCostSourceReported, true
	}
	if cost, estimated := EstimateUsageCostFromReference(modelName, usage); estimated {
		return UsageCostQuota(cost, groupRatio), cost, UsageCostSourceReference, true
	}
	return 0, 0, "", false
}
