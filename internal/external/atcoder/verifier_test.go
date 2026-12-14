package atcoder

import (
	"strings"
	"testing"
)

func TestExtractAtCoderAffiliation(t *testing.T) {
	html := `
		<html><body>
			<table class="dl-table">
				<tr><th>Country/Region</th><td>Peru</td></tr>
				<tr><th>Affiliation</th><td>UNI · TCF-7K9M2X</td></tr>
			</table>
		</body></html>
	`
	aff, err := extractAtCoderAffiliation(strings.NewReader(html))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(aff, "TCF-7K9M2X") {
		t.Fatalf("expected affiliation to contain token, got %q", aff)
	}

	htmlJP := `
		<html><body>
			<table class="dl-table">
				<tr><th>所属</th><td>TCF-AB34CD</td></tr>
			</table>
		</body></html>
	`
	affJP, err := extractAtCoderAffiliation(strings.NewReader(htmlJP))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(affJP, "TCF-AB34CD") {
		t.Fatalf("expected Japanese affiliation to contain token, got %q", affJP)
	}
}
