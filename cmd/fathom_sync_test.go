package cmd

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"github.com/CaptainCore/captaincore/config"
)

func TestParseFathomRepair(t *testing.T) {
	tests := []struct {
		name      string
		resp      string
		wantOK    bool
		wantCount int
		wantSub   string
	}{
		{
			name:   "no fathom_repair key",
			resp:   `{"response":"Completed sync-data"}`,
			wantOK: false,
		},
		{
			name:   "null fathom_repair",
			resp:   `{"response":"Completed sync-data","fathom_repair":null}`,
			wantOK: false,
		},
		{
			name:      "empty array clears staging leak",
			resp:      `{"response":"Completed sync-data","fathom_repair":[]}`,
			wantOK:    true,
			wantCount: 0,
			wantSub:   `[]`,
		},
		{
			name:      "single production entry",
			resp:      `{"response":"Completed sync-data","fathom_repair":[{"code":"ABCD1234","domain":"example.com"}]}`,
			wantOK:    true,
			wantCount: 1,
			wantSub:   `"ABCD1234"`,
		},
		{
			name:      "multisite entries",
			resp:      `{"fathom_repair":[{"code":"AAAA1111","domain":"one.example.com"},{"code":"BBBB2222","domain":"two.example.com"}]}`,
			wantOK:    true,
			wantCount: 2,
			wantSub:   `"BBBB2222"`,
		},
		{
			name:   "invalid json",
			resp:   `not json`,
			wantOK: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, count, ok := parseFathomRepair([]byte(tc.resp))
			if ok != tc.wantOK {
				t.Fatalf("parseFathomRepair() ok = %v, want %v (got=%q)", ok, tc.wantOK, got)
			}
			if !ok {
				return
			}
			if count != tc.wantCount {
				t.Fatalf("count = %d, want %d", count, tc.wantCount)
			}
			if tc.wantSub != "" && !strings.Contains(got, tc.wantSub) {
				t.Fatalf("payload %q does not contain %q", got, tc.wantSub)
			}
		})
	}
}

func TestBuildFathomArguments(t *testing.T) {
	captain := &config.CaptainConfig{
		Vars: map[string]json.RawMessage{
			"captaincore_tracker_url":         json.RawMessage(`"https://cdn.usefathom.com/script.js"`),
			"captaincore_branding_author":     json.RawMessage(`"CaptainCore"`),
			"captaincore_branding_author_uri": json.RawMessage(`"https://captaincore.io"`),
			"captaincore_branding_slug":       json.RawMessage(`"captaincore"`),
		},
	}
	payload := `[{"code":"ABCD1234","domain":"example.com"}]`
	b64 := buildFathomArguments(payload, captain)
	decoded, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatalf("failed to decode base64: %v", err)
	}
	s := string(decoded)
	if !strings.Contains(s, "id="+payload+"\n") {
		t.Fatalf("expected id=%s line in decoded arguments, got:\n%s", payload, s)
	}
}
