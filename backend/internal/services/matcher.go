package services

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"playlist-sync/internal/models"
)

const (
	AutoMatchThreshold = 0.85
	PairMatchThreshold = 0.72
)

var (
	noiseTagRe     = regexp.MustCompile(`(?i)[\(\[](feat\.?|ft\.?|official\s*(music\s*)?(video|audio)|lyric(s)?\s*video|audio|hd|4k|remaster(ed)?(\s*\d{4})?|\d{4}\s*remaster(ed)?|radio\s*edit|album\s*version|single(\s*version)?|from\s+[^)\]]+|interlude|explicit|clean)[^\)\]]*[\)\]]`)
	dashSuffixRe   = regexp.MustCompile(`(?i)\s+-\s+((\d{4}\s+)?remaster(ed)?(\s*\d{4})?|single(\s+version)?|radio\s+edit|album\s+version|mono|stereo|explicit|clean|feat\.?\s+.*|ft\.?\s+.*|from\s+.*)$`)
	versionNoiseRe = regexp.MustCompile(`(?i)\b(live|karaoke|tribute|cover|remix|slowed|reverb|instrumental|acoustic)\b`)
)

func CleanTitleForSearch(title string) string {
	cleaned := dashSuffixRe.ReplaceAllString(title, "")
	cleaned = noiseTagRe.ReplaceAllString(cleaned, " ")
	return strings.Join(strings.Fields(cleaned), " ")
}

func NormalizeText(s string) string {
	cleaned := dashSuffixRe.ReplaceAllString(s, " ")
	cleaned = noiseTagRe.ReplaceAllString(cleaned, " ")
	cleaned = strings.ToLower(cleaned)
	var b strings.Builder
	b.Grow(len(cleaned))
	lastSpace := false
	for _, r := range cleaned {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastSpace = false
		} else if !lastSpace {
			b.WriteByte(' ')
			lastSpace = true
		}
	}
	return strings.TrimSpace(b.String())
}

func NormalizeArtist(s string) string {
	n := NormalizeText(s)
	return strings.TrimPrefix(n, "the ")
}

func IsPlaceholderArtist(artists []string) bool {
	if len(artists) == 0 {
		return true
	}
	first := strings.TrimSpace(strings.ToLower(artists[0]))
	return first == "" || first == "release" || first == "various artists"
}

func PrimaryArtist(t models.Track) string {
	if len(t.Artists) == 0 {
		return ""
	}
	return t.Artists[0]
}

func CanonicalKey(t models.Track) string {
	return NormalizeText(t.Title) + "::" + NormalizeArtist(PrimaryArtist(t))
}

func BuildSearchQuery(t models.Track) string {
	title := CleanTitleForSearch(t.Title)
	artist := strings.TrimSpace(PrimaryArtist(t))
	if artist == "" || IsPlaceholderArtist(t.Artists) {
		return title
	}
	return fmt.Sprintf("%s %s", title, artist)
}

func BuildFallbackSearchQuery(t models.Track) string {
	title := CleanTitleForSearch(t.Title)
	artist := strings.TrimSpace(PrimaryArtist(t))
	if artist == "" || IsPlaceholderArtist(t.Artists) {
		return title
	}
	return fmt.Sprintf("%s - %s", artist, title)
}

func MatchConfidence(source, candidate models.Track) float64 {
	if source.ISRC != "" && candidate.ISRC != "" && strings.EqualFold(source.ISRC, candidate.ISRC) {
		return 1.0
	}

	titleScore := tokenSimilarity(NormalizeText(source.Title), NormalizeText(candidate.Title))
	artistScore := artistSimilarity(source.Artists, candidate.Artists)
	durationScore := durationSimilarity(source.DurationMS, candidate.DurationMS)

	// Weight title + artist heavily (95%); duration only breaks ties between valid recordings.
	score := 0.58*titleScore + 0.37*artistScore + 0.05*durationScore

	// Penalize live/cover/karaoke/remix versions when the source track is not one.
	if versionNoiseRe.MatchString(candidate.Title) && !versionNoiseRe.MatchString(source.Title) {
		score -= 0.15
	}
	if score < 0 {
		score = 0
	}
	return math.Round(score*1000) / 1000
}

// ExistingPairScore scores two tracks already present inside linked playlists to avoid false re-adds.
func ExistingPairScore(a, b models.Track) float64 {
	score := MatchConfidence(a, b)
	if score >= PairMatchThreshold {
		return score
	}
	// Handle YT Music auto-generated placeholder artists like "Release" when title matches identically.
	ntA, ntB := NormalizeText(a.Title), NormalizeText(b.Title)
	if ntA != "" && ntA == ntB && (IsPlaceholderArtist(a.Artists) || IsPlaceholderArtist(b.Artists)) {
		return 0.80
	}
	return 0
}

func RankCandidates(source models.Track, candidates []models.Track) (*models.Track, float64, []models.Track) {
	if len(candidates) == 0 {
		return nil, 0, []models.Track{}
	}
	type scored struct {
		track models.Track
		score float64
	}
	seen := make(map[string]bool, len(candidates))
	list := make([]scored, 0, len(candidates))
	for _, cand := range candidates {
		if cand.ID == "" || seen[cand.ID] {
			continue
		}
		seen[cand.ID] = true
		list = append(list, scored{track: cand, score: MatchConfidence(source, cand)})
	}
	if len(list) == 0 {
		return nil, 0, []models.Track{}
	}
	sort.SliceStable(list, func(i, j int) bool {
		return list[i].score > list[j].score
	})

	ranked := make([]models.Track, 0, len(list))
	for _, s := range list {
		ranked = append(ranked, s.track)
	}
	best := ranked[0]
	return &best, list[0].score, ranked
}

func tokenSimilarity(a, b string) float64 {
	if a == "" || b == "" {
		return 0
	}
	if a == b {
		return 1.0
	}
	setA := toTokenSet(a)
	setB := toTokenSet(b)
	inter := 0
	for tok := range setA {
		if setB[tok] {
			inter++
		}
	}
	union := len(setA) + len(setB) - inter
	if union == 0 {
		return 0
	}
	jaccard := float64(inter) / float64(union)
	minLen := len(setA)
	if len(setB) < minLen {
		minLen = len(setB)
	}
	containment := float64(inter) / float64(minLen)
	return 0.65*jaccard + 0.35*containment
}

func artistSimilarity(a, b []string) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	best := 0.0
	for _, x := range a {
		nx := NormalizeArtist(x)
		compactX := strings.ReplaceAll(nx, " ", "")
		for _, y := range b {
			ny := NormalizeArtist(y)
			if compactX != "" && compactX == strings.ReplaceAll(ny, " ", "") {
				return 1.0
			}
			score := tokenSimilarity(nx, ny)
			if score > best {
				best = score
			}
		}
	}
	return best
}

func durationSimilarity(aMS, bMS int) float64 {
	if aMS <= 0 || bMS <= 0 {
		return 0.5
	}
	diff := aMS - bMS
	if diff < 0 {
		diff = -diff
	}
	switch {
	case diff <= 2000:
		return 1.0
	case diff <= 5000:
		return 0.75
	case diff <= 10000:
		return 0.4
	default:
		return 0.0
	}
}

func toTokenSet(s string) map[string]bool {
	set := make(map[string]bool)
	for _, tok := range strings.Fields(s) {
		set[tok] = true
	}
	return set
}
