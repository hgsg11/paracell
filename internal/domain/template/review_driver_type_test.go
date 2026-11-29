package template

import "testing"

func TestNewReviewDriverTypeは省略をnoneにして不明な値を拒否する(t *testing.T) {
	for value, want := range map[string]ReviewDriverType{"": NoReview, "none": NoReview, "github": GitHubReview} {
		got, err := NewReviewDriverType(value)
		if err != nil || got != want {
			t.Fatalf("%q: driver = %q, err = %v", value, got, err)
		}
	}
	if _, err := NewReviewDriverType("gitlab"); err == nil {
		t.Fatal("unknown driver returned no error")
	}
	if NoReview.Enabled() || ReviewDriverType("").Enabled() || !GitHubReview.Enabled() {
		t.Fatal("Enabled is wrong")
	}
}
