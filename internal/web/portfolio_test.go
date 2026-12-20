package web

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bkroeze/oregon-dev-foundry/internal/config"
	"github.com/bkroeze/oregon-dev-foundry/internal/templates"
)

// OREG-12: the engagement is invisible and its routes are dark by default.
func TestPortfolioPublicationGate(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		h := NewHandler(config.Config{PortfolioEnabled: enabled}, &fakeSender{}, fakeVerifier{}, testStore(t))
		request := func(path string) *httptest.ResponseRecorder {
			t.Helper()
			out := httptest.NewRecorder()
			h.ServeHTTP(out, httptest.NewRequest(http.MethodGet, path, nil))
			return out
		}
		home := request("/")
		if home.Code != http.StatusOK {
			t.Fatalf("home: %d", home.Code)
		}
		shown := strings.Contains(home.Body.String(), `href="/work/circlethrice"`)
		if shown != enabled {
			t.Fatalf("enabled=%v home link=%v", enabled, shown)
		}
		story := request("/work/circlethrice")
		want := http.StatusNotFound
		if enabled {
			want = http.StatusOK
		}
		if story.Code != want {
			t.Fatalf("enabled=%v story status=%d want=%d", enabled, story.Code, want)
		}
		for _, path := range []string{"/work/not-a-story", "/assets/work/circlethrice/month.webp", "/assets/work/other/month.webp"} {
			if out := request(path); out.Code != http.StatusNotFound {
				t.Fatalf("enabled=%v %s status=%d", enabled, path, out.Code)
			}
		}
		if enabled {
			body := story.Body.String()
			for _, content := range []string{"What needed to change?", "What did we build?", "How does it work?", `href="/#work"`, `href="/#contact"`} {
				if !strings.Contains(body, content) {
					t.Errorf("story missing %q", content)
				}
			}
			if strings.Contains(body, "Client testimonial") || strings.Contains(body, "<video") || strings.Contains(body, "<img") {
				t.Error("unapproved quote or media appeared")
			}
		}
	}
}

// OREG-12: approved media and a complete two-paragraph quote have accessible static equivalents.
func TestPortfolioMediaAndQuoteRendering(t *testing.T) {
	story := circleThriceStory(true)
	story.Codex[0] = templates.StoryStill{Public: true, ID: "day", Label: "Day", URL: "/assets/work/circlethrice/day.webp", Alt: "Codex day with lunar detail", Caption: "One day: what is happening now?"}
	story.Codex[1] = templates.StoryStill{Public: true, ID: "week", Label: "Week", URL: "/assets/work/circlethrice/week.webp", Alt: "Codex week with seven days", Caption: "One week: see the rhythm across seven days."}
	story.Video = &templates.StoryVideo{Public: true, URL: "/assets/work/circlethrice/range.mp4", Poster: "/assets/work/circlethrice/start.webp", Transcript: "The planets move across the selected month."}
	story.Quote = &templates.StoryQuote{Approved: true, Paragraphs: [2]string{"Planning a day and planning a season are different questions.", "The Codex gives you five ways to look at the same calendar."}, Attribution: "Oregon Dev Foundry", Organization: "Circle Thrice"}
	var out bytes.Buffer
	if err := templates.StoryPage(*story, templates.AccountView{}).Render(t.Context(), &out); err != nil {
		t.Fatal(err)
	}
	body := out.String()
	for _, part := range []string{`alt="Codex day with lunar detail"`, `href="#codex-week"`, `href="#codex-day"`, `preload="none"`, `data-video-src="/assets/work/circlethrice/range.mp4"`, `<blockquote><p>Planning a day and planning a season are different questions.</p><p>The Codex gives you five ways to look at the same calendar.</p></blockquote>`, "Oregon Dev Foundry"} {
		if !strings.Contains(body, part) {
			t.Errorf("render missing %q", part)
		}
	}
	videoTag := strings.SplitN(strings.SplitN(body, "<video", 2)[1], ">", 2)[0]
	if strings.Contains(videoTag, `src=`) {
		t.Error("video source was attached before play")
	}
	story.Quote.Approved = false
	story.Video.Public = false
	story.Codex[0].Public = false
	out.Reset()
	if err := templates.StoryPage(*story, templates.AccountView{}).Render(t.Context(), &out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "Client testimonial") || strings.Contains(out.String(), "<video") || strings.Contains(out.String(), `alt="Codex day with lunar detail"`) {
		t.Error("unapproved material rendered")
	}
	story.Quote.Approved = true
	story.Quote.Paragraphs[1] = ""
	out.Reset()
	if err := templates.StoryPage(*story, templates.AccountView{}).Render(t.Context(), &out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "Client testimonial") {
		t.Error("incomplete quote rendered")
	}
}

func TestPortfolioAssetAllowlist(t *testing.T) {
	story := circleThriceStory(true)
	story.Codex[0] = templates.StoryStill{Public: true, URL: "/assets/work/circlethrice/day.webp", Alt: "Codex day", Caption: "One day"}
	if len(story.Codex) != 5 || len(story.Orrery) != 3 || len(story.Meridian) != 3 {
		t.Fatal("expected the approved Codex, Orrery, and Meridian slots")
	}
	for _, tc := range []struct {
		path string
		want bool
	}{
		{"/assets/work/circlethrice/day.webp", true},
		{"/assets/work/circlethrice/week.webp", false},
		{"/assets/work/circlethrice/../testimonials/circle-thrice.png", false},
		{"/assets/work/other/day.webp", false},
	} {
		if got := storyHasAsset(story, tc.path); got != tc.want {
			t.Errorf("%q = %v, want %v", tc.path, got, tc.want)
		}
	}
}
