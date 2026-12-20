package hosts

import "testing"

func TestLocalAndPublic(t *testing.T) {
	for _, tc := range []struct {
		host          string
		local, public bool
	}{
		{"localhost", true, false},
		{"127.0.0.1", true, false},
		{"::1", true, false},
		{"[::1]", true, false},
		{"0.0.0.0", true, false},
		{"10.1.2.3", true, false},
		{"172.20.0.1", true, false},
		{"192.168.1.10", true, false},
		{"169.254.1.1", true, false},
		{"fd12::1", true, false},
		{"100.101.102.103", true, false},      // Tailscale
		{"box.tail1234.ts.net", false, false}, // a tailnet machine or a public Funnel name
		{"attacker.tailnet-abcd.ts.net.", false, false},
		{"nas.lan", true, false},
		{"printer.local", true, false},
		{"myserver", true, false},
		{"api.example.com", false, true},
		{"8.8.8.8", false, true},
		{"100.128.0.1", false, true},
		{"", false, false},
		{"${HOST}", false, false},
		{"%HOST%", false, false},
	} {
		if got := Local(tc.host); got != tc.local {
			t.Errorf("Local(%q) = %v, want %v", tc.host, got, tc.local)
		}
		if got := Public(tc.host); got != tc.public {
			t.Errorf("Public(%q) = %v, want %v", tc.host, got, tc.public)
		}
	}
}

func TestBrowserHosts(t *testing.T) {
	for _, h := range []string{"134744072", "0x8080808", "010.010.010.010", "8.526344", "evil\u3002com", "evil\uff0ecom", "evil\uff61com", "09", "4294967296", "127.16777216", "127.0.0.256", "1.2.3.4.5", "[nas]", "a_b", "foo bar", "a..lan", "bad:port", "::ffff:8.8.8.8"} {
		if Local(h) {
			t.Errorf("%q classified as local", h)
		}
	}
	for _, h := range []string{"2130706433", "0x7f000001", "0177.1", "127.1.", "192.168.1", "0x7f.0.1", "nas", "box\u3002lan"} {
		if !Local(h) {
			t.Errorf("%q classified as external", h)
		}
	}
}

func FuzzHost(f *testing.F) {
	for _, h := range []string{"134744072", "0x8080808", "0177.1", "evil\u3002com", "[::1]", "nas"} {
		f.Add(h)
	}
	f.Fuzz(func(t *testing.T, host string) {
		if Local(host) && Public(host) {
			t.Fatal("conflicting host classifications")
		}
	})
}
