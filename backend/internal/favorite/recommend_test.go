package favorite

import (
	"fmt"
	"slices"
	"strconv"
	"testing"
)

func track(name string, id int64) Track {
	return Track{ID: id, Title: name, ArtistDisplay: "artist"}
}

// list builds a seed's neighbours from names; a name keeps one ID everywhere.
func list(seed string, ids map[string]int64, names ...string) seedList {
	s := seedList{seed: track(seed, 1000+int64(len(ids)))}
	for i, name := range names {
		if _, ok := ids[name]; !ok {
			ids[name] = int64(len(ids) + 1)
		}
		s.neighbours = append(s.neighbours, Similar{Track: track(name, ids[name]), MatchConfidence: 0.9 - float64(i)/100})
	}
	return s
}

func titles(recommendations []Recommendation) []string {
	out := make([]string, len(recommendations))
	for i, r := range recommendations {
		out[i] = r.Title
	}
	return out
}

func TestRankRewardsAgreementBetweenSeeds(t *testing.T) {
	ids := map[string]int64{}
	got := rank([]seedList{
		list("A", ids, "X", "Y", "W"),
		list("B", ids, "Y", "V", "X"),
		list("C", ids, "P", "Q", "R"),
	}, nil, 50)

	if want := []string{"Y", "X", "P"}; !slices.Equal(titles(got)[:3], want) {
		t.Fatalf("top = %v, want %v", titles(got)[:3], want)
	}
	if got[0].Because.Title != "B" || got[1].Because.Title != "A" {
		t.Errorf("because = %q, %q, want B, A", got[0].Because.Title, got[1].Because.Title)
	}
	if len(got) != 7 {
		t.Errorf("len = %d, want all 7 candidates once", len(got))
	}
}

func TestRankKeepsAMinorityStyleNearTheTop(t *testing.T) {
	ids := map[string]int64{}
	house := []string{"H1", "H2", "H3", "H4", "H5", "H6", "H7", "H8"}
	got := rank([]seedList{
		list("A", ids, house...),
		list("B", ids, house...),
		list("C", ids, house...),
		list("J", ids, "P", "Q"),
	}, nil, 8)

	want := []string{"H1", "H2", "H3", "P", "H4", "H5", "H6", "Q"}
	if !slices.Equal(titles(got), want) {
		t.Fatalf("got %v, want %v", titles(got), want)
	}
}

func TestRankGivesEverySeedAPlace(t *testing.T) {
	ids := map[string]int64{}
	shared := make([]string, neighboursEach)
	for i := range shared {
		shared[i] = "shared" + strconv.Itoa(i)
	}
	var seeds []seedList
	for i := range maxSeeds {
		// Each seed's best match is its own; the rest is common to all.
		seeds = append(seeds, list(fmt.Sprint(i), ids, append([]string{"own" + strconv.Itoa(i)}, shared...)...))
	}

	got := titles(rank(seeds, nil, maxRecommendations))
	if len(got) != maxRecommendations {
		t.Fatalf("len = %d, want %d", len(got), maxRecommendations)
	}
	for i := range maxSeeds {
		if !slices.Contains(got, "own"+strconv.Itoa(i)) {
			t.Errorf("seed %d has no representative", i)
		}
	}
}

func TestRankDropsFavoritesAndSameLookingRows(t *testing.T) {
	seed := seedList{seed: track("seed", 1), neighbours: []Similar{
		{Track: track("Liked", 2)},
		{Track: track("liked ", 3)}, // another recording of a favorite
		{Track: track("New", 4)},
		{Track: track("NEW", 5)}, // another recording of a candidate
	}}

	got := rank([]seedList{seed}, []Favorite{{Track: track("Liked", 2)}}, 50)

	if len(got) != 1 || got[0].ID != 4 {
		t.Fatalf("got %+v, want only track 4", got)
	}
}

func TestRankWithNoSeedsIsEmptyNotNil(t *testing.T) {
	if got := rank(nil, nil, 50); got == nil || len(got) != 0 {
		t.Fatalf("got %#v, want an empty slice", got)
	}
}
