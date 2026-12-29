package catalog

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func useRegistry(t *testing.T, h http.HandlerFunc) {
	t.Helper()
	srv := httptest.NewServer(h)
	old := registryIndexURL
	registryIndexURL, extCached, extNext = srv.URL, nil, time.Time{}
	t.Cleanup(func() {
		srv.Close()
		registryIndexURL, extCached, extNext = old, nil, time.Time{}
	})
}

func TestExtensionKinds(t *testing.T) {
	useRegistry(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`{"packages":[
			{"name":"a","tags":["ui","components"]},
			{"name":"b","tags":["Icons"]},
			{"name":"c","tags":["misc"]}]}`))
	})
	kinds := ExtensionKinds()
	if len(kinds) != 2 || kinds[0].Name != "components" || kinds[1].Name != "icons" || kinds[1].Count != 1 {
		t.Fatalf("kinds = %+v", kinds)
	}
	if got := FilterExtensions("misc", ""); len(got) != 1 || got[0].Kind() != "" {
		t.Errorf("search by tag = %+v", got)
	}
}

func TestExtensionsAsksADownRegistryOnce(t *testing.T) {
	calls := 0
	useRegistry(t, func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(http.StatusBadGateway)
	})
	for range 5 {
		if got := Extensions(); len(got) != len(fallbackExtensions) {
			t.Fatalf("fallback = %+v", got)
		}
	}
	if calls != 1 {
		t.Errorf("asked the registry %d times, want 1", calls)
	}
}

func TestExtensionHomepageAndCoverHelpers(t *testing.T) {
	// 1. Custom homepage & video cover
	extVid := Extension{
		Name:     "charts",
		Repo:     "https://github.com/acme/charts",
		Homepage: "https://charts.example.com",
		Cover:    "https://charts.example.com/demo.webm?v=1",
	}
	if got := extVid.URL(); got != "https://charts.example.com" {
		t.Errorf("URL() = %q, want homepage", got)
	}
	if !extVid.CoverIsVideo() {
		t.Errorf("expected CoverIsVideo() == true for .webm")
	}
	if extVid.HasBuiltInArt() {
		t.Errorf("expected HasBuiltInArt() == false for charts")
	}

	// 2. Fallback to repo when homepage is missing or non-https
	extFallback := Extension{
		Name:     "forms",
		Repo:     "https://github.com/acme/forms",
		Homepage: "javascript:alert(1)",
		Cover:    "http://insecure.example.com/cover.png",
	}
	if got := extFallback.URL(); got != "https://github.com/acme/forms" {
		t.Errorf("URL() = %q, want repo fallback", got)
	}
	if got := extFallback.CoverURL(); got != "" {
		t.Errorf("CoverURL() = %q, want empty for non-https URL", got)
	}

	// 3. Existing published extensions preserve built-in art unless cover is explicitly set
	legacy := Extension{Name: "vexui", Repo: "https://github.com/Nehonix-Team/VexUI"}
	if !legacy.HasBuiltInArt() {
		t.Errorf("expected HasBuiltInArt() == true for vexui without explicit cover")
	}
	legacyWithCover := Extension{Name: "vexui", Repo: "https://github.com/Nehonix-Team/VexUI", Cover: "https://vexui.nehonix.com/cover.png"}
	if legacyWithCover.HasBuiltInArt() {
		t.Errorf("expected HasBuiltInArt() == false when explicit cover is set")
	}
}
