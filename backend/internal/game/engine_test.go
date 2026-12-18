package game

import "testing"

func TestIsCorrectGap(t *testing.T) {
	timeline := []TimelineCard{
		{Year: 1980},
		{Year: 1990},
		{Year: 2000},
	}

	cases := []struct {
		name  string
		gap   int
		year  int
		right bool
	}{
		{"before first", 0, 1975, true},
		{"too early for first", 0, 1985, false},
		{"between 80 and 90", 1, 1985, true},
		{"same as left", 1, 1980, true},
		{"same as right", 1, 1990, true},
		{"wrong middle gap", 1, 1995, false},
		{"after last", 3, 2010, true},
		{"out of range", 4, 2010, false},
		{"negative", -1, 2010, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isCorrectGap(timeline, tc.gap, tc.year); got != tc.right {
				t.Fatalf("isCorrectGap(%d, %d) = %v, want %v", tc.gap, tc.year, got, tc.right)
			}
		})
	}
}

func TestGuessMatchesNormalizesAccents(t *testing.T) {
	track := Track{Title: "Crazy in Love", Artist: "Beyoncé", Year: 2003}
	if !guessMatches("beyonce - crazy in love", track) {
		t.Fatal("expected normalized guess to match")
	}
	if guessMatches("crazy in love", track) {
		t.Fatal("expected guess without artist to not match")
	}
}
