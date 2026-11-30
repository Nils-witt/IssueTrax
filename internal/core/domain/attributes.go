package domain

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Attributes are free-form properties of a storage item: each key maps to
// any JSON value (object, array, string, number, boolean or null). Values
// are held in canonical form (see CanonicalJSON), so equal values have
// equal bytes. A nil map holds no attributes, like an empty one.
type Attributes map[string]json.RawMessage

// Attribute limits.
const (
	maxAttributes         = 100
	maxAttributeKeyRunes  = 100
	maxAttributeValueSize = 16 << 10
)

// Equal reports whether a and o hold the same keys with the same values.
func (a Attributes) Equal(o Attributes) bool {
	return maps.EqualFunc(a, o, func(x, y json.RawMessage) bool { return bytes.Equal(x, y) })
}

// Keys returns the keys of a, sorted.
func (a Attributes) Keys() []string {
	return slices.Sorted(maps.Keys(a))
}

// Strings describes each attribute as "key: value", sorted by key, for the
// audit log.
func (a Attributes) Strings() []string {
	out := make([]string, 0, len(a))
	for _, k := range a.Keys() {
		out = append(out, k+": "+string(a[k]))
	}

	return out
}

// CanonicalJSON returns raw compacted, with object keys sorted and numbers
// kept as written. It fails when raw is not a single valid JSON value.
func CanonicalJSON(raw []byte) (json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()

	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}

	if _, err := dec.Token(); err == nil {
		return nil, &json.SyntaxError{Offset: dec.InputOffset()}
	}

	var buf bytes.Buffer

	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)

	if err := enc.Encode(v); err != nil {
		return nil, err
	}

	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// checkAttributes validates in and returns it in canonical form, never nil.
// Keys must be non-empty, without surrounding spaces or control characters;
// values must be valid JSON. Errors are recorded on "attributes" (too many)
// or "attributes.<key>".
func checkAttributes(f fieldErrors, in map[string]json.RawMessage) Attributes {
	out := make(Attributes, len(in))

	if len(in) > maxAttributes {
		f.add("attributes", FieldTooLong)

		return out
	}

	for k, v := range in {
		field := "attributes." + k

		switch {
		case k == "" || k != strings.TrimSpace(k) || strings.IndexFunc(k, unicode.IsControl) >= 0:
			f.add(field, FieldInvalid)

			continue
		case utf8.RuneCountInString(k) > maxAttributeKeyRunes:
			f.add(field, FieldTooLong)

			continue
		}

		canon, err := CanonicalJSON(v)

		switch {
		case err != nil:
			f.add(field, FieldInvalid)
		case len(canon) > maxAttributeValueSize:
			f.add(field, FieldTooLong)
		default:
			out[k] = canon
		}
	}

	return out
}
