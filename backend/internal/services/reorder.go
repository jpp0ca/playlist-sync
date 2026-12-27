package services

import (
	"sort"

	"playlist-sync/internal/models"
)

// ReorderMove describes one single-item move on the target playlist.
// From and InsertBefore are indexes before the move (Spotify semantics);
// FinalPos is the item's index after the move (YouTube semantics).
type ReorderMove struct {
	TargetIndex  int
	From         int
	InsertBefore int
	FinalPos     int
}

// PlanTargetOrder returns the desired order of target track indexes so that target tracks
// follow the source order. sourceToTarget maps a source track ID to a known target track ID.
// Target tracks without a source counterpart keep their relative order at the end.
func PlanTargetOrder(source, target []models.Track, sourceToTarget map[string]string) []int {
	pairs := PairTracks(source, target, sourceToTarget)
	used := make([]bool, len(target))
	order := make([]int, 0, len(target))
	for _, idx := range pairs {
		if idx >= 0 {
			used[idx] = true
			order = append(order, idx)
		}
	}
	for i := range target {
		if !used[i] {
			order = append(order, i)
		}
	}
	return order
}

// PairTracks pairs each source track with at most one target track (one-to-one), using the
// known ID mapping first and fuzzy title/artist scoring second. Returns, per source index,
// the paired target index or -1.
func PairTracks(source, target []models.Track, sourceToTarget map[string]string) []int {
	used := make([]bool, len(target))
	byID := make(map[string][]int, len(target))
	for i, t := range target {
		byID[t.ID] = append(byID[t.ID], i)
	}
	takeByID := func(id string) int {
		for _, idx := range byID[id] {
			if !used[idx] {
				return idx
			}
		}
		return -1
	}

	pairs := make([]int, len(source))
	for i := range pairs {
		pairs[i] = -1
	}
	// Pass 1: exact known mappings, so fuzzy matches cannot steal a mapped counterpart.
	for i, src := range source {
		if tid, ok := sourceToTarget[src.ID]; ok {
			if idx := takeByID(tid); idx >= 0 {
				used[idx] = true
				pairs[i] = idx
			}
		}
	}
	// Pass 2: fuzzy pairing for the rest.
	for i, src := range source {
		if pairs[i] >= 0 {
			continue
		}
		if idx := bestPairIndex(src, target, used); idx >= 0 {
			used[idx] = true
			pairs[i] = idx
		}
	}
	return pairs
}

func bestPairIndex(src models.Track, target []models.Track, used []bool) int {
	best, bestScore := -1, 0.0
	for i, cand := range target {
		if used[i] {
			continue
		}
		if score := ExistingPairScore(src, cand); score > bestScore {
			best, bestScore = i, score
		}
	}
	return best
}

// PlanReorderMoves computes a minimal set of single-item moves that turns the current
// order (0..n-1) into desired. Items on the longest already-ordered subsequence stay put;
// every other item is moved directly after its desired predecessor.
func PlanReorderMoves(desired []int) []ReorderMove {
	n := len(desired)
	rank := make([]int, n)
	for pos, idx := range desired {
		rank[idx] = pos
	}
	stay := longestIncreasingSet(rank)

	current := make([]int, n)
	for i := range current {
		current[i] = i
	}
	indexOf := func(item int) int {
		for i, v := range current {
			if v == item {
				return i
			}
		}
		return -1
	}

	moves := make([]ReorderMove, 0)
	for pos, item := range desired {
		if stay[item] {
			continue
		}
		from := indexOf(item)
		insertBefore := 0
		if pos > 0 {
			insertBefore = indexOf(desired[pos-1]) + 1
		}
		finalPos := insertBefore
		if from < insertBefore {
			finalPos = insertBefore - 1
		}
		if finalPos == from {
			continue
		}
		current = append(current[:from], current[from+1:]...)
		current = append(current[:finalPos], append([]int{item}, current[finalPos:]...)...)
		moves = append(moves, ReorderMove{TargetIndex: item, From: from, InsertBefore: insertBefore, FinalPos: finalPos})
	}
	return moves
}

// longestIncreasingSet returns which positions of seq belong to one longest increasing subsequence.
func longestIncreasingSet(seq []int) []bool {
	tails := make([]int, 0, len(seq)) // positions in seq
	parent := make([]int, len(seq))
	for i, v := range seq {
		k := sort.Search(len(tails), func(j int) bool { return seq[tails[j]] >= v })
		if k > 0 {
			parent[i] = tails[k-1]
		} else {
			parent[i] = -1
		}
		if k == len(tails) {
			tails = append(tails, i)
		} else {
			tails[k] = i
		}
	}
	in := make([]bool, len(seq))
	if len(tails) == 0 {
		return in
	}
	for i := tails[len(tails)-1]; i >= 0; i = parent[i] {
		in[i] = true
	}
	return in
}
