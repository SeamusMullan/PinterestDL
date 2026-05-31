package pinterest

import (
	"net/url"
	"path"
	"strings"

	"github.com/tidwall/gjson"
)

// pinsFromResource extracts pins from a /resource/.../get/ JSON response. The
// payload is either an array (board/profile feeds), an object with a "results"
// array (search), or a single object (a single pin).
func pinsFromResource(root gjson.Result) []Pin {
	data := root.Get("resource_response.data")
	var pins []Pin
	add := func(n gjson.Result) {
		if p, ok := pinFromNode(n); ok {
			pins = append(pins, p)
		}
	}
	switch {
	case data.IsArray():
		data.ForEach(func(_, v gjson.Result) bool { add(v); return true })
	case data.Get("results").IsArray():
		data.Get("results").ForEach(func(_, v gjson.Result) bool { add(v); return true })
	case data.Exists():
		add(data)
	}
	return pins
}

// pinFromNode turns a JSON pin object into a Pin, collecting the best image,
// every carousel slot, and the best non-HLS video. Returns ok=false if the node
// is not a pin or has no downloadable media.
func pinFromNode(n gjson.Result) (Pin, bool) {
	id := n.Get("id").String()
	if id == "" {
		return Pin{}, false
	}
	images := n.Get("images")
	videos := n.Get("videos")
	carousel := n.Get("carousel_data")
	story := n.Get("story_pin_data")
	if !images.Exists() && !videos.Exists() && !carousel.Exists() && !story.Exists() {
		return Pin{}, false
	}

	p := Pin{
		ID:            id,
		Title:         firstNonEmpty(n.Get("title").String(), n.Get("grid_title").String(), n.Get("seo_title").String()),
		Description:   n.Get("description").String(),
		Link:          n.Get("link").String(),
		DominantColor: n.Get("dominant_color").String(),
		BoardName:     n.Get("board.name").String(),
		Owner:         firstNonEmpty(n.Get("pinner.username").String(), n.Get("native_creator.username").String(), n.Get("board.owner.username").String()),
	}

	if images.Exists() {
		if m, thumb := bestImage(images); m.URL != "" {
			p.Media = append(p.Media, m)
			p.Thumb = thumb
		}
	}
	if carousel.Exists() {
		carousel.Get("carousel_slots").ForEach(func(_, slot gjson.Result) bool {
			if m, _ := bestImage(slot.Get("images")); m.URL != "" {
				p.Media = append(p.Media, m)
			}
			return true
		})
	}
	if videos.Exists() {
		if m := bestVideo(videos); m.URL != "" {
			p.Media = append(p.Media, m)
		}
	}
	if story.Exists() {
		story.Get("pages").ForEach(func(_, pg gjson.Result) bool {
			pg.Get("blocks").ForEach(func(_, b gjson.Result) bool {
				if vid := b.Get("video.video_list"); vid.Exists() {
					if m := bestVideoList(vid); m.URL != "" {
						p.Media = append(p.Media, m)
					}
				}
				if imgs := b.Get("image.images"); imgs.Exists() {
					if m, _ := bestImage(imgs); m.URL != "" {
						p.Media = append(p.Media, m)
					}
				}
				return true
			})
			return true
		})
	}

	p.Media = dedupeMedia(p.Media)
	if len(p.Media) == 0 {
		return Pin{}, false
	}
	if p.Thumb == "" {
		p.Thumb = p.Media[0].URL
	}
	return p, true
}

// dedupeMedia removes duplicate media, preserving order. Pinterest's detailed
// pin response often lists the same image twice under different extensions
// (e.g. .png and .jpg of the same /originals/<hash>), only one of which exists.
// Deduping on the image hash (the basename without extension) collapses those
// while keeping genuinely distinct carousel slides.
func dedupeMedia(in []Media) []Media {
	if len(in) <= 1 {
		return in
	}
	seen := make(map[string]bool, len(in))
	out := in[:0]
	for _, m := range in {
		if m.URL == "" {
			continue
		}
		key := mediaKey(m.URL)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, m)
	}
	return out
}

// mediaKey returns the image/video hash (filename without extension), which
// identifies a Pinterest asset independent of size or format.
func mediaKey(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	base := path.Base(u.Path)
	if i := strings.LastIndexByte(base, '.'); i > 0 {
		base = base[:i]
	}
	return base
}

// bestImage returns the highest-resolution image (prefers "orig") plus a small
// thumbnail URL for the UI.
func bestImage(images gjson.Result) (Media, string) {
	var best Media
	var thumb string
	if o := images.Get("orig"); o.Exists() && o.Get("url").String() != "" {
		best = Media{
			URL:    o.Get("url").String(),
			Type:   MediaImage,
			Width:  int(o.Get("width").Int()),
			Height: int(o.Get("height").Int()),
		}
	}
	images.ForEach(func(k, v gjson.Result) bool {
		u := v.Get("url").String()
		if u == "" {
			return true
		}
		w := int(v.Get("width").Int())
		if k.String() == "236x" || thumb == "" {
			thumb = u
		}
		if best.URL == "" && w > best.Width {
			best = Media{URL: u, Type: MediaImage, Width: w, Height: int(v.Get("height").Int())}
		}
		return true
	})
	if best.URL != "" {
		best.Ext = extFromURL(best.URL, ".jpg")
	}
	return best, thumb
}

func bestVideo(videos gjson.Result) Media {
	return bestVideoList(videos.Get("video_list"))
}

// bestVideoList picks the highest-resolution direct .mp4 variant. If only HLS
// (.m3u8) playlists exist, it returns the best of those instead (the downloader
// assembles them with ffmpeg when available).
func bestVideoList(list gjson.Result) Media {
	var bestMP4, bestHLS Media
	list.ForEach(func(_, v gjson.Result) bool {
		u := v.Get("url").String()
		if u == "" {
			return true
		}
		w := int(v.Get("width").Int())
		h := int(v.Get("height").Int())
		if strings.Contains(u, ".m3u8") {
			if bestHLS.URL == "" || w > bestHLS.Width {
				bestHLS = Media{URL: u, Type: MediaVideo, Width: w, Height: h, Ext: ".mp4"}
			}
			return true
		}
		if bestMP4.URL == "" || w > bestMP4.Width {
			bestMP4 = Media{URL: u, Type: MediaVideo, Width: w, Height: h, Ext: extFromURL(u, ".mp4")}
		}
		return true
	})
	if bestMP4.URL != "" {
		return bestMP4
	}
	return bestHLS
}

func extFromURL(raw, fallback string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return fallback
	}
	ext := strings.ToLower(path.Ext(u.Path))
	if ext == "" || len(ext) > 5 {
		return fallback
	}
	return ext
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
