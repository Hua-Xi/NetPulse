package projectio

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

// Count collection members before encoding/json preallocates slices of large
// desktop structs. A 16 MiB array of tiny/null JSON items can exhaust an ARM phone.
func checkShape(raw []byte) error {
	type frame struct {
		kind    json.Delim
		members int
	}
	var stack []frame
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	empty := 0
	for {
		tok, e := d.Token()
		if e == io.EOF {
			return nil
		}
		if e != nil {
			return e
		}
		delim, isDelim := tok.(json.Delim)
		if isDelim && (delim == '}' || delim == ']') {
			stack = stack[:len(stack)-1]
			continue
		}
		if len(stack) > 0 {
			f := &stack[len(stack)-1]
			f.members++
			limit := 65536
			if f.kind == '{' {
				limit *= 2
			}
			if f.members > limit {
				return errors.New("交接包集合过大")
			}
		}
		if tok == nil {
			empty++
			if empty > 65536 {
				return errors.New("交接包空项过多")
			}
		}
		if isDelim {
			if len(stack) >= 32 {
				return errors.New("交接包嵌套过深")
			}
			stack = append(stack, frame{kind: delim})
		}
	}
}
