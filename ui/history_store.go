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

// historyAllowed 报告该工具的处理输入是否允许写入历史记录。
// JWT 令牌 / 签名结果属于凭证，持久化到 localStorage 或偏好文件会泄露会话密钥，
// 因此禁止保存到历史。
func historyAllowed(toolID string) bool {
	return toolID != "" && toolID != "jwt"
}

// decodeHistory 解析持久化历史并过滤非法 / 敏感条目；dropped 表示有旧数据被清理，
// 调用方应把清理后的列表写回存储，避免旧版本写入的明文令牌继续残留。
func decodeHistory(raw string) (items []historyItem, dropped bool) {
	var stored []storedHistory
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		return nil, false
	}
	if len(stored) > 100 {
		dropped = true
		stored = stored[:100]
	}
	out := make([]historyItem, 0, len(stored))
	for _, it := range stored {
		if it.ToolID == "" || it.Preview == "" || !historyAllowed(it.ToolID) {
			dropped = true
			continue
		}
		out = append(out, historyItem{ToolID: it.ToolID, Preview: it.Preview, Text: it.Text, At: time.Unix(it.At, 0)})
	}
	return out, dropped
}

// loadHistory 读取跨会话持久化的历史记录（桌面偏好文件 / Web localStorage）。
func loadHistory() []historyItem {
	raw, ok := platform.StoreGet(historyStoreKey)
	if !ok || raw == "" {
		return nil
	}
	out, dropped := decodeHistory(raw)
	if dropped {
		if len(out) == 0 {
			clearHistory()
		} else {
			saveHistory(out)
		}
	}
	return out
}

func saveHistory(items []historyItem) {
	if len(items) > 100 {
		items = items[:100]
	}
	raw := make([]storedHistory, 0, len(items))
	for _, it := range items {
		if !historyAllowed(it.ToolID) {
			continue
		}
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
