package provider

import "testing"

func TestPersonRecordsFromAggregateCredits(t *testing.T) {
	// A series whose detail carried no per-episode credits answers with the
	// aggregate form instead: character and job live one level deeper there.
	tv := &TVDetail{
		ID:      1396,
		Credits: &Credits{},
		AggregateCredits: &AggregateCredits{
			Cast: []AggregateCast{{ID: 5, Name: "Bryan Cranston", Roles: []AggregateRole{{Character: "Walter White"}}}},
			Crew: []AggregateCrew{{ID: 6, Name: "Vince Gilligan", Department: "Production", Jobs: []AggregateJob{{Job: "Executive Producer"}}}},
		},
		CreatedBy: []Creator{{ID: 7, Name: "Creator Person"}},
	}

	people := personRecords(tv.Credits, tv.AggregateCredits, tv.CreatedBy)
	if len(people) != 3 {
		t.Fatalf("people = %d, want 3", len(people))
	}
	wantEqual(t, "cast character", people[0].GetCharacter(), "Walter White")
	wantEqual(t, "cast kind", people[0].GetKind(), "cast")
	wantEqual(t, "crew job", people[1].GetJob(), "Executive Producer")
	wantEqual(t, "crew department", people[1].GetDepartment(), "Production")
	wantEqual(t, "creator job", people[2].GetJob(), "Creator")
}

func TestImageSizeDegradesToNearest(t *testing.T) {
	cases := map[string]string{
		"card":        "w342",
		"featured":    "w780",
		"large":       "w1280",
		"full":        "original",
		"original":    "original",
		"":            "w342",
		"tiny":        "w342",
		"max":         "original",
		"hero-wide":   "w1280",
		"medium_size": "w780",
	}
	for variant, want := range cases {
		if got := imageSize(variant); got != want {
			t.Errorf("imageSize(%q) = %q, want %q", variant, got, want)
		}
	}
}
