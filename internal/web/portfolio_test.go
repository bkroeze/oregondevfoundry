package web

import (
	"bytes"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/bkroeze/oregon-dev-foundry/internal/commerce"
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
		if shown := strings.Contains(home.Body.String(), `href="/work/circlethrice"`); shown != enabled {
			t.Fatalf("enabled=%v home link=%v", enabled, shown)
		}
		story := request("/work/circlethrice")
		want := http.StatusNotFound
		if enabled {
			want = http.StatusOK
		}
		if story.Code != want || story.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("enabled=%v story status=%d cache=%q", enabled, story.Code, story.Header().Get("Cache-Control"))
		}
		for _, path := range []string{"/work/not-a-story", "/assets/work/circlethrice/month.webp", "/assets/work/other/month.webp"} {
			out := request(path)
			if out.Code != http.StatusNotFound || out.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("%s status=%d cache=%q", path, out.Code, out.Header().Get("Cache-Control"))
			}
		}
		if enabled {
			body := story.Body.String()
			for _, content := range []string{"What needed to change?", "What did we build?", "How does it work?", `href="/#work"`, `href="/#contact"`} {
				if !strings.Contains(body, content) {
					t.Errorf("missing %q", content)
				}
			}
			if strings.Contains(body, "Client testimonial") || strings.Contains(body, "<video") || strings.Contains(body, "<img") {
				t.Error("unapproved material appeared")
			}
		}
	}
}

func portfolioFixture(t *testing.T) (*templates.Story, fs.FS) {
	t.Helper()
	story := circleThriceStory(true)
	makeStill := func(id, label string) templates.StoryStill {
		return templates.StoryStill{Public: true, ID: id, Label: label, URL: "/assets/work/circlethrice/" + id + ".png", Alt: "Local example " + label, Caption: "Local example: " + label, Date: "2026-01-01", Width: 720, Height: 720}
	}
	codex := &story.Sections[1].Media[0]
	codex.Stills = []templates.StoryStill{makeStill("day", "Day"), makeStill("week", "Week")}
	rangeMedia := &story.Sections[2].Media[1]
	rangeMedia.Stills = []templates.StoryStill{makeStill("start", "Range start"), makeStill("middle", "Range midpoint"), makeStill("end", "Range end")}
	rangeMedia.Stills[1].Date = "2026-01-15"
	rangeMedia.Stills[2].Date = "2026-01-31"
	rangeMedia.Video = &templates.StoryVideo{Public: true, URL: "/assets/work/circlethrice/range.mp4", Poster: "/assets/work/circlethrice/start.png", Transcript: "The range shows positions changing."}
	story.Quote = &templates.StoryQuote{Approved: true, Paragraphs: [2]string{"Planning a day and planning a season are different questions.", "The Codex gives you five ways to look at the same calendar."}, Attribution: "Example attribution", Organization: "Example organization"}
	files := fstest.MapFS{}
	for _, name := range []string{"day", "week", "start", "middle", "end", "unreferenced"} {
		files["static/assets/work/circlethrice/"+name+".png"] = &fstest.MapFile{Data: []byte("fixture image " + name)}
	}
	files["static/assets/work/circlethrice/range.mp4"] = &fstest.MapFile{Data: []byte("fixture video range")}

	return story, files
}

// OREG-12: only approved assets are available while the story is public.
func TestPortfolioAssetAllowlist(t *testing.T) {
	story, files := portfolioFixture(t)
	users := testStore(t)
	store, err := commerce.New(users.DB())
	if err != nil {
		t.Fatal(err)
	}
	handler := func(enabled bool) http.Handler {
		return newHandlerWithPortfolio(config.Config{PortfolioEnabled: enabled}, &fakeSender{}, fakeVerifier{}, users, store, nil, nil, story, files)
	}
	active := handler(true)
	request := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		out := httptest.NewRecorder()
		active.ServeHTTP(out, httptest.NewRequest(http.MethodGet, path, nil))
		return out
	}
	for _, item := range []struct{ path, body string }{{"/assets/work/circlethrice/day.png", "fixture image day"}, {"/assets/work/circlethrice/range.mp4", "fixture video range"}} {
		path := item.path
		out := request(path)
		if out.Code != http.StatusOK || out.Body.String() != item.body || out.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: status=%d bytes=%d cache=%q", path, out.Code, out.Body.Len(), out.Header().Get("Cache-Control"))
		}
	}
	story.Sections[1].Media[0].Stills = append(story.Sections[1].Media[0].Stills, templates.StoryStill{ID: "missing", URL: "/assets/work/circlethrice/missing.png", Alt: "Missing image", Caption: "Missing image", Public: true, Width: 720, Height: 720})
	if out := request("/assets/work/circlethrice/missing.png"); out.Code != http.StatusNotFound || out.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("missing referenced file: status=%d cache=%q", out.Code, out.Header().Get("Cache-Control"))
	}
	if out := request("/assets/work/circlethrice/unreferenced.png"); out.Code != http.StatusNotFound {
		t.Fatalf("unreferenced status=%d", out.Code)
	}
	story.Sections[2].Media[1].Stills[1].Date = ""
	if out := request("/assets/work/circlethrice/range.mp4"); out.Code != http.StatusNotFound {
		t.Fatalf("movie without dated stills status=%d", out.Code)
	}
	story.Sections[2].Media[1].Stills[1].Date = "2026-01-15"
	story.Sections[2].Media[1].Stills[1].Public = false
	if out := request("/assets/work/circlethrice/range.mp4"); out.Code != http.StatusNotFound {
		t.Fatalf("movie without stills status=%d", out.Code)
	}
	active = handler(false)
	if out := request("/assets/work/circlethrice/day.png"); out.Code != http.StatusNotFound || out.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("disabled: status=%d cache=%q", out.Code, out.Header().Get("Cache-Control"))
	}
}

// OREG-12: approved media and a complete quote retain a static alternative.
func TestPortfolioMediaAndQuoteRendering(t *testing.T) {
	story, _ := portfolioFixture(t)
	story.Kind = templates.OwnedProduct
	var home bytes.Buffer
	if err := templates.Page(templates.ContactFormData{}, templates.AccountView{}, false, story).Render(t.Context(), &home); err != nil {
		t.Fatal(err)
	}
	product, engagement := strings.SplitN(home.String(), "B / Engagements", 2)[0], strings.SplitN(home.String(), "B / Engagements", 2)[1]
	if !strings.Contains(product, `href="/work/circlethrice"`) || strings.Contains(engagement, `href="/work/circlethrice"`) {
		t.Error("owned story not in Products lane")
	}
	render := func() string {
		t.Helper()
		var out bytes.Buffer
		if err := templates.StoryPage(*story, templates.AccountView{}).Render(t.Context(), &out); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	body := render()
	if !strings.Contains(body, `<p class="kicker">Owned product</p>`) {
		t.Error("owned product label missing")
	}
	story.Kind = templates.ClientEngagement
	for _, part := range []string{`alt="Local example Day"`, `href="#codex-week"`, `href="#codex-day"`, `width="720" height="720"`, `preload="none"`, `data-video-src="/assets/work/circlethrice/range.mp4"`, `<blockquote><p>Planning a day and planning a season are different questions.</p><p>The Codex gives you five ways to look at the same calendar.</p></blockquote>`} {
		if !strings.Contains(body, part) {
			t.Errorf("render missing %q", part)
		}
	}
	_, quote, ok := strings.Cut(body, `aria-label="Client testimonial"`)
	if !ok {
		t.Fatal("testimonial section missing")
	}
	quote, _, _ = strings.Cut(quote, "</figure>")
	if !strings.Contains(quote, "<cite>Example attribution</cite>") {
		t.Error("testimonial attribution missing")
	}
	_, video, ok := strings.Cut(body, "<video")
	if !ok {
		t.Fatal("video missing")
	}
	video, _, _ = strings.Cut(video, "</video>")
	if strings.Contains(video, `src=`) || strings.Contains(video, "<source") {
		t.Error("video source was attached before play")
	}
	story.Quote.Approved = false
	story.Sections[2].Media[1].Stills[1].Public = false
	story.Sections[1].Media[0].Stills[0].Public = false
	body = render()
	if strings.Contains(body, "Client testimonial") || strings.Contains(body, "<video") || strings.Contains(body, `alt="Local example Day"`) {
		t.Error("unapproved material rendered")
	}
	story.Quote.Approved = true
	story.Quote.Paragraphs[1] = ""
	if strings.Contains(render(), "Client testimonial") {
		t.Error("incomplete quote rendered")
	}
}
