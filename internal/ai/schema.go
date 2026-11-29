package ai

import "errors"

// Supported properties are deliberately small. Reject unsupported schemas when
// registering rather than letting a malformed extension panic during a turn.
func validateSchema(s Object) error {
	bad := errors.New("工具 Schema 须为封闭对象，字段支持字符串或带上下界的整数")
	if s["type"] != "object" || s["additionalProperties"] != false {
		return bad
	}
	props, ok := s["properties"].(Object)
	if !ok {
		return bad
	}
	required, ok := s["required"].([]string)
	if !ok {
		return bad
	}
	for _, name := range required {
		if props[name] == nil {
			return bad
		}
	}
	for _, v := range props {
		p, ok := v.(Object)
		if !ok {
			return bad
		}
		switch p["type"] {
		case "integer":
			min, ok := p["minimum"].(int)
			max, ok2 := p["maximum"].(int)
			if !ok || !ok2 || min > max {
				return bad
			}
		case "string":
			if p["enum"] != nil {
				if _, ok := p["enum"].([]string); !ok {
					return bad
				}
			}
		default:
			return bad
		}
	}
	return nil
}
