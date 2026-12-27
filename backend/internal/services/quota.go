package services

import (
	"context"
	"time"

	"playlist-sync/internal/models"
)

const DefaultYouTubeDailyQuotaLimit = 10000

var pacificTZ = loadPacificTZ()

func loadPacificTZ() *time.Location {
	loc, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		// Alpine images may omit tzdata; UTC-8 matches PST closely enough as a fallback.
		return time.FixedZone("PST", -8*3600)
	}
	return loc
}

func quotaDayAndReset(now time.Time) (string, time.Time) {
	pt := now.In(pacificTZ)
	day := pt.Format("2006-01-02")
	nextMidnightPT := time.Date(pt.Year(), pt.Month(), pt.Day()+1, 0, 0, 0, 0, pacificTZ)
	return day, nextMidnightPT.UTC()
}

func (s *SyncService) GetYouTubeQuotaStatus(ctx context.Context, userID string) (models.YouTubeQuotaStatus, error) {
	day, resetsAt := quotaDayAndReset(time.Now())
	used, err := s.store.GetYouTubeQuota(ctx, userID, day)
	if err != nil {
		return models.YouTubeQuotaStatus{}, err
	}
	remaining := DefaultYouTubeDailyQuotaLimit - used
	if remaining < 0 {
		remaining = 0
	}
	return models.YouTubeQuotaStatus{
		Day:        day,
		UnitsUsed:  used,
		DailyLimit: DefaultYouTubeDailyQuotaLimit,
		Remaining:  remaining,
		ResetsAt:   resetsAt,
	}, nil
}

func (s *SyncService) recordYouTubeQuota(userID string, units int) {
	day, _ := quotaDayAndReset(time.Now())
	_ = s.store.IncrementYouTubeQuota(context.Background(), userID, day, units)
}

func isPublicYTMusicMirrorSource(link models.PlaylistLink) bool {
	return link.IsPublicMirror && link.SourcePlatform != nil && *link.SourcePlatform == models.PlatformYTMusic
}
