package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
)

// Preserve extensions recursively while letting the current schema remove its
// own omitted fields. Array records match stable identities, not shifted slots.
// This does not make old binaries safe writers; deployment remains forward-only.
func marshalPreservingUnknown(path string, value any) ([]byte, error) {
	fresh, e := json.Marshal(value)
	if e != nil {
		return nil, e
	}
	old, e := os.ReadFile(path)
	if errors.Is(e, os.ErrNotExist) {
		return fresh, nil
	}
	if e != nil {
		return nil, e
	}
	var before, after any
	decoder := json.NewDecoder(bytes.NewReader(old))
	decoder.UseNumber()
	if e = decoder.Decode(&before); e != nil {
		return nil, e
	}
	decoder = json.NewDecoder(bytes.NewReader(fresh))
	decoder.UseNumber()
	if e = decoder.Decode(&after); e != nil {
		return nil, e
	}
	preserveUnknown(before, after, reflect.TypeOf(value))
	return json.Marshal(after)
}
func storedJSONFields(t reflect.Type) map[string]reflect.Type {
	out := map[string]reflect.Type{}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.PkgPath != "" && !f.Anonymous {
			continue
		}
		tag := strings.Split(f.Tag.Get("json"), ",")[0]
		if tag == "-" {
			continue
		}
		if f.Anonymous && tag == "" {
			for k, v := range storedJSONFields(f.Type) {
				out[k] = v
			}
			continue
		}
		if tag == "" {
			tag = f.Name
		}
		out[tag] = f.Type
	}
	return out
}
func storedArrayIdentity(v any) string {
	m, ok := v.(map[string]any)
	if !ok {
		return ""
	}
	if id, ok := m["canonical_id"].(string); ok && id != "" {
		return "canonical:" + id
	}
	if id, ok := m["id"]; ok {
		b, _ := json.Marshal(id)
		return "id:" + string(b)
	}
	if id, ok := m["segment_id"]; ok {
		b, _ := json.Marshal([]any{m["job_id"], id, m["quote"]})
		return "segment:" + string(b)
	}
	if text, ok := m["text"]; ok {
		b, _ := json.Marshal([]any{text, storedTimeIdentity(m["start"]), storedTimeIdentity(m["end"])})
		return "text:" + string(b)
	}
	return ""
}
func preserveUnknown(old, new any, t reflect.Type) {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Struct:
		a, aok := old.(map[string]any)
		b, bok := new.(map[string]any)
		if !aok || !bok {
			return
		}
		// Canonical conversion moves old recognized segments into raw_segments.
		// Carry their extensions to that provenance record before replacing the view.
		if t == reflect.TypeOf(podcastStoredJob{}) && a["source_version"] == nil && b["source_version"] != nil {
			preserveUnknown(a["segments"], b["raw_segments"], reflect.TypeOf([]podcastSegment{}))
		}
		fields := storedJSONFields(t)
		for k, v := range a {
			ft, known := fields[k]
			if !known {
				if _, present := b[k]; !present {
					b[k] = v
				}
				continue
			}
			if nv, present := b[k]; present {
				preserveUnknown(v, nv, ft)
			}
		}
	case reflect.Slice, reflect.Array:
		a, aok := old.([]any)
		b, bok := new.([]any)
		if !aok || !bok {
			return
		}
		byID := map[string]any{}
		for _, v := range a {
			if id := storedArrayIdentity(v); id != "" {
				byID[id] = v
			}
		}
		for i, v := range b {
			if id := storedArrayIdentity(v); id != "" {
				if previous, ok := byID[id]; ok {
					preserveUnknown(previous, v, t.Elem())
				}
			} else if i < len(a) {
				preserveUnknown(a[i], v, t.Elem())
			}
		}
	case reflect.Map:
		a, aok := old.(map[string]any)
		b, bok := new.(map[string]any)
		if !aok || !bok {
			return
		}
		for k, v := range b {
			if previous, ok := a[k]; ok {
				preserveUnknown(previous, v, t.Elem())
			}
		}
	}
}

// These are known float64 timestamp fields; 2 and 2.0 identify the same source.
// Unknown numeric values themselves stay json.Number and are never rounded.
func storedTimeIdentity(value any) any {
	if n, ok := value.(json.Number); ok {
		if f, e := n.Float64(); e == nil {
			return f
		}
	}
	return value
}
