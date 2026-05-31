package pinterest

import (
	"fmt"
	"net/url"
	"strings"
)

// ParseTarget turns user input (a Pinterest URL, a pin.it shortlink, or a bare
// search phrase) into a normalized Target. pin.it shortlinks come back as a Pin
// target with an empty PinID; the engine resolves them at run time.
func ParseTarget(input string) (Target, error) {
	in := strings.TrimSpace(input)
	if in == "" {
		return Target{}, fmt.Errorf("empty input")
	}

	// No host that looks like Pinterest → treat the text as a search query.
	if !strings.Contains(in, "pinterest.") && !strings.Contains(in, "pin.it") && !strings.HasPrefix(in, "http") {
		return Target{Kind: TargetSearch, Query: in, Raw: in, Label: "Search: " + in}, nil
	}

	u, err := url.Parse(ensureScheme(in))
	if err != nil {
		return Target{}, fmt.Errorf("invalid URL %q: %w", in, err)
	}

	host := strings.ToLower(u.Host)
	if strings.Contains(host, "pin.it") {
		// Shortlink: real id is only known after following the redirect.
		return Target{Kind: TargetPin, Raw: in, Label: "Pin (shortlink)"}, nil
	}

	if strings.HasPrefix(u.Path, "/search") {
		q := u.Query().Get("q")
		return Target{Kind: TargetSearch, Query: q, Raw: in, Label: "Search: " + q}, nil
	}

	parts := splitPath(u.Path)
	switch {
	case len(parts) >= 2 && parts[0] == "pin":
		return Target{Kind: TargetPin, PinID: parts[1], Raw: in, Label: "Pin " + parts[1]}, nil
	case len(parts) == 1:
		return Target{Kind: TargetProfile, Username: parts[0], Raw: in, Label: "Profile: " + parts[0]}, nil
	case len(parts) >= 2:
		if parts[1] == "_saved" || parts[1] == "_created" {
			return Target{Kind: TargetProfile, Username: parts[0], Raw: in, Label: "Profile: " + parts[0]}, nil
		}
		return Target{Kind: TargetBoard, Username: parts[0], BoardSlug: parts[1], Raw: in, Label: parts[0] + "/" + parts[1]}, nil
	}
	return Target{}, fmt.Errorf("unrecognized Pinterest URL: %s", in)
}

func ensureScheme(s string) string {
	if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
		return s
	}
	return "https://" + s
}

func splitPath(p string) []string {
	var out []string
	for _, seg := range strings.Split(p, "/") {
		if seg != "" {
			out = append(out, seg)
		}
	}
	return out
}
