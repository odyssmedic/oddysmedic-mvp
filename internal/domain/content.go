package domain

import "fmt"

// IsSoftwareFixture recognizes explicit provenance and the six legacy fixtures.
// Demo also marks the project's clinical bank, so it is not a fixture filter.
func IsSoftwareFixture(c Case) bool {
	if c.EditorialMetadata["content_kind"] == "software_fixture" {
		return true
	}
	for i := 1; i <= 6; i++ {
		if c.ID == fmt.Sprintf("20000000-0000-4000-8000-%012d", i) && c.SourceKey == fmt.Sprintf("DEMO-%03d", i) {
			return true
		}
	}
	return false
}
