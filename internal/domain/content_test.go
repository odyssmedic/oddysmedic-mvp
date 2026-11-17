package domain

import "testing"

func TestSoftwareFixtureProvenance(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content Case
		fixture bool
	}{
		{"legacy", Case{ID: "20000000-0000-4000-8000-000000000002", SourceKey: "DEMO-002"}, true},
		{"explicit", Case{ID: ID(), EditorialMetadata: map[string]string{"content_kind": "software_fixture"}}, true},
		{"clinical demo", Case{Demo: true, EditorialMetadata: map[string]string{"content_kind": "clinical_demo"}}, false},
		{"other demo", Case{Demo: true, Title: "Fixture educativo 2"}, false},
		{"different source", Case{ID: "20000000-0000-4000-8000-000000000002", SourceKey: "C-002"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if IsSoftwareFixture(tc.content) != tc.fixture {
				t.Fatal("incorrect provenance classification")
			}
		})
	}
}
