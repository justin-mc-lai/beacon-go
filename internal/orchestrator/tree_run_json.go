package orchestrator

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
)

func strictTreeRunJSON(raw []byte, value any) error {
	var check func(*json.Decoder) error
	check = func(d *json.Decoder) error {
		token, err := d.Token()
		if err != nil {
			return err
		}
		if delim, ok := token.(json.Delim); ok {
			switch delim {
			case '{':
				seen := map[string]bool{}
				for d.More() {
					key, err := d.Token()
					if err != nil {
						return err
					}
					s, ok := key.(string)
					duplicate := false
					for existing := range seen {
						if strings.EqualFold(s, existing) {
							duplicate = true
							break
						}
					}
					if !ok || duplicate {
						return treeRunError("duplicate JSON key")
					}
					seen[s] = true
					if err := check(d); err != nil {
						return err
					}
				}
			case '[':
				for d.More() {
					if err := check(d); err != nil {
						return err
					}
				}
			}
			_, err = d.Token()
			return err
		}
		return nil
	}
	if err := check(json.NewDecoder(bytes.NewReader(raw))); err != nil {
		return err
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(value); err != nil {
		return err
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		return treeRunError("exactly one JSON document required")
	}
	return nil
}
