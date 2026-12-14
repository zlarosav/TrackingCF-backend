package domain

import "testing"

func TestSortHandlesForDisplay(t *testing.T) {
	input := []AccountHandle{
		{Platform: "CSES", Handle: "u_cses", IsVerified: false},
		{Platform: "LEETCODE", Handle: "u_lc", IsVerified: false},
		{Platform: "VJUDGE", Handle: "u_vj", IsVerified: false},
		{Platform: "CODECHEF", Handle: "u_cc", IsVerified: true},
		{Platform: "CODEFORCES", Handle: "u_cf", IsVerified: true},
		{Platform: "ATCODER", Handle: "u_ac", IsVerified: true},
	}

	got := SortHandlesForDisplay(input)
	wantOrder := []string{"CODEFORCES", "ATCODER", "CODECHEF", "LEETCODE", "VJUDGE", "CSES"}
	if len(got) != len(wantOrder) {
		t.Fatalf("len=%d want=%d", len(got), len(wantOrder))
	}
	for i, want := range wantOrder {
		if got[i].Platform != want {
			t.Fatalf("pos %d: got %s, want %s (full=%v)", i, got[i].Platform, want, got)
		}
	}
}
