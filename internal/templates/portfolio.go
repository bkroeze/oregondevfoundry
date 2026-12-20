package templates

// Story separates the kind of work from its publication status. Only public
// stories are handed to templates or used to authorize asset requests.
type Story struct {
	Slug, Headline, Summary, Role string
	Kind                          StoryKind
	Public                        bool
	Sections                      []StorySection
	Quote                         *StoryQuote
	Links                         []StoryLink
}

type StoryKind string

const (
	OwnedProduct     StoryKind = "product"
	ClientEngagement StoryKind = "engagement"
)

type StorySection struct {
	Question, Text string
	Media          []StoryMedia
}
type StoryMedia struct {
	ID, Heading string
	Stills      []StoryStill
	Video       *StoryVideo
}
type StoryStill struct {
	ID, Label, URL, Alt, Caption, Date string
	Public                             bool
	Lead                               bool
	Width, Height                      int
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
		if still.Public && still.URL != "" && still.Alt != "" && still.Caption != "" && still.Width > 0 && still.Height > 0 {
			available = append(available, still)
		}
	}
	return available
}

func (m StoryMedia) VideoReady() bool {
	v := m.Video
	if v == nil || !v.Public || v.URL == "" || v.Poster == "" || v.Transcript == "" {
		return false
	}
	found := map[string]bool{}
	for _, still := range AvailableStills(m.Stills) {
		if still.Date != "" {
			found[still.ID] = true
		}
	}
	return found["start"] && found["middle"] && found["end"]
}

func (s Story) KindLabel() string {
	if s.Kind == OwnedProduct {
		return "Owned product"
	}
	return "Client engagement"
}

func (s Story) HasVideo() bool {
	for _, section := range s.Sections {
		for _, media := range section.Media {
			if media.VideoReady() {
				return true
			}
		}
	}
	return false
}
