package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bkroeze/oregon-dev-foundry/internal/commerce"
	"github.com/bkroeze/oregon-dev-foundry/internal/config"
	"github.com/bkroeze/oregon-dev-foundry/internal/templates"
)

// The approved Portfolio plan requires the navigation and landing to share the story's publication gate.
func TestPortfolioLandingPublication(t *testing.T) {
	users := testStore(t)
	store, err := commerce.New(users.DB())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		enabled bool
		story   *templates.Story
		visible bool
	}{
		{"disabled", false, circleThriceStory(true), false},
		{"enabled", true, circleThriceStory(true), true},
		{"missing", true, nil, false},
		{"unpublished", true, circleThriceStory(false), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHandlerWithPortfolio(config.Config{PortfolioEnabled: tc.enabled, ServicesEnabled: true}, &fakeSender{}, fakeVerifier{}, users, store, nil, nil, tc.story, nil)
			request := func(path string) *httptest.ResponseRecorder {
				out := httptest.NewRecorder()
				h.ServeHTTP(out, httptest.NewRequest(http.MethodGet, path, nil))
				return out
			}
			home := request("/")
			if home.Code != http.StatusOK {
				t.Fatalf("home: %d", home.Code)
			}
			nav, ok := strings.CutPrefix(strings.SplitN(home.Body.String(), `</nav>`, 2)[0], strings.SplitN(home.Body.String(), `<nav id="site-nav"`, 2)[0])
			if !ok {
				t.Fatal("navigation missing")
			}
			links := []string{`href="/services"`, `href="/#work"`, `href="/#process"`, `href="/#about"`, `href="/#contact"`}
			if tc.visible {
				links = []string{`href="/services"`, `href="/#work"`, `href="/#process"`, `href="/portfolio"`, `href="/#about"`, `href="/#contact"`}
			}
			if strings.Contains(nav, `href="/portfolio"`) != tc.visible {
				t.Fatalf("portfolio visibility in %s", nav)
			}
			for _, link := range links {
				i := strings.Index(nav, link)
				if i < 0 {
					t.Fatalf("missing or out of order %s", link)
				}
				nav = nav[i+len(link):]
			}
			landing := request("/portfolio")
			want := http.StatusNotFound
			if tc.visible {
				want = http.StatusOK
			}
			if landing.Code != want || landing.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("landing status=%d cache=%q", landing.Code, landing.Header().Get("Cache-Control"))
			}
			if tc.visible {
				for _, content := range []string{"<h1>Portfolio</h1>", "Client engagement", "<h2>Circle Thrice</h2>", "How do you plan a day without losing sight of the year?", `href="/work/circlethrice"`, "Read the Circle Thrice story"} {
					if !strings.Contains(landing.Body.String(), content) {
						t.Errorf("landing missing %q", content)
					}
				}
				if story := request("/work/circlethrice"); story.Code != http.StatusOK || !strings.Contains(story.Body.String(), `href="/#work"`) {
					t.Errorf("story status=%d or back link missing", story.Code)
				}
			}
		})
	}
}
