package services

import (
	"testing"
	"time"

	"playlist-sync/internal/models"
)

func strPtr(s string) *string { return &s }

func TestTwoWayAdditiveNoPingPong(t *testing.T) {
	link := models.PlaylistLink{
		Direction:    models.DirectionTwoWay,
		DeletionMode: models.DeletionModeAdditive,
	}
	snap := []models.SnapshotEntry{
		{CanonicalKey: "song a::artist a", SpotifyTrackID: "sp1", YTMusicVideoID: "yt1", Title: "Song A", Artist: "Artist A"},
	}
	sp := []models.Track{
		{ID: "sp2", Title: "Song B", Artists: []string{"Artist B"}},
	}
	yt := []models.Track{
		{ID: "yt1", Title: "Song A", Artists: []string{"Artist A"}},
		{ID: "yt3", Title: "Song C", Artists: []string{"Artist C"}},
	}

	diff := ComputeDiff(link, sp, yt, snap, nil)
	if len(diff.Ops) != 2 {
		t.Fatalf("expected 2 adds (no delete, no ping-pong re-add), got %+v", diff.Ops)
	}
	got := map[string]string{}
	for _, op := range diff.Ops {
		got[op.SourceTrack.ID] = op.Action
	}
	if got["sp2"] != models.ActionAddToYTMusic || got["yt3"] != models.ActionAddToSpotify {
		t.Fatalf("unexpected ops: %+v", diff.Ops)
	}
}

func TestTwoWayMirrorDeletionAndConflictFlag(t *testing.T) {
	link := models.PlaylistLink{
		Direction:    models.DirectionTwoWay,
		DeletionMode: models.DeletionModeMirror,
	}
	snap := []models.SnapshotEntry{
		{CanonicalKey: "deleted song::artist a", SpotifyTrackID: "sp_del", YTMusicVideoID: "yt_del", Title: "Deleted Song", Artist: "Artist A"},
		{CanonicalKey: "replaced song::artist b", SpotifyTrackID: "sp_old", YTMusicVideoID: "yt_old", Title: "Replaced Song", Artist: "Artist B"},
	}
	sp := []models.Track{
		{ID: "sp_new_ver", Title: "Replaced Song", Artists: []string{"Artist B"}},
	}
	yt := []models.Track{
		{ID: "yt_del", Title: "Deleted Song", Artists: []string{"Artist A"}, SetVideoID: "set_del"},
		{ID: "yt_old", Title: "Replaced Song", Artists: []string{"Artist B"}, SetVideoID: "set_old"},
	}

	diff := ComputeDiff(link, sp, yt, snap, nil)
	if len(diff.Ops) != 2 {
		t.Fatalf("expected 1 removal + 1 conflict, got %+v", diff.Ops)
	}
	byAction := map[string]PlannedOp{}
	for _, op := range diff.Ops {
		byAction[op.Action] = op
	}
	if _, ok := byAction[models.ActionRemoveFromYTMusic]; !ok {
		t.Fatalf("expected non-conflicting removal on ytmusic, got %+v", diff.Ops)
	}
	if c, ok := byAction[models.ActionConflict]; !ok || c.SourceTrack.ID != "sp_new_ver" {
		t.Fatalf("expected conflict for replaced song, got %+v", diff.Ops)
	}
}

func TestPublicMirrorKeepUpdatingToggle(t *testing.T) {
	now := time.Now()
	linkPaused := models.PlaylistLink{
		IsPublicMirror: true,
		SourcePlatform: strPtr(models.PlatformSpotify),
		KeepUpdating:   false,
		LastSyncedAt:   &now,
	}
	snap := []models.SnapshotEntry{
		{CanonicalKey: "song a::artist a", SpotifyTrackID: "sp1", YTMusicVideoID: "yt1"},
	}
	sp := []models.Track{
		{ID: "sp2", Title: "Song B", Artists: []string{"Artist B"}},
	}
	yt := []models.Track{
		{ID: "yt1", Title: "Song A", Artists: []string{"Artist A"}, SetVideoID: "set1"},
	}

	pausedDiff := ComputeDiff(linkPaused, sp, yt, snap, nil)
	if len(pausedDiff.Ops) != 0 {
		t.Fatalf("expected no-op when keep_updating is false, got %+v", pausedDiff.Ops)
	}

	linkActive := linkPaused
	linkActive.KeepUpdating = true
	activeDiff := ComputeDiff(linkActive, sp, yt, snap, nil)
	if len(activeDiff.Ops) != 2 {
		t.Fatalf("expected 1 add + 1 remove when public mirror keep_updating is true, got %+v", activeDiff.Ops)
	}
}

func TestTwoWayFuzzyPairingAvoidsFalseAdds(t *testing.T) {
	link := models.PlaylistLink{
		Direction:    models.DirectionTwoWay,
		DeletionMode: models.DeletionModeAdditive,
	}
	sp := []models.Track{
		{ID: "sp1", Title: "Don't Lie", Artists: []string{"Black Eyed Peas"}},
		{ID: "sp2", Title: "Fuck You", Artists: []string{"CeeLo Green"}},
		{ID: "sp3", Title: "Girlfriend - Radio Edit", Artists: []string{"Avril Lavigne"}},
		{ID: "sp4", Title: "Two Is Better Than One (feat. Taylor Swift)", Artists: []string{"BOYS LIKE GIRLS", "Taylor Swift"}},
		{ID: "sp5", Title: "Chasing Cars", Artists: []string{"Snow Patrol"}},
		{ID: "sp6", Title: "Danza Kuduro (feat. Don Omar)", Artists: []string{"Lucenzo", "Don Omar"}},
		{ID: "sp_only", Title: "Truly Missing Song", Artists: []string{"Unique Artist"}},
	}
	yt := []models.Track{
		{ID: "yt1", Title: "Don't Lie", Artists: []string{"The Black Eyed Peas"}},
		{ID: "yt2", Title: "Fuck You", Artists: []string{"Cee-Lo Green"}},
		{ID: "yt3", Title: "Girlfriend (Radio Edit)", Artists: []string{"Avril Lavigne"}},
		{ID: "yt4", Title: "Two Is Better Than One (Album Version)", Artists: []string{"BOYS LIKE GIRLS"}},
		{ID: "yt5", Title: "Chasing Cars", Artists: []string{"Release"}},
		{ID: "yt6", Title: "Danza Kuduro (feat. Lucenzo)", Artists: []string{"Don Omar", "Lucenzo"}},
	}

	diff := ComputeDiff(link, sp, yt, nil, nil)
	if len(diff.Ops) != 1 || diff.Ops[0].SourceTrack.ID != "sp_only" || diff.Ops[0].Action != models.ActionAddToYTMusic {
		t.Fatalf("expected only sp_only to be added, got %+v", diff.Ops)
	}
	if len(diff.KeptSnapshot) != 6 {
		t.Fatalf("expected 6 paired snapshot entries, got %d", len(diff.KeptSnapshot))
	}
}
