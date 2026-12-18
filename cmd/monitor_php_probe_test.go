package cmd

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestBuildPHPProbeURL(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"https://example.com", "https://example.com/wp-admin/admin-ajax.php?action=captaincore_ping"},
		{"https://example.com/", "https://example.com/wp-admin/admin-ajax.php?action=captaincore_ping"},
		{"https://example.com/blog/", "https://example.com/blog/wp-admin/admin-ajax.php?action=captaincore_ping"},
		{"https://example.com/?foo=bar#top", "https://example.com/wp-admin/admin-ajax.php?action=captaincore_ping"},
	}
	for _, tc := range cases {
		if got := buildPHPProbeURL(tc.in); got != tc.want {
			t.Errorf("buildPHPProbeURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestMonitorCheckPHPProbe(t *testing.T) {
	t.Run("fast-path helper 200 ok", func(t *testing.T) {
		var gotHeader, gotAction string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotHeader = r.Header.Get("X-CaptainCore-Probe")
			gotAction = r.URL.Query().Get("action")
			w.Header().Set("X-CaptainCore-Ping", "ok")
			w.WriteHeader(200)
			_, _ = w.Write([]byte("ok"))
		}))
		defer srv.Close()

		res := monitorCheckPHPProbe(srv.URL, "site1", 5*time.Second, srv.Client().Transport.(*http.Transport))
		if gotHeader != "1" || gotAction != "captaincore_ping" {
			t.Fatalf("unexpected probe request: header=%q action=%q", gotHeader, gotAction)
		}
		if res.HTTPCode != "200" || res.Error != "" {
			t.Fatalf("expected healthy 200, got %+v", res)
		}
	})

	t.Run("legacy admin-ajax 400 passes", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(400)
			_, _ = w.Write([]byte("0"))
		}))
		defer srv.Close()

		res := monitorCheckPHPProbe(srv.URL, "legacy", 5*time.Second, srv.Client().Transport.(*http.Transport))
		if res.HTTPCode != "200" || res.Error != "" {
			t.Fatalf("expected 400 admin-ajax to pass, got %+v", res)
		}
	})

	t.Run("403/404 blocked admin-ajax skips without false alert", func(t *testing.T) {
		for _, code := range []int{401, 403, 404, 405} {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(code)
			}))
			res := monitorCheckPHPProbe(srv.URL, "blocked", 5*time.Second, srv.Client().Transport.(*http.Transport))
			srv.Close()
			if res.HTTPCode != "200" || res.Error != "" {
				t.Errorf("HTTP %d should not false-alert, got %+v", code, res)
			}
		}
	})

	t.Run("5xx fails with php probe metadata", func(t *testing.T) {
		for _, code := range []int{500, 502, 503, 504} {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(code)
			}))
			res := monitorCheckPHPProbe(srv.URL, "broken", 5*time.Second, srv.Client().Transport.(*http.Transport))
			srv.Close()
			wantCode := fmt.Sprintf("%d", code)
			if res.HTTPCode != wantCode || res.ProbeType != "php" || !strings.HasPrefix(res.Error, "PHP probe failed (homepage cached 200):") {
				t.Errorf("HTTP %d unexpected result: %+v", code, res)
			}
			if res.URL != srv.URL {
				t.Errorf("URL should stay homeURL %q, got %q", srv.URL, res.URL)
			}
		}
	})

	t.Run("timeout fails with 000", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(300 * time.Millisecond)
			w.WriteHeader(200)
		}))
		defer srv.Close()

		res := monitorCheckPHPProbe(srv.URL, "slow", 80*time.Millisecond, srv.Client().Transport.(*http.Transport))
		if res.HTTPCode != "000" || res.ProbeType != "php" || !strings.Contains(res.Error, "PHP probe failed") {
			t.Fatalf("expected 000 timeout failure, got %+v", res)
		}
	})
}

func TestSelectPHPProbeTargets(t *testing.T) {
	all := []MonitorCheckResult{
		{URL: "https://a.example", Name: "alpha", HTTPCode: "200", HTMLValid: "true"},
		{URL: "https://b.example", Name: "bravo", HTTPCode: "200", HTMLValid: "true"},
		{URL: "https://c.example", Name: "charlie", HTTPCode: "200", HTMLValid: "true"},
		{URL: "https://d.example", Name: "delta", HTTPCode: "502", HTMLValid: "false"},
		{URL: "https://e.example", Name: "echo", HTTPCode: "200", HTMLValid: "true"},
		{URL: "https://f.example", Name: "foxtrot", HTTPCode: "200", HTMLValid: "true"},
	}

	t.Run("slices cover every passing site once across full cycle", func(t *testing.T) {
		seen := map[string]int{}
		base := time.Unix(0, 0)
		for slot := 0; slot < 6; slot++ {
			targets := selectPHPProbeTargets(all, nil, true, 6, base.Add(time.Duration(slot*5)*time.Minute))
			for _, entry := range targets {
				name := strings.SplitN(entry, ",", 2)[1]
				seen[name]++
			}
		}
		if seen["delta"] != 0 {
			t.Errorf("failing homepage site delta should not be PHP-probed, got %d", seen["delta"])
		}
		for _, name := range []string{"alpha", "bravo", "charlie", "echo", "foxtrot"} {
			if seen[name] != 1 {
				t.Errorf("site %s probed %d times across 6 slots, want 1", name, seen[name])
			}
		}
	})

	t.Run("existing failing sites are always re-probed", func(t *testing.T) {
		existing := map[string]bool{"alpha": true}
		base := time.Unix(0, 0)
		for slot := 0; slot < 6; slot++ {
			targets := selectPHPProbeTargets(all, existing, true, 6, base.Add(time.Duration(slot*5)*time.Minute))
			found := false
			for _, entry := range targets {
				if strings.HasSuffix(entry, ",alpha") {
					found = true
				}
			}
			if !found {
				t.Errorf("existing failing site alpha missing in slot %d", slot)
			}
		}
	})

	t.Run("non-target single site run probes all passing sites", func(t *testing.T) {
		targets := selectPHPProbeTargets(all, nil, false, 6, time.Now())
		if len(targets) != 5 {
			t.Errorf("got %d targets, want 5", len(targets))
		}
	})

	t.Run("slices 0 disables probing", func(t *testing.T) {
		if targets := selectPHPProbeTargets(all, map[string]bool{"alpha": true}, false, 0, time.Now()); len(targets) != 0 {
			t.Errorf("expected 0 targets when slices=0, got %v", targets)
		}
	})
}
