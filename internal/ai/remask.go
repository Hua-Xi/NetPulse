package ai

import "encoding/json"

// A provider can introduce literal private addresses in a response. Mask these
// before replaying the response on the next turn, preserving Gemini signatures.
func (a *answer) remask(m *Masker) {
	a.Text = m.maskAddresses(a.Text)
	a.Reasoning = m.maskAddresses(a.Reasoning)
	for i := range a.Calls {
		a.Calls[i].Args = m.maskAddresses(a.Calls[i].Args)
	}
	for i, raw := range a.Parts {
		var part map[string]json.RawMessage
		if json.Unmarshal(raw, &part) != nil {
			continue
		}
		for _, key := range []string{"text", "functionCall"} {
			if value := part[key]; len(value) > 0 {
				part[key] = json.RawMessage(m.maskAddresses(string(value)))
			}
		}
		if b, e := json.Marshal(part); e == nil {
			a.Parts[i] = b
		}
	}
}
