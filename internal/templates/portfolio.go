package templates

// Story separates the kind of work from its publication status. Only public
// stories are handed to templates or used to authorize asset requests.
type Story struct {
	Slug, Headline, Summary, Role string
	Kind                          StoryKind
	Public                        bool
	Sections                      []StorySection
	Codex, Orrery, Meridian       []StoryStill
	Video                         *StoryVideo
	Quote                         *StoryQuote
	Links                         []StoryLink
}

type StoryKind string

const (
	OwnedProduct     StoryKind = "product"
	ClientEngagement StoryKind = "engagement"
)

type StorySection struct{ Question, Text string }
type StoryStill struct {
	ID, Label, URL, Alt, Caption string
	Public                       bool
}
type StoryVideo struct {
	URL, Poster, Transcript string
	Public                  bool
}
type StoryQuote struct {
	Approved                        bool
	Paragraphs                      [2]string
	Attribution, Role, Organization string
}
type StoryLink struct {
	Label, URL string
	Public     bool
}

func (q *StoryQuote) Complete() bool {
	return q != nil && q.Approved && q.Paragraphs[0] != "" && q.Paragraphs[1] != "" && q.Attribution != "" && q.Organization != ""
}

func AvailableStills(stills []StoryStill) []StoryStill {
	var available []StoryStill
	for _, still := range stills {
		if still.Public && still.URL != "" && still.Alt != "" && still.Caption != "" {
			available = append(available, still)
		}
	}
	return available
}

func (v *StoryVideo) Available() bool {
	return v != nil && v.Public && v.URL != "" && v.Poster != "" && v.Transcript != ""
}
