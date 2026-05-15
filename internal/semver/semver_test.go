package semver

import "testing"

func TestCompareOrdersSemanticVersions(t *testing.T) {
	older := MustParse("1.9.9")
	newer := MustParse("1.10.0")

	if older.Compare(newer) >= 0 {
		t.Fatalf("expected %s to sort before %s", older, newer)
	}

	if newer.Compare(older) <= 0 {
		t.Fatalf("expected %s to sort after %s", newer, older)
	}
}

func TestBumpIncrementsRequestedPartAndResetsLowerParts(t *testing.T) {
	start := MustParse("2.7.9")

	tests := map[string]string{
		"patch": "2.7.10",
		"minor": "2.8.0",
		"major": "3.0.0",
	}

	for part, want := range tests {
		got, err := start.Bump(part)
		if err != nil {
			t.Fatalf("Bump(%q) returned error: %v", part, err)
		}
		if got.String() != want {
			t.Fatalf("Bump(%q) = %s, want %s", part, got, want)
		}
	}
}

func TestParseRejectsInvalidVersion(t *testing.T) {
	if _, err := Parse("1.2"); err == nil {
		t.Fatal("expected invalid semver to return an error")
	}
}
