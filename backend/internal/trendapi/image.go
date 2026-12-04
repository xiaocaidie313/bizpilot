package trendapi

import (
	"encoding/json"
	"net/url"
	"strings"
)

// ImageURL reads only image-related fields; source links and author avatars
// must never become candidate covers. It does not fetch any external URL.
func ImageURL(raw string) string {
	var item map[string]any
	if json.Unmarshal([]byte(raw), &item) != nil {
		return ""
	}
	return imageFields(item, 0)
}

func imageFields(item map[string]any, depth int) string {
	if depth > 5 {
		return ""
	}
	for _, key := range []string{"image_url", "cover_url", "thumbnail_url", "pic_url", "image", "cover", "thumbnail", "pic", "word_cover", "images", "image_list", "image_urls", "pic_list"} {
		if value := imageValue(item[key], depth+1); value != "" {
			return value
		}
	}
	for _, key := range []string{"note_card", "video", "note", "item"} {
		if nested, ok := item[key].(map[string]any); ok {
			if value := imageFields(nested, depth+1); value != "" {
				return value
			}
		}
	}
	return ""
}

func imageValue(value any, depth int) string {
	if depth > 5 {
		return ""
	}
	switch v := value.(type) {
	case string:
		v = strings.TrimSpace(v)
		if strings.HasPrefix(v, "//") {
			v = "https:" + v
		}
		u, err := url.Parse(v)
		if err == nil && len(v) <= 4096 && u.Hostname() != "" && u.User == nil && (u.Scheme == "http" || u.Scheme == "https") {
			return u.String()
		}
	case []any:
		for _, entry := range v {
			if result := imageValue(entry, depth+1); result != "" {
				return result
			}
		}
	case map[string]any:
		for _, key := range []string{"url", "url_default", "url_pre", "src", "url_list"} {
			if result := imageValue(v[key], depth+1); result != "" {
				return result
			}
		}
		return imageFields(v, depth+1)
	}
	return ""
}
