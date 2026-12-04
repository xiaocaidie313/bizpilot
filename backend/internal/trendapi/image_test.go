package trendapi

import (
	"context"
	"net/http"
	"testing"
)

func TestImageURLShapesAndRejections(t *testing.T) {
	for _, tc := range []struct{ name, raw, want string }{
		{"direct", `{"image_url":"https://cdn.example/cover.jpg"}`, "https://cdn.example/cover.jpg"},
		{"douyin", `{"word_cover":{"url_list":["https://cdn.example/topic.webp"]}}`, "https://cdn.example/topic.webp"},
		{"note", `{"note_card":{"cover":{"url_default":"//cdn.example/note.jpg"}}}`, "https://cdn.example/note.jpg"},
		{"images", `{"images":[{"url":"https://cdn.example/1.jpg"},{"url":"https://cdn.example/2.jpg"}]}`, "https://cdn.example/1.jpg"},
		{"video", `{"video":{"cover":{"url_list":["https://cdn.example/video.jpg"]}}}`, "https://cdn.example/video.jpg"},
		{"skip invalid", `{"image_url":"javascript:alert(1)","cover_url":"https://cdn.example/ok.jpg"}`, "https://cdn.example/ok.jpg"},
		{"page is not image", `{"url":"https://example/article","author":{"avatar":"https://cdn.example/avatar.jpg"}}`, ""},
		{"credentials", `{"cover":"https://secret@example/image.jpg"}`, ""},
		{"data", `{"cover":"data:image/svg+xml,xxx"}`, ""},
		{"file", `{"cover":"file:///private/image.jpg"}`, ""},
		{"malformed", `{`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ImageURL(tc.raw); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCollectionKeepsCoverWithoutAdditionalCalls(t *testing.T) {
	calls := 0
	c := fixtureClient(t, `{"code":"ok","data":{"items":[{"id":"1","title":"工装裤","cover":{"url_list":["https://cdn.example/cover.jpg"]}}]}}`, 200, func(*http.Request) { calls++ })
	spec, _ := Find("datax_douyin_hot")
	result, err := c.Fetch(context.Background(), spec, "", "image-test")
	if err != nil || len(result.Items) != 1 || calls != 1 {
		t.Fatalf("unexpected collection: %+v %v, calls %d", result, err, calls)
	}
	if got := ImageURL(result.Items[0].Raw); got != "https://cdn.example/cover.jpg" {
		t.Fatalf("cover lost in sanitized snapshot: %q", got)
	}
}
