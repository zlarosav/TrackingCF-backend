package repository

import (
	"fmt"
	"testing"
)

func TestSortedTags(t *testing.T) {
	for _, size := range []int{0, 3, 33} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			counts := make(map[string]int)
			for i := 0; i < size; i++ {
				counts[fmt.Sprintf("tag%d", i)] = i/2 + 1
			}
			tags := sortedTags(counts)
			if tags == nil || len(tags) != size {
				t.Fatalf("expected array of %d tags, got %#v", size, tags)
			}
			for i, tag := range tags {
				if counts[tag.Tag] != tag.Count {
					t.Fatalf("incorrect count for %q", tag.Tag)
				}
				delete(counts, tag.Tag)
				if i > 0 {
					prev := tags[i-1]
					if prev.Count < tag.Count || (prev.Count == tag.Count && prev.Tag >= tag.Tag) {
						t.Fatalf("incorrect order: %v before %v", prev, tag)
					}
				}
			}
		})
	}
}
