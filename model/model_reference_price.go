package model

import (
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ModelReferencePrice is the display-only reference price of a model, synced
// from an external catalog (currently OpenRouter). It is never used as the
// billing contract: models billed by `usage_cost` settle against the upstream
// reported usage.cost, and this row only feeds the pricing API display and the
// pre-consume estimation.
type ModelReferencePrice struct {
	Id                  int64   `json:"id" gorm:"primaryKey;autoIncrement"`
	ModelName           string  `json:"model_name" gorm:"type:varchar(191);not null;uniqueIndex:idx_model_ref_price_model_source"`
	Source              string  `json:"source" gorm:"type:varchar(32);not null;uniqueIndex:idx_model_ref_price_model_source"`
	ProviderCount       int     `json:"provider_count" gorm:"default:0"`
	InputPer1M          float64 `json:"input_per_1m" gorm:"column:input_per_1m"`
	OutputPer1M         float64 `json:"output_per_1m" gorm:"column:output_per_1m"`
	CacheReadPer1M      float64 `json:"cache_read_per_1m" gorm:"column:cache_read_per_1m"`
	CacheWritePer1M     float64 `json:"cache_write_per_1m" gorm:"column:cache_write_per_1m"`
	CacheWrite1hPer1M   float64 `json:"cache_write_1h_per_1m" gorm:"column:cache_write_1h_per_1m"`
	WebSearchPrice      float64 `json:"web_search_price"`
	ContextLength       int     `json:"context_length"`
	MaxCompletionTokens int     `json:"max_completion_tokens"`
	UptimeLast30M       float64 `json:"uptime_last_30m" gorm:"column:uptime_last_30m"`
	Quantization        string  `json:"quantization" gorm:"type:varchar(32)"`
	UpdatedAt           int64   `json:"updated_at"`
}

func (ModelReferencePrice) TableName() string {
	return "model_reference_prices"
}

const modelReferencePriceCacheTTL = time.Minute

var (
	modelReferencePriceCache     map[string]*ModelReferencePrice
	modelReferencePriceCacheAt   time.Time
	modelReferencePriceCacheLock sync.RWMutex
)

// InvalidateModelReferencePriceCache drops the in-memory reference price map.
func InvalidateModelReferencePriceCache() {
	modelReferencePriceCacheLock.Lock()
	modelReferencePriceCache = nil
	modelReferencePriceCacheAt = time.Time{}
	modelReferencePriceCacheLock.Unlock()
}

func loadModelReferencePriceCache() (map[string]*ModelReferencePrice, error) {
	modelReferencePriceCacheLock.RLock()
	if modelReferencePriceCache != nil && time.Since(modelReferencePriceCacheAt) < modelReferencePriceCacheTTL {
		cache := modelReferencePriceCache
		modelReferencePriceCacheLock.RUnlock()
		return cache, nil
	}
	modelReferencePriceCacheLock.RUnlock()

	modelReferencePriceCacheLock.Lock()
	defer modelReferencePriceCacheLock.Unlock()
	if modelReferencePriceCache != nil && time.Since(modelReferencePriceCacheAt) < modelReferencePriceCacheTTL {
		return modelReferencePriceCache, nil
	}
	if DB == nil {
		return map[string]*ModelReferencePrice{}, nil
	}
	var rows []ModelReferencePrice
	if err := DB.Find(&rows).Error; err != nil {
		return nil, err
	}
	cache := make(map[string]*ModelReferencePrice, len(rows))
	for i := range rows {
		row := rows[i]
		cache[row.ModelName] = &row
	}
	modelReferencePriceCache = cache
	modelReferencePriceCacheAt = time.Now()
	return cache, nil
}

// GetModelReferencePrice returns the synced reference price for a model name.
func GetModelReferencePrice(modelName string) (*ModelReferencePrice, bool) {
	modelName = strings.TrimSpace(modelName)
	if modelName == "" {
		return nil, false
	}
	cache, err := loadModelReferencePriceCache()
	if err != nil {
		common.SysLog(common.LogText("failed to load model reference prices: %v", err))
		return nil, false
	}
	if row, ok := cache[modelName]; ok {
		return row, true
	}
	if alias := ratio_setting.FormatMatchingModelName(modelName); alias != modelName {
		if row, ok := cache[alias]; ok {
			return row, true
		}
	}
	return nil, false
}

// ReplaceModelReferencePrices replaces every reference price row of a source
// with the given set (upsert + delete stale).
func ReplaceModelReferencePrices(source string, rows []*ModelReferencePrice) error {
	source = strings.TrimSpace(source)
	if source == "" {
		return errors.New("reference price source is required")
	}
	err := DB.Transaction(func(tx *gorm.DB) error {
		names := make([]string, 0, len(rows))
		for _, row := range rows {
			if row == nil || strings.TrimSpace(row.ModelName) == "" {
				continue
			}
			row.Source = source
			names = append(names, row.ModelName)
		}
		if len(names) > 0 {
			if err := tx.Clauses(clause.OnConflict{
				Columns: []clause.Column{{Name: "model_name"}, {Name: "source"}},
				DoUpdates: clause.AssignmentColumns([]string{
					"provider_count", "input_per_1m", "output_per_1m", "cache_read_per_1m",
					"cache_write_per_1m", "cache_write_1h_per_1m", "web_search_price",
					"context_length", "max_completion_tokens", "uptime_last_30m", "quantization", "updated_at",
				}),
			}).CreateInBatches(rows, 100).Error; err != nil {
				return err
			}
			// Delete stale rows in chunks to stay well below SQLite's variable limit.
			const chunk = 400
			stale := tx.Model(&ModelReferencePrice{}).Where("source = ?", source)
			for start := 0; start < len(names); start += chunk {
				end := min(start+chunk, len(names))
				stale = stale.Where("model_name NOT IN ?", names[start:end])
			}
			if err := stale.Delete(&ModelReferencePrice{}).Error; err != nil {
				return err
			}
		} else {
			if err := tx.Where("source = ?", source).Delete(&ModelReferencePrice{}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	InvalidateModelReferencePriceCache()
	InvalidatePricingCache()
	return nil
}

// GetAllModelReferencePrices returns a copy of the cached reference price map.
func GetAllModelReferencePrices() map[string]*ModelReferencePrice {
	cache, err := loadModelReferencePriceCache()
	if err != nil {
		return nil
	}
	out := make(map[string]*ModelReferencePrice, len(cache))
	for k, v := range cache {
		out[k] = v
	}
	return out
}
