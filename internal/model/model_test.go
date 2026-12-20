package model

import "testing"

func TestZeroValuesAreUnknown(t *testing.T) {
	var a Access
	for _, l := range a {
		if l.Level != LevelUnknown || l.Source != SourceNone {
			t.Fatalf("zero access line = %+v, want unknown without a source", l)
		}
	}
	if !a.Valid() {
		t.Error("the zero label must be valid")
	}
	if a.Count(LevelUnknown) != int(NumLines) {
		t.Error("the zero label is unknown on every line")
	}
}

func TestAccessValid(t *testing.T) {
	var a Access
	a[LineSecrets] = AccessLine{Level: LevelNone}
	if a.Valid() {
		t.Error("a known level without a source must be invalid")
	}
	a[LineSecrets] = AccessLine{Level: LevelNone, Source: SourceConfig}
	if !a.Valid() {
		t.Error("a known level with a source is valid")
	}
	a[LineFiles] = AccessLine{Source: SourceReference}
	if a.Valid() {
		t.Error("an unknown level with a source must be invalid")
	}
	a[LineFiles] = AccessLine{Detail: Detail{Kind: DetailHost, Values: []string{"x"}}}
	if a.Valid() {
		t.Error("an unknown level with a detail must be invalid")
	}
}

func TestOutcomeOf(t *testing.T) {
	look := Finding{ID: "unpinned", Outcome: OutcomeWorthALook}
	bad := Finding{ID: "hidden-tags", Outcome: OutcomeBad}
	tests := []struct {
		findings []Finding
		want     Outcome
	}{
		{nil, OutcomeNothingFound},
		{[]Finding{look}, OutcomeWorthALook},
		{[]Finding{look, bad, look}, OutcomeBad},
	}
	for _, tt := range tests {
		if got := OutcomeOf(tt.findings); got != tt.want {
			t.Errorf("OutcomeOf(%v) = %v, want %v", tt.findings, got, tt.want)
		}
	}
}

func TestRemoteHost(t *testing.T) {
	for in, want := range map[string]string{
		"https://mcp.example.com/mcp":            "mcp.example.com",
		"https://user:pass@API.Example.com:8443": "api.example.com",
		"wss://mcp.example.com/socket?token=abc": "mcp.example.com",
		"http://[::1]:3000/sse":                  "::1",
		"${API_BASE_URL:-https://x.example}/mcp": "",
		"not a url":                              "",
		"":                                       "",
	} {
		if got := (Remote{URL: in}).Host(); got != want {
			t.Errorf("Host(%q) = %q, want %q", in, got, want)
		}
	}
}
