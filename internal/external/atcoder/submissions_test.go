package atcoder

import "testing"

func TestMapDifficulty(t *testing.T) {
	r, tags := MapDifficulty("abc350", "abc350_c")
	if r == nil || *r != 1100 {
		t.Fatalf("expected rating 1100 for abc350_c, got %v", r)
	}
	if len(tags) != 2 || tags[0] != "ATCODER_C" || tags[1] != "CF_EQ_1000-1200" {
		t.Fatalf("unexpected tags: %v", tags)
	}

	rEx, tagsEx := MapDifficulty("abc350", "abc350_ex")
	if rEx == nil || *rEx != 2400 || len(tagsEx) != 2 {
		t.Fatalf("unexpected EX mapping: rating=%v tags=%v", rEx, tagsEx)
	}

	rArc, tagsArc := MapDifficulty("arc170", "arc170_a")
	if rArc != nil || len(tagsArc) != 0 {
		t.Fatalf("expected nil rating for non-ABC contest, got rating=%v tags=%v", rArc, tagsArc)
	}
}
