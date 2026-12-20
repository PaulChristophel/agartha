package auditLog

import (
	"os"
	"regexp"
	"slices"
	"testing"
)

// The page offers these categories, and the API refuses others.
func TestPageOffersKnownCategories(t *testing.T) {
	page, err := os.ReadFile("../../../../web/src/sections/auditLog/AuditLogView.tsx")
	if err != nil {
		t.Fatal(err)
	}
	offered := regexp.MustCompile(`(?m)^  \['(\w+)', '[^']+'\],$`).FindAllSubmatch(page, -1)
	if len(offered) != len(categories) {
		t.Errorf("the page offers %d categories, want %d", len(offered), len(categories))
	}
	for _, match := range offered {
		if !slices.Contains(categories, string(match[1])) {
			t.Errorf("the API refuses the category %q", match[1])
		}
	}
}
