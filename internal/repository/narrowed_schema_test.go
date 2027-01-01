package repository

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/audit/audittest"
)

// TestR_REPO_061_TheEventTakesEveryPartThatNarrows: repository.narrowed takes the parts of an entry in which every member is set, and its
// bound leaves room for as many again, so that a write that narrows everything is recorded. Unit, milliseconds, bytes.
func TestR_REPO_061_TheEventTakesEveryPartThatNarrows(t *testing.T) {
	typ, ok := audit.Lookup(audit.EventRepositoryNarrowed)
	if !ok {
		t.Fatal("repository.narrowed is not registered")
	}
	var e narrowedEntry
	fillMember(reflect.ValueOf(&e).Elem())
	parts := e.parts()
	if want := reflect.TypeFor[narrowedEntry]().NumField() - 2; len(parts) != want { // without the repository's ID and key
		t.Fatalf("an entry with every member set has the %d parts %q, want %d", len(parts), parts, want)
	}
	for what, list := range map[string][]string{"every part": parts, "as many again": append(parts[:len(parts):len(parts)], parts...)} {
		raw, err := json.Marshal(narrowedDetails{Class: Local, Format: "npm", Project: "web", Parts: list})
		if err != nil {
			t.Fatal(err)
		}
		if err := new(audittest.Checker).Check(typ.Schema, raw); err != nil {
			t.Errorf("%s: %v", what, err)
		}
	}
}

// fillMember gives v, a struct, a list, a map, a pointer or a plain value, a value that is not empty at any depth.
func fillMember(v reflect.Value) {
	switch v.Kind() {
	case reflect.Struct:
		for i := range v.NumField() {
			if f := v.Field(i); f.CanSet() {
				fillMember(f)
			}
		}
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		fillMember(v.Elem())
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		fillMember(v.Index(0))
	case reflect.Map:
		v.Set(reflect.MakeMap(v.Type()))
		key := reflect.New(v.Type().Key()).Elem()
		fillMember(key)
		v.SetMapIndex(key, reflect.Zero(v.Type().Elem()))
	case reflect.String:
		v.SetString("x")
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int, reflect.Int32, reflect.Int64:
		v.SetInt(1)
	default:
	}
}
