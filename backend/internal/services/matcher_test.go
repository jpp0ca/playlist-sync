package services

import (
	"testing"

	"playlist-sync/internal/models"
)

func TestMatchConfidenceExactAndNoisyTitles(t *testing.T) {
	sp := models.Track{
		ID:         "sp1",
		Title:      "Time (Remastered 2011)",
		Artists:    []string{"Pink Floyd"},
		DurationMS: 413000,
	}
	yt := models.Track{
		ID:         "yt1",
		Title:      "Time [Official Audio]",
		Artists:    []string{"Pink Floyd"},
		DurationMS: 414000,
	}
	score := MatchConfidence(sp, yt)
	if score < AutoMatchThreshold {
		t.Fatalf("expected high match score >= %.2f, got %.3f", AutoMatchThreshold, score)
	}
}

func TestMatchConfidenceISRCAndRanking(t *testing.T) {
	src := models.Track{ID: "sp1", Title: "Song A", Artists: []string{"Artist X"}, DurationMS: 200000, ISRC: "USRC17607839"}
	bad := models.Track{ID: "yt_bad", Title: "Completely Different", Artists: []string{"Other"}, DurationMS: 300000}
	good := models.Track{ID: "yt_good", Title: "Song A", Artists: []string{"Artist X"}, DurationMS: 200000, ISRC: "USRC17607839"}

	best, score, ranked := RankCandidates(src, []models.Track{bad, good})
	if best == nil || best.ID != "yt_good" {
		t.Fatalf("expected yt_good best match, got %+v", best)
	}
	if score != 1.0 {
		t.Fatalf("expected ISRC exact score 1.0, got %.3f", score)
	}
	if len(ranked) != 2 || ranked[0].ID != "yt_good" {
		t.Fatalf("expected yt_good ranked first")
	}
}

func TestMatchConfidenceLowScoreForMismatch(t *testing.T) {
	src := models.Track{ID: "sp1", Title: "Alpha", Artists: []string{"Band One"}, DurationMS: 180000}
	cand := models.Track{ID: "yt1", Title: "Omega Remix", Artists: []string{"DJ Two"}, DurationMS: 260000}
	if score := MatchConfidence(src, cand); score >= AutoMatchThreshold {
		t.Fatalf("expected low score below threshold, got %.3f", score)
	}
}

func TestCleanDashRemasterAndPenalizeLive(t *testing.T) {
	src := models.Track{ID: "sp1", Title: "Ramble On - 1990 Remaster", Artists: []string{"Led Zeppelin"}, DurationMS: 263000}
	if got := BuildSearchQuery(src); got != "Ramble On Led Zeppelin" {
		t.Fatalf("expected cleaned query, got %q", got)
	}
	studio := models.Track{ID: "yt_studio", Title: "Ramble On (Remaster)", Artists: []string{"Led Zeppelin"}, DurationMS: 269000}
	live := models.Track{ID: "yt_live", Title: "Ramble On (Live)", Artists: []string{"Led Zeppelin"}, DurationMS: 264000}

	best, score, _ := RankCandidates(src, []models.Track{live, studio})
	if best == nil || best.ID != "yt_studio" || score < AutoMatchThreshold {
		t.Fatalf("expected studio >= %.2f to beat live, got best=%+v score=%.3f", AutoMatchThreshold, best, score)
	}
}
