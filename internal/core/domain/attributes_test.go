package domain_test

import (
	"encoding/json"
	"strings"
	"testing"

	"nilswitt.dev/issuetrax/internal/core/domain"
)

func TestCanonicalJSON(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in, want string
		wantErr  bool
	}{
		{in: ` { "b": 1, "a": [true, null, "x<y"] } `, want: `{"a":[true,null,"x<y"],"b":1}`},
		{in: `12345678901234567890.5`, want: `12345678901234567890.5`},
		{in: `"text"`, want: `"text"`},
		{in: `null`, want: `null`},
		{in: ``, wantErr: true},
		{in: `{"a":}`, wantErr: true},
		{in: `1 2`, wantErr: true},
		{in: `{} {}`, wantErr: true},
	}

	for _, tt := range tests {
		got, err := domain.CanonicalJSON([]byte(tt.in))
		if (err != nil) != tt.wantErr || (!tt.wantErr && string(got) != tt.want) {
			t.Errorf("CanonicalJSON(%q) = %s, %v; want %s, err %v", tt.in, got, err, tt.want, tt.wantErr)
		}
	}
}

func TestStorageItemAttributes(t *testing.T) {
	t.Parallel()

	raw := func(s string) json.RawMessage { return json.RawMessage(s) }
	spaced := " a" // keys must not start or end with spaces

	tests := []struct {
		name       string
		attrs      map[string]json.RawMessage
		want       domain.Attributes
		wantFields map[string]string
	}{
		{name: "none", want: domain.Attributes{}},
		{
			name:  "canonicalized",
			attrs: map[string]json.RawMessage{"rack": raw(`{ "row": 2, "col": "B" }`), "tags": raw(`[1, 2]`)},
			want:  domain.Attributes{"rack": raw(`{"col":"B","row":2}`), "tags": raw(`[1,2]`)},
		},
		{
			name:       "invalid JSON",
			attrs:      map[string]json.RawMessage{"x": raw(`{`)},
			wantFields: map[string]string{"attributes.x": domain.FieldInvalid},
		},
		{
			name:       "bad keys",
			attrs:      map[string]json.RawMessage{"": raw(`1`), spaced: raw(`1`), "b\n": raw(`1`)},
			wantFields: map[string]string{"attributes.": domain.FieldInvalid, "attributes." + spaced: domain.FieldInvalid, "attributes.b\n": domain.FieldInvalid},
		},
		{
			name:       "long key",
			attrs:      map[string]json.RawMessage{strings.Repeat("k", 101): raw(`1`)},
			wantFields: map[string]string{"attributes." + strings.Repeat("k", 101): domain.FieldTooLong},
		},
		{
			name:       "long value",
			attrs:      map[string]json.RawMessage{"v": raw(`"` + strings.Repeat("v", 16<<10) + `"`)},
			wantFields: map[string]string{"attributes.v": domain.FieldTooLong},
		},
		{
			name: "too many",
			attrs: func() map[string]json.RawMessage {
				m := map[string]json.RawMessage{}
				for i := range 101 {
					m[strings.Repeat("k", i+1)] = raw(`1`)
				}

				return m
			}(),
			wantFields: map[string]string{"attributes": domain.FieldTooLong},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := validItem()
			p.Attributes = tt.attrs
			item, err := domain.NewStorageItem(p)

			if tt.wantFields != nil {
				wantFields(t, err, tt.wantFields)

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			if !item.Attributes.Equal(tt.want) || item.Attributes == nil {
				t.Fatalf("Attributes = %v, want %v", item.Attributes, tt.want)
			}
		})
	}
}

func TestStorageItemApplyAttributes(t *testing.T) {
	t.Parallel()

	item, err := domain.NewStorageItem(validItem())
	if err != nil {
		t.Fatal(err)
	}

	later := testNow.Add(1)
	attrs := map[string]json.RawMessage{"a": json.RawMessage(`{"y":1,"x":2}`)}

	if err := item.Apply(domain.StorageItemChanges{Attributes: &attrs}, later); err != nil {
		t.Fatal(err)
	}

	if got := string(item.Attributes["a"]); got != `{"x":2,"y":1}` || !item.UpdatedAt.Equal(later) {
		t.Fatalf("after Apply: %s, updated %v", got, item.UpdatedAt)
	}

	// The same content written differently is no change.
	same := map[string]json.RawMessage{"a": json.RawMessage(`{ "x": 2, "y": 1 }`)}
	if err := item.Apply(domain.StorageItemChanges{Attributes: &same}, later.Add(1)); err != nil || !item.UpdatedAt.Equal(later) {
		t.Fatalf("Apply(same) = %v, updated %v", err, item.UpdatedAt)
	}

	bad := map[string]json.RawMessage{"a": json.RawMessage(`nope`)}
	if err := item.Apply(domain.StorageItemChanges{Attributes: &bad}, later); err == nil || string(item.Attributes["a"]) != `{"x":2,"y":1}` {
		t.Fatalf("Apply(bad) = %v, attributes %v", err, item.Attributes)
	}
}
