package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
)

// Retention is an additive writer: preserve future fields at every typed level.
// Known-field omission remains deletion; array objects follow stable IDs.
func coachPreserveFields(old, next json.RawMessage, typ reflect.Type) (json.RawMessage, error) {
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	switch typ.Kind() {
	case reflect.Struct:
		var before, after map[string]json.RawMessage
		if json.Unmarshal(old, &before) != nil || json.Unmarshal(next, &after) != nil || after == nil {
			return next, nil
		}
		fields := map[string]reflect.Type{}
		for i := 0; i < typ.NumField(); i++ {
			f := typ.Field(i)
			if f.PkgPath != "" {
				continue
			}
			name := strings.Split(f.Tag.Get("json"), ",")[0]
			if name == "-" {
				continue
			}
			if name == "" {
				name = f.Name
			}
			fields[name] = f.Type
		}
		for key, value := range before {
			field, known := fields[key]
			if !known {
				for canonical := range fields {
					if strings.EqualFold(key, canonical) {
						return nil, errors.New("ambiguous coach field alias")
					}
				}
				after[key] = value
				continue
			}
			if replacement, exists := after[key]; exists {
				merged, e := coachPreserveFields(value, replacement, field)
				if e != nil {
					return nil, e
				}
				after[key] = merged
			}
		}
		return json.Marshal(after)
	case reflect.Slice, reflect.Array:
		var before, after []json.RawMessage
		if json.Unmarshal(old, &before) != nil || json.Unmarshal(next, &after) != nil {
			return next, nil
		}
		identity := func(raw json.RawMessage) string {
			var m map[string]json.RawMessage
			if json.Unmarshal(raw, &m) != nil {
				return ""
			}
			for _, key := range []string{"id", "day"} {
				if v := m[key]; v != nil {
					return key + ":" + string(v)
				}
			}
			return ""
		}
		indexed := map[string]json.RawMessage{}
		for _, raw := range before {
			if id := identity(raw); id != "" {
				indexed[id] = raw
			}
		}
		for i, raw := range after {
			var previous json.RawMessage
			if id := identity(raw); id != "" {
				previous = indexed[id]
			} else if i < len(before) {
				previous = before[i]
			}
			if previous != nil {
				merged, e := coachPreserveFields(previous, raw, typ.Elem())
				if e != nil {
					return nil, e
				}
				after[i] = merged
			}
		}
		return json.Marshal(after)
	}
	return next, nil
}

func coachValidStoredJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	_, e := learningJSONValue(d)
	return e
}
