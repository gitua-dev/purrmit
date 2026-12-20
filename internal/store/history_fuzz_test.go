package store

import (
	"encoding/json"
	"testing"
)

func FuzzHistoryDecode(f *testing.F) {
	f.Add([]byte(`{"schema":1,"rows":[]}`))
	f.Add([]byte(`{"schema":1,"rows":[{"id":"change-1","time":"2026-12-07T12:00:00Z","state":"done"}]}`))
	f.Add([]byte(`{"schema":2,"rows":{}}`))
	f.Add([]byte(`{"rows":[]}`))
	f.Add([]byte(`{"schema":1,"rows":[],"gone":[{"id":"a-1","copy":true,"how":"move","state":"done"}]}`))
	f.Add([]byte(`{"schema":1,"rows":[{"id":"a-1"}],"gone":[{"id":"a-1"}]}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		h, err := decodeHistory(data)
		if err != nil {
			return
		}
		encoded, err := json.Marshal(h)
		if err != nil {
			t.Fatal("loaded history cannot be encoded")
		}
		if _, err := decodeHistory(encoded); err != nil {
			t.Fatal("encoded history cannot be decoded")
		}
	})
}
