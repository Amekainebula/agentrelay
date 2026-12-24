package gui

import (
	"agentrelay/internal/controller"
	"reflect"
)

// Changed rows are keyed by ID. Only send ordering when rows are added or removed.
func rowDelta[T comparable, K comparable](before, after []T, id func(T) K) map[string]any {
	old := make(map[K]T, len(before))
	for _, v := range before {
		old[id(v)] = v
	}
	order := make([]K, len(after))
	same := len(before) == len(after)
	rows := []T{}
	for i, v := range after {
		key := id(v)
		order[i] = key
		if same && key != id(before[i]) {
			same = false
		}
		if x, ok := old[key]; !ok || x != v {
			rows = append(rows, v)
		}
	}
	d := map[string]any{"rows": rows}
	if !same {
		d["order"] = order
	}
	return d
}

func stateDelta(prev, next map[string]any) map[string]any {
	d := make(map[string]any)
	for k, v := range next {
		if reflect.DeepEqual(prev[k], v) {
			continue
		}
		switch rows := v.(type) {
		case []UploadTask:
			d[k] = rowDelta(prev[k].([]UploadTask), rows, func(u UploadTask) string { return u.ID })
		case []DownloadTask:
			d[k] = rowDelta(prev[k].([]DownloadTask), rows, func(u DownloadTask) string { return u.ID })
		case []controller.MCPEvent:
			d[k] = rowDelta(prev[k].([]controller.MCPEvent), rows, func(e controller.MCPEvent) int64 { return e.ID })
		default:
			d[k] = v
		}
	}
	return d
}
