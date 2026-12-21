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

const AutoMatchThreshold = 0.78

var noiseTagRe = regexp.MustCompile(`(?i)[\(\[](feat\.?|ft\.?|official\s*(music\s*)?(video|audio)|lyric(s)?\s*video|audio|hd|4k|remaster(ed)?(\s*\d{4})?|explicit|clean)[^\)\]]*[\)\]]`)

func NormalizeText(s string) string {
	cleaned := noiseTagRe.ReplaceAllString(s, " ")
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

func PrimaryArtist(t models.Track) string {
	if len(t.Artists) == 0 {
		return ""
	}
	return t.Artists[0]
}

func CanonicalKey(t models.Track) string {
	return NormalizeText(t.Title) + "::" + NormalizeText(PrimaryArtist(t))
}

func BuildSearchQuery(t models.Track) string {
	artist := PrimaryArtist(t)
	if artist == "" {
		return strings.TrimSpace(t.Title)
	}
	return fmt.Sprintf("%s %s", strings.TrimSpace(t.Title), strings.TrimSpace(artist))
}

func MatchConfidence(source, candidate models.Track) float64 {
	if source.ISRC != "" && candidate.ISRC != "" && strings.EqualFold(source.ISRC, candidate.ISRC) {
		return 1.0
	}

	titleScore := tokenSimilarity(NormalizeText(source.Title), NormalizeText(candidate.Title))
	artistScore := artistSimilarity(source.Artists, candidate.Artists)
	durationScore := durationSimilarity(source.DurationMS, candidate.DurationMS)

	score := 0.55*titleScore + 0.30*artistScore + 0.15*durationScore
	return math.Round(score*1000) / 1000
}

func RankCandidates(source models.Track, candidates []models.Track) (*models.Track, float64, []models.Track) {
	if len(candidates) == 0 {
		return nil, 0, []models.Track{}
	}
	type scored struct {
		track models.Track
		score float64
	}
	list := make([]scored, 0, len(candidates))
	for _, cand := range candidates {
		list = append(list, scored{track: cand, score: MatchConfidence(source, cand)})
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
		nx := NormalizeText(x)
		for _, y := range b {
			score := tokenSimilarity(nx, NormalizeText(y))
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
