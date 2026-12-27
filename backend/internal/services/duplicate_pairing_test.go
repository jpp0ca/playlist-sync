package services

import (
	"testing"

	"playlist-sync/internal/models"
)

// A stale snapshot pairing both Spotify copies of a song with the same YT track must not
// leave the second YT copy (placeholder artist "Release") as a false add to Spotify.
func TestTwoWayDuplicateSnapshotPairingIsRepaired(t *testing.T) {
	sp := []models.Track{
		{ID: "sp1", Title: "Chasing Cars", Artists: []string{"Snow Patrol"}},
		{ID: "sp2", Title: "Chasing Cars", Artists: []string{"Snow Patrol"}},
	}
	yt := []models.Track{
		{ID: "yt1", Title: "Chasing Cars", Artists: []string{"Snow Patrol"}},
		{ID: "yt2", Title: "Chasing Cars", Artists: []string{"Release"}},
	}
	snapshot := []models.SnapshotEntry{
		{CanonicalKey: CanonicalKey(sp[0]), SpotifyTrackID: "sp1", YTMusicVideoID: "yt1"},
		{CanonicalKey: CanonicalKey(sp[1]), SpotifyTrackID: "sp2", YTMusicVideoID: "yt1"},
	}
	link := models.PlaylistLink{Direction: models.DirectionTwoWay, DeletionMode: models.DeletionModeAdditive}
	res := ComputeDiff(link, sp, yt, snapshot, nil)
	for _, op := range res.Ops {
		t.Fatalf("expected no ops, got %s for %s/%v", op.Action, op.SourceTrack.Title, op.SourceTrack.Artists)
	}
}

func TestBuildSearchQueryDropsPlaceholderArtist(t *testing.T) {
	q := BuildSearchQuery(models.Track{Title: "Chasing Cars", Artists: []string{"Release"}})
	if q != "Chasing Cars" {
		t.Fatalf("expected title-only query, got %q", q)
	}
}
