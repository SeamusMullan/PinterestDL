package pinterest

import (
	"strings"
	"testing"

	"github.com/tidwall/gjson"
)

// A representative slice of a BoardFeedResource response: one image pin, one
// video pin (with an HLS variant that must be skipped), and one carousel.
const boardFeedJSON = `{
  "resource_response": {
    "bookmark": "NEXTPAGE",
    "data": [
      {
        "id": "111",
        "title": "Sunset",
        "images": {
          "236x": {"url": "https://i.pinimg.com/236x/a.jpg", "width": 236, "height": 300},
          "orig": {"url": "https://i.pinimg.com/originals/a.jpg", "width": 1200, "height": 1600}
        }
      },
      {
        "id": "222",
        "videos": {
          "video_list": {
            "V_720P": {"url": "https://v.pinimg.com/720p/b.mp4", "width": 720, "height": 1280},
            "V_HLSV4": {"url": "https://v.pinimg.com/hls/b.m3u8", "width": 1080, "height": 1920}
          }
        }
      },
      {
        "id": "333",
        "carousel_data": {
          "carousel_slots": [
            {"images": {"orig": {"url": "https://i.pinimg.com/originals/c1.jpg", "width": 800, "height": 800}}},
            {"images": {"orig": {"url": "https://i.pinimg.com/originals/c2.jpg", "width": 800, "height": 800}}}
          ]
        }
      },
      {"id": "999", "type": "user", "full_name": "not a pin"}
    ]
  }
}`

func TestPinsFromResource(t *testing.T) {
	pins := pinsFromResource(gjson.Parse(boardFeedJSON))
	if len(pins) != 3 {
		t.Fatalf("expected 3 pins, got %d", len(pins))
	}

	byID := map[string]Pin{}
	for _, p := range pins {
		byID[p.ID] = p
	}

	img := byID["111"]
	if len(img.Media) != 1 {
		t.Fatalf("image pin: expected 1 media, got %d", len(img.Media))
	}
	if !strings.Contains(img.Media[0].URL, "/originals/") {
		t.Errorf("image pin should pick orig, got %s", img.Media[0].URL)
	}
	if img.Media[0].Width != 1200 {
		t.Errorf("image pin width: want 1200, got %d", img.Media[0].Width)
	}
	if !strings.Contains(img.Thumb, "236x") {
		t.Errorf("image pin thumb should be 236x, got %s", img.Thumb)
	}

	vid := byID["222"]
	if len(vid.Media) != 1 {
		t.Fatalf("video pin: expected 1 media, got %d", len(vid.Media))
	}
	if vid.Media[0].Type != MediaVideo {
		t.Errorf("video pin media type: want video, got %s", vid.Media[0].Type)
	}
	if strings.Contains(vid.Media[0].URL, ".m3u8") {
		t.Errorf("video pin must skip HLS, got %s", vid.Media[0].URL)
	}
	if vid.Media[0].Ext != ".mp4" {
		t.Errorf("video ext: want .mp4, got %s", vid.Media[0].Ext)
	}

	car := byID["333"]
	if len(car.Media) != 2 {
		t.Fatalf("carousel pin: expected 2 media, got %d", len(car.Media))
	}
}

func TestDedupeSameHashDifferentExt(t *testing.T) {
	// orig .png and a carousel slot .jpg share the same hash → collapse to one;
	// a genuinely different slide is kept. Expect 2 media total.
	js := `{
      "id": "55",
      "images": {"orig": {"url": "https://i.pinimg.com/originals/ab/cd/ef/abcdef.png", "width": 1000, "height": 1000}},
      "carousel_data": {"carousel_slots": [
        {"images": {"orig": {"url": "https://i.pinimg.com/originals/ab/cd/ef/abcdef.jpg", "width": 1000, "height": 1000}}},
        {"images": {"orig": {"url": "https://i.pinimg.com/originals/11/22/33/112233.jpg", "width": 800, "height": 800}}}
      ]}
    }`
	p, ok := pinFromNode(gjson.Parse(js))
	if !ok {
		t.Fatal("expected a pin")
	}
	if len(p.Media) != 2 {
		t.Fatalf("want 2 media after hash dedupe, got %d: %+v", len(p.Media), p.Media)
	}
}

func TestParseTarget(t *testing.T) {
	cases := []struct {
		in   string
		kind TargetKind
		want string // a field to check, depending on kind
	}{
		{"https://www.pinterest.com/john/cool-board/", TargetBoard, "cool-board"},
		{"pinterest.com/john/", TargetProfile, "john"},
		{"https://www.pinterest.com/pin/12345/", TargetPin, "12345"},
		{"https://www.pinterest.com/search/pins/?q=cats", TargetSearch, "cats"},
		{"https://pin.it/abcDEF", TargetPin, ""},
		{"golden retriever", TargetSearch, "golden retriever"},
		{"https://www.pinterest.co.uk/jane/_saved/", TargetProfile, "jane"},
	}
	for _, c := range cases {
		got, err := ParseTarget(c.in)
		if err != nil {
			t.Errorf("%q: unexpected error %v", c.in, err)
			continue
		}
		if got.Kind != c.kind {
			t.Errorf("%q: kind = %s, want %s", c.in, got.Kind, c.kind)
			continue
		}
		var field string
		switch c.kind {
		case TargetBoard:
			field = got.BoardSlug
		case TargetProfile:
			field = got.Username
		case TargetPin:
			field = got.PinID
		case TargetSearch:
			field = got.Query
		}
		if field != c.want {
			t.Errorf("%q: field = %q, want %q", c.in, field, c.want)
		}
	}
}
