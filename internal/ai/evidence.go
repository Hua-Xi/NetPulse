package ai

import (
	"bytes"
	"encoding/json"
	"errors"
)

// ObservationJSON retains valid JSON and whole fields even when a routing
// table or sample list would exceed the model's observation budget.
func ObservationJSON(value any, limit int, pretty bool) ([]byte, error) {
	encode := func(v any) ([]byte, error) {
		if pretty {
			return json.MarshalIndent(v, "", "  ")
		}
		return json.Marshal(v)
	}
	data, err := encode(value)
	if err != nil || len(data) <= limit {
		return data, err
	}
	var tree any
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err = dec.Decode(&tree); err != nil {
		return nil, err
	}
	for _, n := range []int{16, 8, 4, 2, 1} {
		preview := Object{"partial": true, "data": sampleTree(tree, n)}
		data, err = encode(preview)
		if err != nil || len(data) <= limit {
			return data, err
		}
	}
	return nil, errors.New("实测资料过大，请在对应功能页查看")
}
func sampleTree(v any, n int) any {
	switch x := v.(type) {
	case []any:
		out := make([]any, 0, min(len(x), n))
		for _, item := range x[:min(len(x), n)] {
			out = append(out, sampleTree(item, n))
		}
		return out
	case map[string]any:
		out := Object{}
		for k, item := range x {
			out[k] = sampleTree(item, n)
		}
		return out
	case string:
		if len(x) > 512 {
			return "（长字段已省略）"
		}
	}
	return v
}
