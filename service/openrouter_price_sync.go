package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/bytedance/gopkg/util/gopool"
)

const (
	openRouterReferencePriceSource  = "openrouter"
	openRouterPriceSyncInterval     = 30 * time.Minute
	openRouterPriceSyncFetchTimeout = 30 * time.Second
	openRouterPriceSyncWorkers      = 6
	openRouterModelsURL             = "https://openrouter.ai/api/v1/models"
	openRouterModelEndpointsURL     = "https://openrouter.ai/api/v1/models/%s/endpoints"
)

var (
	openRouterPriceSyncOnce    sync.Once
	openRouterPriceSyncRunning atomic.Bool
	openRouterPriceHTTPClient  = &http.Client{Timeout: openRouterPriceSyncFetchTimeout}
)

type openRouterPricing struct {
	Prompt       string `json:"prompt"`
	Completion   string `json:"completion"`
	CacheRead    string `json:"input_cache_read"`
	CacheWrite   string `json:"input_cache_write"`
	CacheWrite1h string `json:"input_cache_write_1h"`
	WebSearch    string `json:"web_search"`
}

type openRouterModel struct {
	ID            string            `json:"id"`
	ContextLength int               `json:"context_length"`
	Pricing       openRouterPricing `json:"pricing"`
	TopProvider   struct {
		ContextLength       int `json:"context_length"`
		MaxCompletionTokens int `json:"max_completion_tokens"`
	} `json:"top_provider"`
}

type openRouterEndpoint struct {
	ProviderName        string            `json:"provider_name"`
	Tag                 string            `json:"tag"`
	ContextLength       int               `json:"context_length"`
	MaxCompletionTokens int               `json:"max_completion_tokens"`
	Pricing             openRouterPricing `json:"pricing"`
	UptimeLast30M       *float64          `json:"uptime_last_30m"`
	Quantization        string            `json:"quantization"`
}

// StartOpenRouterPriceSyncTask syncs the OpenRouter model reference prices into
// model_reference_prices every 30 minutes. The reference prices drive the
// pricing API display and the pre-consume estimate for usage_cost models.
func StartOpenRouterPriceSyncTask() {
	openRouterPriceSyncOnce.Do(func() {
		if !common.IsMasterNode {
			return
		}
		gopool.Go(func() {
			logger.LogInfo(context.Background(), common.LogText("openrouter reference price sync task started: tick=%s", openRouterPriceSyncInterval))
			ticker := time.NewTicker(openRouterPriceSyncInterval)
			defer ticker.Stop()
			runOpenRouterPriceSyncOnce()
			for range ticker.C {
				runOpenRouterPriceSyncOnce()
			}
		})
	})
}

func runOpenRouterPriceSyncOnce() {
	if !openRouterPriceSyncRunning.CompareAndSwap(false, true) {
		return
	}
	defer openRouterPriceSyncRunning.Store(false)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	rows, err := SyncOpenRouterReferencePrices(ctx)
	if err != nil {
		logger.LogError(context.Background(), common.LogText("openrouter reference price sync failed: %v", err))
		return
	}
	logger.LogInfo(context.Background(), common.LogText("openrouter reference price sync finished: models=%d", len(rows)))
}

// SyncOpenRouterReferencePrices fetches the OpenRouter model catalog and each
// model's provider endpoints, computes the median endpoint price per field and
// replaces the openrouter rows in model_reference_prices.
func SyncOpenRouterReferencePrices(ctx context.Context) ([]*model.ModelReferencePrice, error) {
	models, err := fetchOpenRouterModels(ctx)
	if err != nil {
		return nil, err
	}
	type result struct {
		row *model.ModelReferencePrice
		err error
	}
	results := make([]result, len(models))
	sem := make(chan struct{}, openRouterPriceSyncWorkers)
	var wg sync.WaitGroup
	for i := range models {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			m := models[idx]
			endpoints, err := fetchOpenRouterModelEndpoints(ctx, m.ID)
			if err != nil {
				results[idx] = result{err: err}
				return
			}
			results[idx] = result{row: buildOpenRouterReferencePrice(m, endpoints, time.Now().Unix())}
		}(i)
	}
	wg.Wait()

	rows := make([]*model.ModelReferencePrice, 0, len(models))
	failed := 0
	for i, r := range results {
		if r.err != nil {
			failed++
			continue
		}
		if r.row != nil {
			rows = append(rows, r.row)
		} else if r.err == nil && models[i].ID != "" {
			// endpoints unavailable result keeps the model-level pricing
		}
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("openrouter reference price sync produced no rows (models=%d, failed=%d)", len(models), failed)
	}
	if err := model.ReplaceModelReferencePrices(openRouterReferencePriceSource, rows); err != nil {
		return nil, err
	}
	return rows, nil
}

func parseOpenRouterPriceUSD(value string) (float64, bool) {
	s := strings.TrimSpace(value)
	if s == "" {
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f < 0 {
		return 0, false
	}
	return f, true
}

func medianFloat64(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	s := append([]float64(nil), values...)
	sort.Float64s(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

func medianEndpointPrice(endpoints []openRouterEndpoint, pick func(openRouterPricing) string) float64 {
	values := make([]float64, 0, len(endpoints))
	for _, ep := range endpoints {
		if f, ok := parseOpenRouterPriceUSD(pick(ep.Pricing)); ok {
			values = append(values, f)
		}
	}
	return medianFloat64(values) * 1_000_000 // USD per 1M tokens
}

// buildOpenRouterReferencePrice builds the model-level reference row whose
// prices are the median across the model's provider endpoints.
func buildOpenRouterReferencePrice(m openRouterModel, endpoints []openRouterEndpoint, now int64) *model.ModelReferencePrice {
	row := &model.ModelReferencePrice{
		ModelName:           m.ID,
		Source:              openRouterReferencePriceSource,
		ContextLength:       m.ContextLength,
		MaxCompletionTokens: m.TopProvider.MaxCompletionTokens,
		UpdatedAt:           now,
	}
	if row.ContextLength == 0 {
		row.ContextLength = m.TopProvider.ContextLength
	}
	if len(endpoints) == 0 {
		// Fall back to the model-level pricing when no endpoint data is available.
		row.ProviderCount = 1
		if f, ok := parseOpenRouterPriceUSD(m.Pricing.Prompt); ok {
			row.InputPer1M = f * 1_000_000
		}
		if f, ok := parseOpenRouterPriceUSD(m.Pricing.Completion); ok {
			row.OutputPer1M = f * 1_000_000
		}
		if f, ok := parseOpenRouterPriceUSD(m.Pricing.CacheRead); ok {
			row.CacheReadPer1M = f * 1_000_000
		}
		if f, ok := parseOpenRouterPriceUSD(m.Pricing.CacheWrite); ok {
			row.CacheWritePer1M = f * 1_000_000
		}
		if f, ok := parseOpenRouterPriceUSD(m.Pricing.CacheWrite1h); ok {
			row.CacheWrite1hPer1M = f * 1_000_000
		}
		if f, ok := parseOpenRouterPriceUSD(m.Pricing.WebSearch); ok {
			row.WebSearchPrice = f
		}
		return row
	}
	row.ProviderCount = len(endpoints)
	row.InputPer1M = medianEndpointPrice(endpoints, func(p openRouterPricing) string { return p.Prompt })
	row.OutputPer1M = medianEndpointPrice(endpoints, func(p openRouterPricing) string { return p.Completion })
	row.CacheReadPer1M = medianEndpointPrice(endpoints, func(p openRouterPricing) string { return p.CacheRead })
	row.CacheWritePer1M = medianEndpointPrice(endpoints, func(p openRouterPricing) string { return p.CacheWrite })
	row.CacheWrite1hPer1M = medianEndpointPrice(endpoints, func(p openRouterPricing) string { return p.CacheWrite1h })
	row.WebSearchPrice = medianEndpointPrice(endpoints, func(p openRouterPricing) string { return p.WebSearch }) / 1_000_000
	row.Quantization = commonEndpointQuantization(endpoints)

	var uptimes []float64
	var contexts []int
	for _, ep := range endpoints {
		if ep.UptimeLast30M != nil {
			uptimes = append(uptimes, *ep.UptimeLast30M)
		}
		if ep.ContextLength > 0 {
			contexts = append(contexts, ep.ContextLength)
		}
	}
	if len(uptimes) > 0 {
		sum := 0.0
		for _, u := range uptimes {
			sum += u
		}
		row.UptimeLast30M = sum / float64(len(uptimes))
	}
	if row.ContextLength == 0 && len(contexts) > 0 {
		sort.Ints(contexts)
		row.ContextLength = contexts[len(contexts)-1]
	}
	return row
}

// commonEndpointQuantization returns the quantization shared by all endpoints,
// or "" when the endpoints disagree or do not report one.
func commonEndpointQuantization(endpoints []openRouterEndpoint) string {
	value := ""
	for _, ep := range endpoints {
		q := strings.TrimSpace(ep.Quantization)
		if q == "" {
			continue
		}
		if value == "" {
			value = q
		} else if value != q {
			return ""
		}
	}
	return value
}

func fetchOpenRouterJSON(ctx context.Context, url string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "new-api-openrouter-price-sync")
	resp, err := openRouterPriceHTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("GET %s: status %d: %s", url, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	decoder := json.NewDecoder(io.LimitReader(resp.Body, 64<<20))
	return decoder.Decode(out)
}

func fetchOpenRouterModels(ctx context.Context) ([]openRouterModel, error) {
	var out struct {
		Data []openRouterModel `json:"data"`
	}
	if err := fetchOpenRouterJSON(ctx, openRouterModelsURL, &out); err != nil {
		return nil, err
	}
	return out.Data, nil
}

func fetchOpenRouterModelEndpoints(ctx context.Context, modelID string) ([]openRouterEndpoint, error) {
	var out struct {
		Data struct {
			Endpoints []openRouterEndpoint `json:"endpoints"`
		} `json:"data"`
	}
	url := fmt.Sprintf(openRouterModelEndpointsURL, modelID)
	if err := fetchOpenRouterJSON(ctx, url, &out); err != nil {
		return nil, err
	}
	return out.Data.Endpoints, nil
}
