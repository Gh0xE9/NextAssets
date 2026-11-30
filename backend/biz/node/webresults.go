package node

import (
	"encoding/json"
	"log"
	"time"

	"gorm.io/gorm"
)

// AssetWebResult 被动 Web 检查结果(目录探测 / 爬虫 / CORS / Source Map),
// 扫描器把它们放在资产 context 里上报,平台入库时拆到本表,context 只保留计数。
type AssetWebResult struct {
	ID        uint      `json:"id" gorm:"primaryKey;autoIncrement"`
	AssetID   int64     `json:"asset_id" gorm:"index:idx_awr_asset_kind,priority:1"`
	Kind      string    `json:"kind" gorm:"size:16;index:idx_awr_asset_kind,priority:2;comment:dirscan/spider/cors/sourcemap"`
	TaskID    uint      `json:"task_id" gorm:"index"`
	URL       string    `json:"url" gorm:"type:text"`
	Data      string    `json:"-" gorm:"type:text;comment:JSON"`
	CreatedAt time.Time `json:"created_at" gorm:"autoCreateTime"`
}

func (AssetWebResult) TableName() string { return "asset_web_results" }

// WebKinds 资产 context 键 -> 结果种类
var WebKinds = map[string]string{"dirscan": "dirscan", "spider": "spider", "cors": "cors", "sourcemaps": "sourcemap"}

// splitWebResults 从资产 context 中取出被动 Web 检查结果并替换为计数
func splitWebResults(contextJSON string) (string, map[string][]json.RawMessage) {
	if contextJSON == "" {
		return contextJSON, nil
	}
	var ctx map[string]json.RawMessage
	if json.Unmarshal([]byte(contextJSON), &ctx) != nil {
		return contextJSON, nil
	}
	out := map[string][]json.RawMessage{}
	for key, kind := range WebKinds {
		raw, ok := ctx[key]
		if !ok {
			continue
		}
		var items []json.RawMessage
		if json.Unmarshal(raw, &items) == nil {
			if len(items) > 500 {
				items = items[:500]
			}
			out[kind] = items
		}
		delete(ctx, key)
		n, _ := json.Marshal(len(items))
		ctx[key+"_count"] = n
	}
	if len(out) == 0 {
		return contextJSON, nil
	}
	b, err := json.Marshal(ctx)
	if err != nil {
		return contextJSON, nil
	}
	return string(b), out
}

// storeWebResults 用本次扫描结果替换该资产同种类的旧结果
func storeWebResults(db *gorm.DB, assetID int64, taskID uint, parts map[string][]json.RawMessage) {
	if assetID == 0 || len(parts) == 0 {
		return
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		for kind, items := range parts {
			if err := tx.Where("asset_id = ? AND kind = ?", assetID, kind).Delete(&AssetWebResult{}).Error; err != nil {
				return err
			}
			rows := make([]AssetWebResult, 0, len(items))
			for _, it := range items {
				var u struct {
					URL string `json:"url"`
				}
				_ = json.Unmarshal(it, &u)
				rows = append(rows, AssetWebResult{AssetID: assetID, Kind: kind, TaskID: taskID, URL: u.URL, Data: string(it)})
			}
			if len(rows) > 0 {
				if err := tx.CreateInBatches(rows, 100).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		log.Printf("failed to store web check results (asset=%d): %v", assetID, err)
	}
}

// ListWebResults 返回资产某类结果,每行 = 存储的 JSON + id/asset_id/created_at
func ListWebResults(db *gorm.DB, assetID string, kind string) []map[string]any {
	var rows []AssetWebResult
	db.Where("asset_id = ? AND kind = ?", assetID, kind).Order("id ASC").Limit(1000).Find(&rows)
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		m := map[string]any{}
		_ = json.Unmarshal([]byte(r.Data), &m)
		m["id"] = r.ID
		m["asset_id"] = r.AssetID
		m["task_id"] = r.TaskID
		m["created_at"] = r.CreatedAt
		if _, ok := m["url"]; !ok {
			m["url"] = r.URL
		}
		out = append(out, m)
	}
	return out
}
