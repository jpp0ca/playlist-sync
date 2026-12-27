package services

import (
	"math/rand"
	"reflect"
	"testing"

	"playlist-sync/internal/models"
)

func applySpotifyMoves(n int, moves []ReorderMove) []int {
	cur := make([]int, n)
	for i := range cur {
		cur[i] = i
	}
	for _, m := range moves {
		item := cur[m.From]
		// Spotify: insert_before refers to the pre-move list.
		next := make([]int, 0, n)
		for i, v := range cur {
			if i == m.InsertBefore {
				next = append(next, item)
			}
			if i != m.From {
				next = append(next, v)
			}
		}
		if m.InsertBefore == n {
			next = append(next, item)
		}
		cur = next
	}
	return cur
}

func applyYouTubeMoves(n int, moves []ReorderMove) []int {
	cur := make([]int, n)
	for i := range cur {
		cur[i] = i
	}
	for _, m := range moves {
		from := -1
		for i, v := range cur {
			if v == m.TargetIndex {
				from = i
			}
		}
		cur = append(cur[:from], cur[from+1:]...)
		cur = append(cur[:m.FinalPos], append([]int{m.TargetIndex}, cur[m.FinalPos:]...)...)
	}
	return cur
}

func TestPlanReorderMovesReachesDesiredOrder(t *testing.T) {
	cases := [][]int{
		{0, 1, 2, 3},
		{3, 2, 1, 0},
		{1, 2, 3, 0},
		{3, 0, 1, 2},
		{2, 0, 3, 1, 4},
	}
	r := rand.New(rand.NewSource(7))
	for i := 0; i < 50; i++ {
		cases = append(cases, r.Perm(1+r.Intn(40)))
	}
	for _, desired := range cases {
		moves := PlanReorderMoves(desired)
		if got := applySpotifyMoves(len(desired), moves); !reflect.DeepEqual(got, desired) {
			t.Fatalf("spotify semantics: desired %v got %v", desired, got)
		}
		if got := applyYouTubeMoves(len(desired), moves); !reflect.DeepEqual(got, desired) {
			t.Fatalf("youtube semantics: desired %v got %v", desired, got)
		}
	}
}

func TestPlanReorderMovesIsMinimal(t *testing.T) {
	if moves := PlanReorderMoves([]int{0, 1, 2, 3}); len(moves) != 0 {
		t.Fatalf("expected no moves for sorted list, got %d", len(moves))
	}
	// Moving the first item to the end must be a single move, not n-1.
	if moves := PlanReorderMoves([]int{1, 2, 3, 4, 0}); len(moves) != 1 {
		t.Fatalf("expected 1 move, got %d", len(moves))
	}
}

func TestPlanTargetOrderFollowsSource(t *testing.T) {
	source := []models.Track{
		{ID: "s1", Title: "Carry on Wayward Son", Artists: []string{"Kansas"}},
		{ID: "s2", Title: "Back In Black", Artists: []string{"AC/DC"}},
		{ID: "s3", Title: "Eye of the Tiger", Artists: []string{"Survivor"}},
	}
	target := []models.Track{
		{ID: "extra", Title: "Unrelated Song", Artists: []string{"Nobody"}},
		{ID: "y3", Title: "Eye Of The Tiger", Artists: []string{"Survivor"}},
		{ID: "y1", Title: "Carry on Wayward Son", Artists: []string{"Kansas"}},
		{ID: "y2", Title: "Some Other Title", Artists: []string{"AC/DC"}},
	}
	got := PlanTargetOrder(source, target, map[string]string{"s2": "y2"})
	want := []int{2, 3, 1, 0}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("want %v got %v", want, got)
	}
}
