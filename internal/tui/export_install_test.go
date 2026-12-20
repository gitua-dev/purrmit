package tui

import (
	"fmt"
	"reflect"
	"strings"
)

// Holds lists the places of the model whose text contains s: every string reachable from it
// through fields, pointers, slices, maps and interfaces (the screens of the stack, the roots, the
// install's choice and plans). Functions are opaque and not looked into. Tests of the key step use
// it to show that a typed key is gone from the model once Done is left.
func (m *Model) Holds(s string) []string {
	var found []string
	seen := map[uintptr]bool{}
	var walk func(v reflect.Value, path string, depth int)
	walk = func(v reflect.Value, path string, depth int) {
		if depth > 40 || !v.IsValid() {
			return
		}
		switch v.Kind() {
		case reflect.String:
			if strings.Contains(v.String(), s) {
				found = append(found, path)
			}
		case reflect.Pointer:
			if v.IsNil() || seen[v.Pointer()] {
				return
			}
			seen[v.Pointer()] = true
			walk(v.Elem(), path, depth+1)
		case reflect.Interface:
			if !v.IsNil() {
				walk(v.Elem(), path, depth+1)
			}
		case reflect.Struct:
			for i := range v.NumField() {
				walk(v.Field(i), path+"."+v.Type().Field(i).Name, depth+1)
			}
		case reflect.Slice:
			if v.IsNil() {
				return
			}
			if v.Type().Elem().Kind() == reflect.Uint8 {
				if strings.Contains(string(v.Bytes()), s) {
					found = append(found, path)
				}
				return
			}
			fallthrough
		case reflect.Array:
			for i := range v.Len() {
				walk(v.Index(i), fmt.Sprintf("%s[%d]", path, i), depth+1)
			}
		case reflect.Map:
			if v.IsNil() {
				return
			}
			it := v.MapRange()
			for it.Next() {
				walk(it.Key(), path+"{key}", depth+1)
				walk(it.Value(), fmt.Sprintf("%s{%v}", path, it.Key()), depth+1)
			}
		}
	}
	walk(reflect.ValueOf(m), "m", 0)
	return found
}

// InstallScreens is how many screens of an install are open (the folder field, step 2, the key
// step, Done).
func (m *Model) InstallScreens() int {
	n := 0
	for _, s := range m.stack {
		switch s.(type) {
		case *folderField, *whereScreen, *keysScreen, *doneScreen:
			n++
		}
	}
	return n
}
