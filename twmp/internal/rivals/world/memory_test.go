package world

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

// TestMemoryRoundTrip fills every field of memory, hands it to Recall
// and checks Memory gives it all back. A field added to memory but left
// out of Memory or Recall is forgotten overnight; this catches it.
func TestMemoryRoundTrip(t *testing.T) {
	var m memory
	fill(reflect.ValueOf(&m).Elem(), 0)
	m.V = memoryFormat
	m.Plan = json.RawMessage(`{"Focus":"trade"}`) // raw JSON: fill's bytes aren't
	mt := reflect.TypeOf(m)
	for i := range mt.NumField() {
		if reflect.ValueOf(m).Field(i).IsZero() {
			t.Fatalf("fill left memory.%s zero", mt.Field(i).Name)
		}
	}
	want, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	w := &World{}
	if err := w.Recall(want); err != nil {
		t.Fatal(err)
	}
	got, err := w.Memory()
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(got, want) {
		return
	}
	var wm, gm map[string]json.RawMessage
	if err := json.Unmarshal(want, &wm); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(got, &gm); err != nil {
		t.Fatal(err)
	}
	for k, v := range wm {
		if !bytes.Equal(v, gm[k]) {
			t.Errorf("memory %q did not survive the night:\n want %s\n  got %s", k, v, gm[k])
		}
	}
	for k := range gm {
		if _, ok := wm[k]; !ok {
			t.Errorf("memory %q appeared from nowhere", k)
		}
	}
}

// fill sets v, and everything exported under it, to something non-zero.
func fill(v reflect.Value, depth int) {
	if depth > 6 || !v.CanSet() {
		return
	}
	if v.Type() == reflect.TypeOf(time.Time{}) {
		v.Set(reflect.ValueOf(time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)))
		return
	}
	switch v.Kind() {
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v.SetInt(int64(7 + depth))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		v.SetUint(uint64(7 + depth))
	case reflect.Float32, reflect.Float64:
		v.SetFloat(1.5)
	case reflect.String:
		v.SetString("x")
	case reflect.Pointer:
		p := reflect.New(v.Type().Elem())
		fill(p.Elem(), depth+1)
		v.Set(p)
	case reflect.Slice:
		s := reflect.MakeSlice(v.Type(), 1, 1)
		fill(s.Index(0), depth+1)
		v.Set(s)
	case reflect.Array:
		for i := range v.Len() {
			fill(v.Index(i), depth+1)
		}
	case reflect.Map:
		m := reflect.MakeMap(v.Type())
		k := reflect.New(v.Type().Key()).Elem()
		fill(k, depth+1)
		e := reflect.New(v.Type().Elem()).Elem()
		fill(e, depth+1)
		m.SetMapIndex(k, e)
		v.Set(m)
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				fill(v.Field(i), depth+1)
			}
		}
	}
}
