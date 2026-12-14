package dto_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/kkonst40/svc-feed/internal/api/dto"
)

func TestPostResponseJSONUsesUUIDStrings(t *testing.T) {
	postID := uuid.NewV7()
	authorID := uuid.NewV7()
	cursor := uuid.NewV7()

	resp := dto.PostsResponse{
		Posts: []dto.PostResponse{{
			ID:          postID,
			AuthorID:    authorID,
			AuthorLogin: "alice",
			Text:        "hello",
			CreatedAt:   time.Unix(0, 0).UTC(),
		}},
		NextCursor: &cursor,
	}

	data, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	body := string(data)
	for _, want := range []string{
		`"id":"` + postID.String() + `"`,
		`"author_id":"` + authorID.String() + `"`,
		`"next_cursor":"` + cursor.String() + `"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("body %s does not contain %s", body, want)
		}
	}
}

func TestPostsResponseOmitsEmptyCursor(t *testing.T) {
	data, err := json.Marshal(dto.PostsResponse{Posts: nil})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	if strings.Contains(string(data), "next_cursor") {
		t.Fatalf("body %s must not contain next_cursor", data)
	}
}
