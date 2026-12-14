package comment

import (
	"testing"
	"uuid"

	"github.com/kkonst40/svc-feed/internal/domain/model"
)

func TestBuildTree(t *testing.T) {
	rootOld := uuid.MustParse("01900000-0000-7000-8000-000000000001")
	rootNew := uuid.MustParse("01900000-0000-7000-8000-000000000002")
	replyOld := uuid.MustParse("01900000-0000-7000-8000-000000000003")
	replyNew := uuid.MustParse("01900000-0000-7000-8000-000000000004")
	nested := uuid.MustParse("01900000-0000-7000-8000-000000000005")

	flat := []model.Comment{
		{ID: rootOld},
		{ID: rootNew},
		{ID: replyOld, ParentCommentID: &rootOld},
		{ID: replyNew, ParentCommentID: &rootOld},
		{ID: nested, ParentCommentID: &replyNew},
	}

	roots := buildTree(flat)
	if len(roots) != 2 {
		t.Fatalf("roots length = %d, want 2", len(roots))
	}
	if roots[0].ID != rootNew || roots[1].ID != rootOld {
		t.Fatalf("roots are not sorted newest first: %v, %v", roots[0].ID, roots[1].ID)
	}
	if len(roots[1].Replies) != 2 {
		t.Fatalf("root replies length = %d, want 2", len(roots[1].Replies))
	}
	if roots[1].Replies[0].ID != replyOld || roots[1].Replies[1].ID != replyNew {
		t.Fatalf("replies are not sorted oldest first")
	}
	if len(roots[1].Replies[1].Replies) != 1 {
		t.Fatalf("nested replies length = %d, want 1", len(roots[1].Replies[1].Replies))
	}
	if roots[1].Replies[1].Replies[0].ID != nested {
		t.Fatalf("nested reply id = %v, want %v", roots[1].Replies[1].Replies[0].ID, nested)
	}
}

func TestNextCursor(t *testing.T) {
	roots := []*model.Comment{{ID: uuid.NewV7()}, {ID: uuid.NewV7()}}

	if cursor := nextCursor(roots, 3); cursor != nil {
		t.Fatalf("cursor = %v, want nil", cursor)
	}

	cursor := nextCursor(roots, 2)
	if cursor == nil {
		t.Fatal("cursor is nil, want last root id")
	}
	if *cursor != roots[1].ID {
		t.Fatalf("cursor = %v, want %v", *cursor, roots[1].ID)
	}
}
