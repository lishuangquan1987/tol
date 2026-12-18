package ui

import (
	"encoding/json"
	"time"

	"github.com/lishuangquan1987/tol/internal/platform"
)

const historyStoreKey = "history.v1"

type storedHistory struct {
	ToolID  string `json:"tool_id"`
	Preview string `json:"preview"`
	Text    string `json:"text,omitempty"`
	At      int64  `json:"at"`
}

// loadHistory 读取跨会话持久化的历史记录（桌面偏好文件 / Web localStorage）。
func loadHistory() []historyItem {
	raw, ok := platform.StoreGet(historyStoreKey)
	if !ok || raw == "" {
		return nil
	}
	var items []storedHistory
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return nil
	}
	if len(items) > 100 {
		items = items[:100]
	}
	out := make([]historyItem, 0, len(items))
	for _, it := range items {
		if it.ToolID == "" || it.Preview == "" {
			continue
		}
		out = append(out, historyItem{ToolID: it.ToolID, Preview: it.Preview, Text: it.Text, At: time.Unix(it.At, 0)})
	}
	return out
}

func saveHistory(items []historyItem) {
	if len(items) > 100 {
		items = items[:100]
	}
	raw := make([]storedHistory, 0, len(items))
	for _, it := range items {
		raw = append(raw, storedHistory{ToolID: it.ToolID, Preview: it.Preview, Text: it.Text, At: it.At.Unix()})
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return
	}
	_ = platform.StoreSet(historyStoreKey, string(b))
}

func clearHistory() {
	platform.StoreDelete(historyStoreKey)
}
