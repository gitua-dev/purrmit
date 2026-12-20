// Package secrets holds the one type through which secret values travel inside purrmit.
//
// A Value cannot be printed, formatted, logged or marshalled in clear: every such path yields
// the mask. Code that really needs the text (a check that measures it, the writer that puts a
// key into an app's config) calls Reveal, which makes each such place easy to find and review.
package secrets

import "fmt"

// Mask is what any output shows in place of a secret value.
const Mask = "••••"

// Value is a string that must never be shown.
type Value struct{ raw string }

// New wraps a raw value.
func New(raw string) Value { return Value{raw: raw} }

// Reveal returns the raw value. Callers must not print, log or store it.
func (v Value) Reveal() string { return v.raw }

// IsEmpty reports whether the value is the empty string.
func (v Value) IsEmpty() bool { return v.raw == "" }

// String returns the mask.
func (v Value) String() string { return Mask }

// GoString returns the mask, so %#v does not leak the value.
func (v Value) GoString() string { return "secrets.Value{" + Mask + "}" }

// Format covers every fmt verb, including %q, %x and %d-style misuse.
func (v Value) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(Mask)) }

// MarshalText returns the mask; it also covers encoding/json and map keys.
func (v Value) MarshalText() ([]byte, error) { return []byte(Mask), nil }
