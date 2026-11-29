package printer

import (
	"encoding/json"
	"netpulse/data"
	"strings"
)

type GuideCase struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Check    string   `json:"check"`
	Action   string   `json:"action"`
	Source   string   `json:"source"`
	Sources  []string `json:"sources"`
	Codes    []string `json:"codes"`
	Keywords []string `json:"keywords"`
}

func Search(query string) []GuideCase {
	var cases []GuideCase
	if json.Unmarshal(data.PrinterGuide, &cases) != nil {
		return nil
	}
	tokens := strings.Fields(strings.ToLower(query))
	out := []GuideCase{}
	for _, c := range cases {
		blob := strings.ToLower(strings.Join([]string{c.Title, c.Check, c.Action, strings.Join(c.Keywords, " "), strings.Join(c.Codes, " ")}, " "))
		match := true
		for _, s := range tokens {
			if !strings.Contains(blob, s) {
				match = false
				break
			}
		}
		if match {
			out = append(out, c)
		}
	}
	return out
}
func matched(keys []string) []GuideCase {
	out := []GuideCase{}
	seen := map[string]bool{}
	for _, s := range keys {
		for _, c := range Search(s) {
			if !seen[c.ID] {
				seen[c.ID] = true
				out = append(out, c)
			}
		}
	}
	return out
}
