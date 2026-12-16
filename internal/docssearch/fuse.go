package docssearch

import "sort"

// RRFK is the constant of reciprocal rank fusion: a chunk at rank r (from 1) of a list adds weight / (RRFK + r) (R-AGENT-018).
const RRFK = 60

// Ranked is one ranking of chunks, best first, with the weight its ranks carry in the fusion.
type Ranked struct {
	IDs    []int64
	Weight float64
}

// Fuse merges rankings by weighted reciprocal rank fusion: each chunk's score is the sum over the rankings that hold it of
// weight / (RRFK + rank). The result is ordered by score, a tie by the chunk's id (the manual's reading order), so equal inputs give
// equal outputs.
func Fuse(lists ...Ranked) []int64 {
	score := map[int64]float64{}
	for _, l := range lists {
		if l.Weight <= 0 {
			continue
		}
		for r, id := range l.IDs {
			score[id] += l.Weight / float64(RRFK+r+1)
		}
	}
	ids := make([]int64, 0, len(score))
	for id := range score {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(a, b int) bool {
		if score[ids[a]] != score[ids[b]] {
			return score[ids[a]] > score[ids[b]]
		}
		return ids[a] < ids[b]
	})
	return ids
}
