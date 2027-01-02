package task

import (
	"path/filepath"
	"reflect"
	"testing"
)

// What the check of a step has written is noted in the step (the rule old-output, P925). The next worker reads the state from the file:
// it read no map, so after every new start the note was gone, the next save took it out of the file, and a check that found the file of
// an earlier version passed again.
func TestWhatACheckWroteIsReadAgain(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	store.Begin("g", []Item{{Text: "t", Check: "c"}}, nil, Config{})
	wrote := map[string][]string{"c": {"out/index.html", "out/page.html"}}
	store.State.Steps[0].Wrote = wrote
	if err := store.Save(); err != nil {
		t.Fatal(err)
	}
	state := ReadState(filepath.Join(store.Dir, "state.json"))
	if state == nil {
		t.Fatal("the state is not read")
	}
	if got := state.Steps[0].Wrote; !reflect.DeepEqual(got, wrote) {
		t.Fatalf("written %v, read %v", wrote, got)
	}
	store.State = state
	if err := store.Save(); err != nil {
		t.Fatal(err)
	}
	if got := ReadState(store.Path).Steps[0].Wrote; !reflect.DeepEqual(got, wrote) {
		t.Fatalf("after the second save it is %v", got)
	}
}

// Every field that is written is read again, of whatever kind it is: a new one of a kind that is not read would be lost without a sign.
func TestEveryFieldOfTheStateIsReadAgain(t *testing.T) {
	var fillAll func(v reflect.Value)
	fillAll = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.String:
			v.SetString("x")
		case reflect.Bool:
			v.SetBool(true)
		case reflect.Int:
			v.SetInt(3)
		case reflect.Float64:
			v.SetFloat(2.5)
		case reflect.Slice:
			v.Set(reflect.MakeSlice(v.Type(), 1, 1))
			fillAll(v.Index(0))
		case reflect.Map:
			item := reflect.New(v.Type().Elem()).Elem()
			fillAll(item)
			v.Set(reflect.MakeMap(v.Type()))
			v.SetMapIndex(reflect.ValueOf("k"), item)
		case reflect.Pointer:
			v.Set(reflect.New(v.Type().Elem()))
			fillAll(v.Elem())
		case reflect.Struct:
			for i := range v.NumField() {
				if key, _ := name(v.Type().Field(i)); key != "" && key != "-" && key != "api_key" {
					fillAll(v.Field(i))
				}
			}
		default:
			t.Fatalf("a field of the kind %s: put in state.go has to read it", v.Kind())
		}
	}
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	store.State = &State{}
	fillAll(reflect.ValueOf(store.State).Elem())
	if err := store.Save(); err != nil {
		t.Fatal(err)
	}
	read := ReadState(store.Path)
	if read == nil {
		t.Fatal("the state is not read")
	}
	var differ func(where string, a, b reflect.Value)
	differ = func(where string, a, b reflect.Value) {
		switch a.Kind() {
		case reflect.Struct:
			for i := range a.NumField() {
				if key, _ := name(a.Type().Field(i)); key != "" && key != "-" {
					differ(where+"."+key, a.Field(i), b.Field(i))
				}
			}
		case reflect.Pointer:
			if a.IsNil() != b.IsNil() {
				t.Errorf("%s: written %v, read %v", where, a, b)
			} else if !a.IsNil() {
				differ(where, a.Elem(), b.Elem())
			}
		case reflect.Slice:
			if a.Len() != b.Len() {
				t.Errorf("%s: written %v, read %v", where, a, b)
				return
			}
			for i := range a.Len() {
				differ(where, a.Index(i), b.Index(i))
			}
		default:
			if !reflect.DeepEqual(a.Interface(), b.Interface()) {
				t.Errorf("%s: written %v, read %v", where, a, b)
			}
		}
	}
	differ("state", reflect.ValueOf(*store.State), reflect.ValueOf(*read))
}
