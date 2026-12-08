package favorite

import (
	"cmp"
	"slices"
	"strings"
)

const (
	// rankConstant is the k of reciprocal rank fusion: it keeps the first places
	// of one list from outweighing agreement between lists.
	rankConstant = 60
	// After every scoreRun picks by score, one pick comes from the reserved
	// queue.
	scoreRun = 3
	// reservedDepth is how many of each seed's best neighbours are queued.
	reservedDepth = 2
)

type seedList struct {
	seed       Track
	neighbours []Similar
}

type candidate struct {
	key      string
	score    float64
	bestRank int
	pick     Recommendation
}

// displayKey matches rows that would read the same on screen: the catalog holds
// several recordings of one song.
func displayKey(t Track) string {
	fold := func(s string) string { return strings.Join(strings.Fields(strings.ToLower(s)), " ") }
	return fold(t.Title) + "\x00" + fold(t.ArtistDisplay)
}

// rank merges the neighbour lists into at most limit recommendations. seeds are
// ordered newest first.
//
// Scores use positions rather than similarities, so every seed weighs the same.
// A style with many favorites would still fill the list, because its tracks
// appear in several lists; the reserved queue gives each seed's own best matches
// a place near the top.
func rank(seeds []seedList, favorites []Favorite, limit int) []Recommendation {
	owned := make(map[string]bool, len(favorites))
	ownedIDs := make(map[int64]bool, len(favorites))
	for _, f := range favorites {
		owned[displayKey(f.Track)] = true
		ownedIDs[f.ID] = true
	}

	candidates := map[string]*candidate{}
	best := make([][]string, len(seeds))
	for i, s := range seeds {
		seen := map[string]bool{}
		for _, n := range s.neighbours {
			key := displayKey(n.Track)
			if ownedIDs[n.ID] || owned[key] || seen[key] {
				continue
			}
			seen[key] = true
			position := len(seen)

			c := candidates[key]
			if c == nil {
				c = &candidate{key: key}
				candidates[key] = c
			}
			c.score += 1 / float64(rankConstant+position)
			if c.bestRank == 0 || position < c.bestRank {
				c.bestRank = position
				c.pick = Recommendation{Track: n.Track, MatchConfidence: n.MatchConfidence, Because: s.seed}
			}
			if position <= reservedDepth {
				best[i] = append(best[i], key)
			}
		}
	}

	byScore := make([]*candidate, 0, len(candidates))
	for _, c := range candidates {
		byScore = append(byScore, c)
	}
	slices.SortFunc(byScore, func(a, b *candidate) int {
		return cmp.Or(
			cmp.Compare(b.score, a.score),
			cmp.Compare(b.pick.MatchConfidence, a.pick.MatchConfidence),
			cmp.Compare(a.pick.ID, b.pick.ID),
		)
	})

	// Every seed's first choice comes before any seed's second.
	var reserved []*candidate
	for depth := range reservedDepth {
		for _, keys := range best {
			if depth < len(keys) {
				reserved = append(reserved, candidates[keys[depth]])
			}
		}
	}

	size := min(limit, len(byScore))
	result := make([]Recommendation, 0, size)
	used := map[string]bool{}
	take := func(queue *[]*candidate) {
		for len(*queue) > 0 && len(result) < size {
			c := (*queue)[0]
			*queue = (*queue)[1:]
			if !used[c.key] {
				used[c.key] = true
				result = append(result, c.pick)
				return
			}
		}
	}

	// Every reserved candidate is also in byScore, so byScore alone fills the
	// result if the reserved queue runs out.
	for len(result) < size {
		for range scoreRun {
			take(&byScore)
		}
		take(&reserved)
	}

	return result
}
