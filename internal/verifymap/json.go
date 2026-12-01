package verifymap

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"beacon-go/internal/core"
)

func decodeStrict(raw []byte, target any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := uniqueValue(dec); err != nil {
		return core.NewError(ReasonEntryInvalid, "verifymap.decode", err.Error())
	}
	if _, err := dec.Token(); err != io.EOF {
		return core.NewError(ReasonEntryInvalid, "verifymap.decode", "expected exactly one JSON value")
	}
	dec = json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(target); err != nil {
		return core.NewError(ReasonEntryInvalid, "verifymap.decode", err.Error())
	}
	return nil
}

func uniqueValue(dec *json.Decoder) error {
	token, err := dec.Token()
	if err != nil {
		return err
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		seen := map[string]bool{}
		for dec.More() {
			token, err := dec.Token()
			if err != nil {
				return err
			}
			key, ok := token.(string)
			if !ok {
				return fmt.Errorf("invalid object key")
			}
			key = strings.ToLower(key)
			if seen[key] {
				return fmt.Errorf("duplicate JSON key %q", key)
			}
			seen[key] = true
			if err := uniqueValue(dec); err != nil {
				return err
			}
		}
	case '[':
		for dec.More() {
			if err := uniqueValue(dec); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("unexpected delimiter %q", delim)
	}
	_, err = dec.Token()
	return err
}
