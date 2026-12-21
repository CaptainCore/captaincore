package models

import "testing"

func TestProviderFor(t *testing.T) {
	kinstaSite := &Site{Provider: "kinsta"}

	cases := []struct {
		name string
		site *Site
		env  *Environment
		want string
	}{
		{"nil env falls back to site", kinstaSite, nil, "kinsta"},
		{"kinsta production", kinstaSite, &Environment{Environment: "Production"}, "kinsta"},
		{"own server overrides kinsta", kinstaSite, &Environment{Environment: "Development", ServerID: "2"}, "captaincore"},
		{"own server beats details.provider", kinstaSite, &Environment{Environment: "Development", ServerID: "2", Details: `{"provider":"custom"}`}, "captaincore"},
		{"custom external SSH overrides kinsta", kinstaSite, &Environment{Environment: "Realtime", Details: `{"provider":"custom","start":"plain"}`}, "custom"},
		{"trimmed lowercase provider", kinstaSite, &Environment{Environment: "Realtime", Details: `{"provider":"  Custom  "}`}, "custom"},
		{"blank details.provider falls back", kinstaSite, &Environment{Environment: "Staging", Details: `{"provider":""}`}, "kinsta"},
	}

	for _, c := range cases {
		if got := c.site.ProviderFor(c.env); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestFathomDisabledDetails(t *testing.T) {
	e1 := Environment{Details: `{"fathom":[],"fathom_disabled":true}`}
	if !e1.ParseDetails().FathomDisabled {
		t.Errorf("expected FathomDisabled=true")
	}
	e2 := Environment{Details: `{"fathom":[{"code":"ABCDEFGH","domain":"example.com"}]}`}
	if e2.ParseDetails().FathomDisabled {
		t.Errorf("expected FathomDisabled=false")
	}
}
