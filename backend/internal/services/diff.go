package services

import "playlist-sync/internal/models"

type PlannedOp struct {
	Action         string
	SourcePlatform string
	TargetPlatform string
	SourceTrack    models.Track
	MatchedTrack   *models.Track
}

type DiffResult struct {
	Ops          []PlannedOp
	KeptSnapshot []models.SnapshotEntry
}

func ComputeDiff(
	link models.PlaylistLink,
	spTracks []models.Track,
	ytTracks []models.Track,
	snapshot []models.SnapshotEntry,
	mappings []models.TrackMapping,
) DiffResult {
	res := DiffResult{
		Ops:          make([]PlannedOp, 0),
		KeptSnapshot: make([]models.SnapshotEntry, 0),
	}

	// Build lookup maps.
	spByID := make(map[string]models.Track, len(spTracks))
	ytByID := make(map[string]models.Track, len(ytTracks))
	spByKey := make(map[string][]models.Track)
	ytByKey := make(map[string][]models.Track)

	for _, t := range spTracks {
		spByID[t.ID] = t
		key := CanonicalKey(t)
		spByKey[key] = append(spByKey[key], t)
	}
	for _, t := range ytTracks {
		ytByID[t.ID] = t
		key := CanonicalKey(t)
		ytByKey[key] = append(ytByKey[key], t)
	}

	spToYT := make(map[string]string, len(mappings)+len(snapshot))
	ytToSP := make(map[string]string, len(mappings)+len(snapshot))
	for _, m := range mappings {
		if m.SpotifyTrackID != "" && m.YTMusicVideoID != "" {
			spToYT[m.SpotifyTrackID] = m.YTMusicVideoID
			ytToSP[m.YTMusicVideoID] = m.SpotifyTrackID
		}
	}
	for _, e := range snapshot {
		if e.SpotifyTrackID != "" && e.YTMusicVideoID != "" {
			if _, ok := spToYT[e.SpotifyTrackID]; !ok {
				spToYT[e.SpotifyTrackID] = e.YTMusicVideoID
			}
			if _, ok := ytToSP[e.YTMusicVideoID]; !ok {
				ytToSP[e.YTMusicVideoID] = e.SpotifyTrackID
			}
		}
	}

	// Public mirror mode: one-way from SourcePlatform to owned target.
	// First sync copies tracks; subsequent syncs mirror adds and removals only if KeepUpdating is true.
	if link.IsPublicMirror {
		isFirstSync := link.LastSyncedAt == nil && len(snapshot) == 0
		if !isFirstSync && !link.KeepUpdating {
			res.KeptSnapshot = snapshot
			return res
		}
		source := models.PlatformSpotify
		if link.SourcePlatform != nil && *link.SourcePlatform != "" {
			source = *link.SourcePlatform
		}
		return computeOneWay(source, true, spTracks, ytTracks, spByID, ytByID, spByKey, ytByKey, snapshot, spToYT, ytToSP)
	}

	switch link.Direction {
	case models.DirectionSpotifyToYTMusic:
		return computeOneWay(
			models.PlatformSpotify,
			link.DeletionMode == models.DeletionModeMirror,
			spTracks, ytTracks, spByID, ytByID, spByKey, ytByKey, snapshot, spToYT, ytToSP,
		)
	case models.DirectionYTMusicToSpotify:
		return computeOneWay(
			models.PlatformYTMusic,
			link.DeletionMode == models.DeletionModeMirror,
			spTracks, ytTracks, spByID, ytByID, spByKey, ytByKey, snapshot, spToYT, ytToSP,
		)
	default:
		return computeTwoWay(
			link.DeletionMode == models.DeletionModeMirror,
			spTracks, ytTracks, spByID, ytByID, spByKey, ytByKey, snapshot, spToYT, ytToSP,
		)
	}
}

func computeOneWay(
	source string,
	mirrorDeletions bool,
	spTracks, ytTracks []models.Track,
	spByID, ytByID map[string]models.Track,
	spByKey, ytByKey map[string][]models.Track,
	snapshot []models.SnapshotEntry,
	spToYT, ytToSP map[string]string,
) DiffResult {
	res := DiffResult{
		Ops:          make([]PlannedOp, 0),
		KeptSnapshot: make([]models.SnapshotEntry, 0),
	}

	srcTracks, dstByID, dstByKey, srcToDst := spTracks, ytByID, ytByKey, spToYT
	dstPlatform := models.PlatformYTMusic
	addAction := models.ActionAddToYTMusic
	rmAction := models.ActionRemoveFromYTMusic
	if source == models.PlatformYTMusic {
		srcTracks, dstByID, dstByKey, srcToDst = ytTracks, spByID, spByKey, ytToSP
		dstPlatform = models.PlatformSpotify
		addAction = models.ActionAddToSpotify
		rmAction = models.ActionRemoveFromSpotify
	}

	matchedDst := make(map[string]bool)
	unmatchedSrc := make([]models.Track, 0)
	dstTracks := ytTracks
	if source == models.PlatformYTMusic {
		dstTracks = spTracks
	}
	for _, st := range srcTracks {
		if dstID, ok := srcToDst[st.ID]; ok {
			if dt, exists := dstByID[dstID]; exists {
				matchedDst[dt.ID] = true
				res.KeptSnapshot = append(res.KeptSnapshot, buildSnapshotEntry(source, st, dt))
				continue
			}
		}
		key := CanonicalKey(st)
		if cands := dstByKey[key]; len(cands) > 0 {
			dt := cands[0]
			matchedDst[dt.ID] = true
			res.KeptSnapshot = append(res.KeptSnapshot, buildSnapshotEntry(source, st, dt))
			continue
		}
		unmatchedSrc = append(unmatchedSrc, st)
	}

	// Fuzzy pairing pass against still-unmatched target tracks already in the playlist.
	for _, st := range unmatchedSrc {
		if dt, ok := bestUnmatchedPair(st, dstTracks, matchedDst); ok {
			matchedDst[dt.ID] = true
			res.KeptSnapshot = append(res.KeptSnapshot, buildSnapshotEntry(source, st, dt))
			continue
		}
		res.Ops = append(res.Ops, PlannedOp{
			Action:         addAction,
			SourcePlatform: source,
			TargetPlatform: dstPlatform,
			SourceTrack:    st,
		})
	}

	if mirrorDeletions && len(snapshot) > 0 {
		for _, entry := range snapshot {
			if source == models.PlatformSpotify {
				_, inSrc := spByID[entry.SpotifyTrackID]
				dt, inDst := ytByID[entry.YTMusicVideoID]
				if !inSrc && inDst && !matchedDst[dt.ID] {
					copyDT := dt
					res.Ops = append(res.Ops, PlannedOp{
						Action:         rmAction,
						SourcePlatform: source,
						TargetPlatform: dstPlatform,
						SourceTrack:    dt,
						MatchedTrack:   &copyDT,
					})
				}
			} else {
				_, inSrc := ytByID[entry.YTMusicVideoID]
				dt, inDst := spByID[entry.SpotifyTrackID]
				if !inSrc && inDst && !matchedDst[dt.ID] {
					copyDT := dt
					res.Ops = append(res.Ops, PlannedOp{
						Action:         rmAction,
						SourcePlatform: source,
						TargetPlatform: dstPlatform,
						SourceTrack:    dt,
						MatchedTrack:   &copyDT,
					})
				}
			}
		}
	}

	return res
}

func computeTwoWay(
	mirrorDeletions bool,
	spTracks, ytTracks []models.Track,
	spByID, ytByID map[string]models.Track,
	spByKey, ytByKey map[string][]models.Track,
	snapshot []models.SnapshotEntry,
	spToYT, ytToSP map[string]string,
) DiffResult {
	res := DiffResult{
		Ops:          make([]PlannedOp, 0),
		KeptSnapshot: make([]models.SnapshotEntry, 0),
	}

	handledSP := make(map[string]bool)
	handledYT := make(map[string]bool)
	snapKeys := make(map[string]bool)

	for _, entry := range snapshot {
		if entry.CanonicalKey != "" {
			snapKeys[entry.CanonicalKey] = true
		}
		spT, inSP := spByID[entry.SpotifyTrackID]
		ytT, inYT := ytByID[entry.YTMusicVideoID]

		if inSP && inYT {
			if handledSP[spT.ID] || handledYT[ytT.ID] {
				// Duplicate pairing (one track mapped to two counterparts); let the pairing passes re-pair it.
				continue
			}
			handledSP[spT.ID] = true
			handledYT[ytT.ID] = true
			res.KeptSnapshot = append(res.KeptSnapshot, entry)
			continue
		}
		if !inSP && !inYT {
			// Both sides deleted it; agree to drop from snapshot.
			continue
		}
		if !inSP && inYT {
			handledYT[ytT.ID] = true
			// Conflict if Spotify replaced this song with a different version having the same canonical key.
			if replacement := findUnmappedReplacement(spByKey[entry.CanonicalKey], handledSP); replacement != nil {
				handledSP[replacement.ID] = true
				ytCopy := ytT
				res.Ops = append(res.Ops, PlannedOp{
					Action:         models.ActionConflict,
					SourcePlatform: models.PlatformSpotify,
					TargetPlatform: models.PlatformYTMusic,
					SourceTrack:    *replacement,
					MatchedTrack:   &ytCopy,
				})
				continue
			}
			if mirrorDeletions {
				ytCopy := ytT
				res.Ops = append(res.Ops, PlannedOp{
					Action:         models.ActionRemoveFromYTMusic,
					SourcePlatform: models.PlatformSpotify,
					TargetPlatform: models.PlatformYTMusic,
					SourceTrack:    ytT,
					MatchedTrack:   &ytCopy,
				})
			} else {
				// Keep entry in snapshot so additive_only does not ping-pong the track back to Spotify.
				res.KeptSnapshot = append(res.KeptSnapshot, entry)
			}
			continue
		}
		if inSP && !inYT {
			handledSP[spT.ID] = true
			if replacement := findUnmappedReplacement(ytByKey[entry.CanonicalKey], handledYT); replacement != nil {
				handledYT[replacement.ID] = true
				spCopy := spT
				res.Ops = append(res.Ops, PlannedOp{
					Action:         models.ActionConflict,
					SourcePlatform: models.PlatformYTMusic,
					TargetPlatform: models.PlatformSpotify,
					SourceTrack:    *replacement,
					MatchedTrack:   &spCopy,
				})
				continue
			}
			if mirrorDeletions {
				spCopy := spT
				res.Ops = append(res.Ops, PlannedOp{
					Action:         models.ActionRemoveFromSpotify,
					SourcePlatform: models.PlatformYTMusic,
					TargetPlatform: models.PlatformSpotify,
					SourceTrack:    spT,
					MatchedTrack:   &spCopy,
				})
			} else {
				res.KeptSnapshot = append(res.KeptSnapshot, entry)
			}
		}
	}

	// Pair remaining tracks already present on both sides via known mappings or canonical key.
	for _, spT := range spTracks {
		if handledSP[spT.ID] {
			continue
		}
		if ytID, ok := spToYT[spT.ID]; ok {
			if ytT, exists := ytByID[ytID]; exists && !handledYT[ytT.ID] {
				handledSP[spT.ID] = true
				handledYT[ytT.ID] = true
				res.KeptSnapshot = append(res.KeptSnapshot, buildSnapshotEntry(models.PlatformSpotify, spT, ytT))
				continue
			}
		}
		if cands := ytByKey[CanonicalKey(spT)]; len(cands) > 0 {
			for _, ytT := range cands {
				if !handledYT[ytT.ID] {
					handledSP[spT.ID] = true
					handledYT[ytT.ID] = true
					res.KeptSnapshot = append(res.KeptSnapshot, buildSnapshotEntry(models.PlatformSpotify, spT, ytT))
					break
				}
			}
		}
	}

	// Fuzzy pairing pass for tracks already present on both sides with minor title/artist differences.
	for _, spT := range spTracks {
		if handledSP[spT.ID] {
			continue
		}
		if ytT, ok := bestUnmatchedPair(spT, ytTracks, handledYT); ok {
			handledSP[spT.ID] = true
			handledYT[ytT.ID] = true
			res.KeptSnapshot = append(res.KeptSnapshot, buildSnapshotEntry(models.PlatformSpotify, spT, ytT))
		}
	}

	// New additions on Spotify -> YT Music.
	for _, spT := range spTracks {
		if handledSP[spT.ID] {
			continue
		}
		if snapKeys[CanonicalKey(spT)] && !mirrorDeletions {
			continue
		}
		res.Ops = append(res.Ops, PlannedOp{
			Action:         models.ActionAddToYTMusic,
			SourcePlatform: models.PlatformSpotify,
			TargetPlatform: models.PlatformYTMusic,
			SourceTrack:    spT,
		})
	}

	// New additions on YT Music -> Spotify.
	for _, ytT := range ytTracks {
		if handledYT[ytT.ID] {
			continue
		}
		if snapKeys[CanonicalKey(ytT)] && !mirrorDeletions {
			continue
		}
		res.Ops = append(res.Ops, PlannedOp{
			Action:         models.ActionAddToSpotify,
			SourcePlatform: models.PlatformYTMusic,
			TargetPlatform: models.PlatformSpotify,
			SourceTrack:    ytT,
		})
	}

	return res
}

func bestUnmatchedPair(src models.Track, targets []models.Track, handled map[string]bool) (models.Track, bool) {
	var best models.Track
	bestScore := 0.0
	for _, cand := range targets {
		if handled[cand.ID] {
			continue
		}
		score := ExistingPairScore(src, cand)
		if score > bestScore {
			bestScore = score
			best = cand
		}
	}
	return best, bestScore > 0
}

func findUnmappedReplacement(candidates []models.Track, handled map[string]bool) *models.Track {
	for i := range candidates {
		if !handled[candidates[i].ID] {
			c := candidates[i]
			return &c
		}
	}
	return nil
}

func buildSnapshotEntry(source string, src, dst models.Track) models.SnapshotEntry {
	sp, yt := src, dst
	if source == models.PlatformYTMusic {
		sp, yt = dst, src
	}
	return models.SnapshotEntry{
		CanonicalKey:   CanonicalKey(sp),
		SpotifyTrackID: sp.ID,
		YTMusicVideoID: yt.ID,
		Title:          sp.Title,
		Artist:         PrimaryArtist(sp),
		DurationMS:     sp.DurationMS,
	}
}
