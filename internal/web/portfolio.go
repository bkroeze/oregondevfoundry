package web

import (
	"io/fs"
	"net/http"
	"path"
	"strings"

	"github.com/bkroeze/oregon-dev-foundry/internal/templates"
)

// Media fields stay empty until the final release and each asset is approved.
func circleThriceStory(public bool) *templates.Story {
	return &templates.Story{
		Slug: "circlethrice", Kind: templates.ClientEngagement, Public: public,
		Headline: "Circle Thrice: An astrology planner you can zoom out of.",
		Summary:  "Five ways to look at the same calendar, from a day to a year.",
		Role:     "Product strategy and software development",
		Sections: []templates.StorySection{
			{Question: "What needed to change?", Text: "Planning a day and planning a season are different questions. How do you give each the right amount of detail without making people start over?"},
			{Question: "What did we build?", Text: "The Codex gives you five ways to look at the same calendar. Start with the lunar detail for a day, or step back to the week, month, quarter, or year.", Media: []templates.StoryMedia{
				{ID: "codex", Heading: "The Codex across five timeframes", Stills: []templates.StoryStill{{ID: "day", Label: "Day"}, {ID: "week", Label: "Week"}, {ID: "month", Label: "Month", Lead: true}, {ID: "quarter", Label: "Quarter"}, {ID: "year", Label: "Year"}}},
			}},
			{Question: "How does it work?", Text: "Say you’re looking at one week. Open the Orrery to see where the planets are, then play that span to see what moves.", Media: []templates.StoryMedia{
				{ID: "orrery", Heading: "The Orrery controls", Stills: []templates.StoryStill{{ID: "wheel", Label: "Day wheel and controls"}, {ID: "months", Label: "Months on"}, {ID: "range", Label: "Month range and Play control"}}},
				{ID: "meridian", Heading: "Meridian range", Stills: []templates.StoryStill{{ID: "start", Label: "Range start"}, {ID: "middle", Label: "Range midpoint"}, {ID: "end", Label: "Range end"}}},
			}},
		},
	}
}

func (h Handler) publicStory() *templates.Story {
	story := h.portfolio
	if story == nil || !h.config.PortfolioEnabled || !story.Public {
		return nil
	}
	return story
}

func (h Handler) portfolioPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if h.publicStory() == nil {
		http.NotFound(w, r)
		return
	}
	h.renderComponent(w, r, http.StatusOK, templates.PortfolioPage(h.accountView(w, r)))
}

func (h Handler) workStory(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	story := h.publicStory()
	if story == nil || r.PathValue("slug") != story.Slug {
		http.NotFound(w, r)
		return
	}
	h.renderComponent(w, r, http.StatusOK, templates.StoryPage(*story, h.accountView(w, r)))
}

// Only media explicitly referenced by the published story can be served.
func (h Handler) workAsset(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	story := h.publicStory()
	if story == nil || r.PathValue("slug") != story.Slug {
		http.NotFound(w, r)
		return
	}
	requested := r.URL.Path
	if !storyHasAsset(story, requested) {
		http.NotFound(w, r)
		return
	}
	name := "static" + requested
	info, err := fs.Stat(h.portfolioAssets, name)
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	http.ServeFileFS(w, r, h.portfolioAssets, name)
}

func storyHasAsset(story *templates.Story, requested string) bool {
	prefix := "/assets/work/" + story.Slug + "/"
	if !strings.HasPrefix(requested, prefix) || path.Clean(requested) != requested || strings.Contains(strings.TrimPrefix(requested, prefix), "/") {
		return false
	}
	for _, section := range story.Sections {
		for _, group := range section.Media {
			for _, still := range templates.AvailableStills(group.Stills) {
				if still.URL == requested {
					return true
				}
			}
			if group.VideoReady() && (group.Video.URL == requested || group.Video.Poster == requested) {
				return true
			}
		}
	}
	return false
}
