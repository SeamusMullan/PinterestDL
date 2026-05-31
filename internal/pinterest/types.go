// Package pinterest talks to Pinterest's internal "resource" API (used by the
// website) and its public CDN to enumerate pins and their full-resolution media.
// It also contains the official v5 REST API client (see api.go).
package pinterest

// MediaType distinguishes images from videos.
type MediaType string

const (
	MediaImage MediaType = "image"
	MediaVideo MediaType = "video"
)

// Media is one downloadable file belonging to a pin. A pin usually has one, but
// carousels and story pins can have several.
type Media struct {
	URL    string    `json:"url"`
	Type   MediaType `json:"type"`
	Width  int       `json:"width"`
	Height int       `json:"height"`
	Ext    string    `json:"ext"`
}

// Pin is a single Pinterest pin together with its best available media.
type Pin struct {
	ID            string  `json:"id"`
	Title         string  `json:"title"`
	Description   string  `json:"description"`
	Link          string  `json:"link"` // outbound source link
	BoardName     string  `json:"boardName"`
	Owner         string  `json:"owner"`
	DominantColor string  `json:"dominantColor"`
	Thumb         string  `json:"thumb"` // small preview URL for the UI
	Media         []Media `json:"media"`
}

// Board is a Pinterest board summary.
type Board struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Slug     string `json:"slug"`
	URL      string `json:"url"`
	Owner    string `json:"owner"`
	PinCount int    `json:"pinCount"`
}

// TargetKind is the type of thing the user asked to download.
type TargetKind string

const (
	TargetBoard   TargetKind = "board"
	TargetProfile TargetKind = "profile"
	TargetPin     TargetKind = "pin"
	TargetSearch  TargetKind = "search"
)

// Target is a parsed, normalized download request.
type Target struct {
	Kind      TargetKind `json:"kind"`
	Username  string     `json:"username"`
	BoardSlug string     `json:"boardSlug"`
	PinID     string     `json:"pinId"`
	Query     string     `json:"query"`
	Raw       string     `json:"raw"`
	Label     string     `json:"label"`
}
