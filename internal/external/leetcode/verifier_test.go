package leetcode

import (
	"strings"
	"testing"
)

func TestMatchLeetCodeProfileToken(t *testing.T) {
	bodyAbout := `{"data":{"matchedUser":{"username":"carlos","profile":{"realName":"Carlos","aboutMe":"CP enthusiast TCF-9X4K2P"}}}}`
	ok, err := matchLeetCodeProfileToken(strings.NewReader(bodyAbout), "carlos", "TCF-9X4K2P")
	if err != nil || !ok {
		t.Fatalf("expected match in aboutMe, got ok=%v err=%v", ok, err)
	}

	bodyName := `{"data":{"matchedUser":{"username":"carlos","profile":{"realName":"Carlos TCF-9X4K2P","aboutMe":""}}}}`
	ok, err = matchLeetCodeProfileToken(strings.NewReader(bodyName), "carlos", "TCF-9X4K2P")
	if err != nil || !ok {
		t.Fatalf("expected match in realName, got ok=%v err=%v", ok, err)
	}

	bodyMissing := `{"data":{"matchedUser":{"username":"carlos","profile":{"realName":"Carlos","aboutMe":"hello"}}}}`
	ok, err = matchLeetCodeProfileToken(strings.NewReader(bodyMissing), "carlos", "TCF-9X4K2P")
	if err != nil || ok {
		t.Fatalf("expected no match, got ok=%v err=%v", ok, err)
	}

	bodyNotFound := `{"data":{"matchedUser":null}}`
	_, err = matchLeetCodeProfileToken(strings.NewReader(bodyNotFound), "nobody", "TCF-9X4K2P")
	if err == nil {
		t.Fatalf("expected error for non-existent user")
	}
}
