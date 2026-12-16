package inventory

import (
	"fmt"
	"path"
	"sort"
	"strings"
	"unicode"

	"github.com/nuxencs/seigo/internal/id"
	"github.com/nuxencs/seigo/internal/providers"
)

func Match(items []ServerItem, manual []ManualLink, pathMatching bool) MatchResult {
	return MatchWithDismissals(items, manual, nil, pathMatching)
}

// MatchWithDismissals keeps dismissed pairs separate until the operator restores them.
func MatchWithDismissals(items []ServerItem, manual, dismissed []ManualLink, pathMatching bool) MatchResult {
	ordered := append([]ServerItem(nil), items...)
	sort.Slice(ordered, func(left, right int) bool { return ordered[left].ID < ordered[right].ID })
	normalizedSeries := make([]string, len(ordered))
	index := make(map[string]int, len(ordered))
	parents := make([]int, len(ordered))
	manualMembers := make([]bool, len(ordered))
	for position := range ordered {
		index[ordered[position].ID] = position
		parents[position] = position
		if ordered[position].MediaType == providers.MediaEpisode && ordered[position].SeriesTitle != "" {
			normalizedSeries[position] = normalizeTitle(ordered[position].SeriesTitle)
		}
		ordered[position].DirectIDs = sortedProviderIDs(ordered[position].DirectIDs)
		ordered[position].SeriesIDs = sortedProviderIDs(ordered[position].SeriesIDs)
	}
	var find func(int) int
	find = func(value int) int {
		if parents[value] != value {
			parents[value] = find(parents[value])
		}
		return parents[value]
	}
	// Track rejected neighbors by component so indirect matches cannot restore a dismissed pair.
	blocked := make(map[int]map[int]bool)
	for _, pair := range dismissed {
		left, leftOK := index[pair.LeftID]
		right, rightOK := index[pair.RightID]
		if !leftOK || !rightOK {
			continue
		}
		if blocked[left] == nil {
			blocked[left] = make(map[int]bool)
		}
		if blocked[right] == nil {
			blocked[right] = make(map[int]bool)
		}
		blocked[left][right], blocked[right][left] = true, true
	}
	union := func(left, right int) {
		leftRoot, rightRoot := find(left), find(right)
		if leftRoot == rightRoot || blocked[leftRoot][rightRoot] {
			return
		}
		if ordered[leftRoot].ID > ordered[rightRoot].ID {
			leftRoot, rightRoot = rightRoot, leftRoot
		}
		parents[rightRoot] = leftRoot
		if len(blocked[rightRoot]) > 0 && blocked[leftRoot] == nil {
			blocked[leftRoot] = make(map[int]bool)
		}
		for neighbor := range blocked[rightRoot] {
			delete(blocked[neighbor], rightRoot)
			blocked[neighbor][leftRoot] = true
			blocked[leftRoot][neighbor] = true
		}
		delete(blocked, rightRoot)
	}

	for _, link := range manual {
		left, leftOK := index[link.LeftID]
		right, rightOK := index[link.RightID]
		if leftOK && rightOK {
			union(left, right)
			manualMembers[left] = true
			manualMembers[right] = true
		}
	}

	candidates := make([]Candidate, 0)
	dismissedPairs := make(map[ManualLink]bool, len(dismissed))
	for _, pair := range dismissed {
		left, right := orderedPair(pair.LeftID, pair.RightID)
		dismissedPairs[ManualLink{LeftID: left, RightID: right}] = true
		a, aOK := index[left]
		b, bOK := index[right]
		if aOK && bOK {
			candidates = append(candidates, newCandidate(ordered[a], ordered[b], MatchSuggested, "Match dismissed by operator", "Restore to review this pair again"))
		}
	}
	statuses := make([]MatchStatus, len(ordered))
	reasons := make([]string, len(ordered))
	for _, pair := range plausiblePairs(ordered, normalizedSeries, pathMatching) {
		left, right := pair.left, pair.right
		a, b := ordered[left], ordered[right]
		if len(dismissedPairs) > 0 && dismissedPairs[ManualLink{LeftID: a.ID, RightID: b.ID}] {
			continue
		}
		if find(left) == find(right) && (manualMembers[left] || manualMembers[right]) {
			continue
		}
		pathMatch := pathMatching && a.NormalizedPath != "" && a.NormalizedPath == b.NormalizedPath
		if pathMatch && sameStorageGroup(a, b) {
			union(left, right)
			reason := "Exact path within shared storage group"
			reasons[left], reasons[right] = reason, reason
			continue
		}
		titleMatch := titleIdentityNormalized(a, b, normalizedSeries[left], normalizedSeries[right])
		strongMatch, strongReason := exactStrongIdentity(a, b)
		conflict, conflictEvidence := strongConflict(a, b)
		if strongMatch && !conflict {
			union(left, right)
			reasons[left], reasons[right] = strongReason, strongReason
			continue
		}
		if conflict && (strongMatch || pathMatch || titleMatch) {
			candidate := newCandidate(a, b, MatchConflict, "Strong provider IDs disagree", conflictEvidence)
			candidates = append(candidates, candidate)
			statuses[left], statuses[right] = MatchConflict, MatchConflict
			continue
		}
		if pathMatch {
			union(left, right)
			reason := "Exact normalized media path"
			reasons[left], reasons[right] = reason, reason
			continue
		}
		if titleMatch {
			candidate := newCandidate(a, b, MatchSuggested, "Title and year require Operator review", titleEvidence(a))
			candidates = append(candidates, candidate)
			if statuses[left] != MatchConflict {
				statuses[left] = MatchSuggested
			}
			if statuses[right] != MatchConflict {
				statuses[right] = MatchSuggested
			}
		}
	}

	componentSize := make([]int, len(ordered))
	componentManual := make([]bool, len(ordered))
	for position := range ordered {
		root := find(position)
		componentSize[root]++
		if manualMembers[position] {
			componentManual[root] = true
		}
	}
	canonicalByRoot := make([]string, len(ordered))
	decisions := make([]Decision, len(ordered))
	for position, item := range ordered {
		root := find(position)
		status := statuses[position]
		reason := reasons[position]
		if componentSize[root] > 1 {
			status = MatchAutomatic
			if componentManual[root] {
				status = MatchManual
				reason = "Approved manual match"
			}
		} else if status == "" {
			status = MatchUnmatched
			reason = "No exact identity evidence"
		}
		canonicalID := canonicalByRoot[root]
		if canonicalID == "" {
			canonicalID = id.Derive("canonical-media", ordered[root].ID)
			canonicalByRoot[root] = canonicalID
		}
		decisions[position] = Decision{
			ServerItemID: item.ID, CanonicalID: canonicalID,
			Status: status, Reason: reason,
		}
	}
	sort.Slice(candidates, func(left, right int) bool { return candidates[left].ID < candidates[right].ID })
	return MatchResult{Decisions: decisions, Candidates: candidates}
}

type itemPair struct {
	left  int
	right int
}

type identityBucketKey struct {
	mediaType providers.MediaType
	namespace string
	value     string
	season    int
	episode   int
}

type pathBucketKey struct {
	mediaType      providers.MediaType
	normalizedPath string
}

type titleBucketKey struct {
	mediaType        providers.MediaType
	normalizedTitle  string
	normalizedSeries string
	year             int
	season           int
	episode          int
}

func plausiblePairs(items []ServerItem, normalizedSeries []string, pathMatching bool) []itemPair {
	identityBuckets := make(map[identityBucketKey][]int, len(items)*2)
	var pathBuckets map[pathBucketKey][]int
	if pathMatching {
		pathBuckets = make(map[pathBucketKey][]int, len(items))
	}
	titleBuckets := make(map[titleBucketKey][]int, len(items))
	for index, item := range items {
		identityIDs := item.DirectIDs
		season, episode := 0, 0
		if item.MediaType == providers.MediaEpisode {
			season, episode = item.SeasonNumber, item.EpisodeNumber
			identityIDs = item.SeriesIDs
		}
		for _, providerID := range identityIDs {
			key := identityBucketKey{
				mediaType: item.MediaType, namespace: providerID.Namespace, value: providerID.Value,
				season: season, episode: episode,
			}
			bucket := identityBuckets[key]
			if len(bucket) == 0 || bucket[len(bucket)-1] != index {
				identityBuckets[key] = append(bucket, index)
			}
		}
		if pathMatching && item.NormalizedPath != "" {
			key := pathBucketKey{mediaType: item.MediaType, normalizedPath: item.NormalizedPath}
			pathBuckets[key] = append(pathBuckets[key], index)
		}
		if item.NormalizedTitle != "" && item.Year != 0 {
			key := titleBucketKey{
				mediaType: item.MediaType, normalizedTitle: item.NormalizedTitle, year: item.Year,
			}
			if item.MediaType == providers.MediaEpisode {
				key.normalizedSeries = normalizedSeries[index]
				key.season = item.SeasonNumber
				key.episode = item.EpisodeNumber
			}
			titleBuckets[key] = append(titleBuckets[key], index)
		}
	}

	pairSet := make(map[itemPair]struct{}, len(items))
	addBucketPairs := func(positions []int) {
		if len(positions) < 2 {
			return
		}
		for left := range positions {
			leftIndex := positions[left]
			for right := left + 1; right < len(positions); right++ {
				rightIndex := positions[right]
				if items[leftIndex].ConnectionID == items[rightIndex].ConnectionID || items[leftIndex].MediaType != items[rightIndex].MediaType {
					continue
				}
				pairSet[itemPair{left: leftIndex, right: rightIndex}] = struct{}{}
			}
		}
	}
	for _, positions := range identityBuckets {
		addBucketPairs(positions)
	}
	for _, positions := range pathBuckets {
		addBucketPairs(positions)
	}
	for _, positions := range titleBuckets {
		addBucketPairs(positions)
	}
	pairs := make([]itemPair, 0, len(pairSet))
	for pair := range pairSet {
		pairs = append(pairs, pair)
	}
	sort.Slice(pairs, func(left, right int) bool {
		if pairs[left].left != pairs[right].left {
			return pairs[left].left < pairs[right].left
		}
		return pairs[left].right < pairs[right].right
	})
	return pairs
}

func sortedProviderIDs(values []providers.ProviderID) []providers.ProviderID {
	if len(values) < 2 {
		return values
	}
	sorted := true
	for i := 1; i < len(values); i++ {
		if values[i-1].Namespace > values[i].Namespace ||
			(values[i-1].Namespace == values[i].Namespace && values[i-1].Value > values[i].Value) {
			sorted = false
			break
		}
	}
	if sorted {
		return values
	}
	copyValues := append([]providers.ProviderID(nil), values...)
	sort.Slice(copyValues, func(left, right int) bool {
		if copyValues[left].Namespace == copyValues[right].Namespace {
			return copyValues[left].Value < copyValues[right].Value
		}
		return copyValues[left].Namespace < copyValues[right].Namespace
	})
	return copyValues
}

func exactStrongIdentity(left, right ServerItem) (bool, string) {
	if left.MediaType == providers.MediaEpisode {
		if left.SeasonNumber != right.SeasonNumber || left.EpisodeNumber != right.EpisodeNumber {
			return false, ""
		}
		if sharedID(left.SeriesIDs, right.SeriesIDs) {
			return true, fmt.Sprintf("Exact series provider ID and S%02dE%02d", left.SeasonNumber, left.EpisodeNumber)
		}
		return false, ""
	}
	if sharedID(left.DirectIDs, right.DirectIDs) {
		return true, "Exact provider ID"
	}
	return false, ""
}

func strongConflict(left, right ServerItem) (bool, string) {
	leftIDs, rightIDs := left.DirectIDs, right.DirectIDs
	if left.MediaType == providers.MediaEpisode {
		leftIDs, rightIDs = left.SeriesIDs, right.SeriesIDs
	}
	return strongConflictFor(leftIDs, rightIDs)
}

func strongConflictFor(leftIDs, rightIDs []providers.ProviderID) (bool, string) {
	if len(leftIDs) == 0 || len(rightIDs) == 0 {
		return false, ""
	}
	var conflicts []string
	i, j := 0, 0
	for i < len(leftIDs) && j < len(rightIDs) {
		leftNS, rightNS := leftIDs[i].Namespace, rightIDs[j].Namespace
		if leftNS < rightNS {
			for i < len(leftIDs) && leftIDs[i].Namespace == leftNS {
				i++
			}
			continue
		}
		if rightNS < leftNS {
			for j < len(rightIDs) && rightIDs[j].Namespace == rightNS {
				j++
			}
			continue
		}
		iEnd := i + 1
		for iEnd < len(leftIDs) && leftIDs[iEnd].Namespace == leftNS {
			iEnd++
		}
		jEnd := j + 1
		for jEnd < len(rightIDs) && rightIDs[jEnd].Namespace == rightNS {
			jEnd++
		}
		shared := false
		for li := i; li < iEnd && !shared; li++ {
			for rj := j; rj < jEnd; rj++ {
				if leftIDs[li].Value == rightIDs[rj].Value {
					shared = true
					break
				}
			}
		}
		if !shared {
			conflicts = append(conflicts, strings.ToUpper(leftNS)+" values differ")
		}
		i, j = iEnd, jEnd
	}
	if len(conflicts) == 0 {
		return false, ""
	}
	return true, strings.Join(conflicts, "; ")
}

func sameStorageGroup(left, right ServerItem) bool {
	leftGroup := strings.TrimSpace(left.StorageGroup)
	return leftGroup != "" && strings.EqualFold(leftGroup, strings.TrimSpace(right.StorageGroup))
}

func sharedID(left, right []providers.ProviderID) bool {
	if len(left) == 0 || len(right) == 0 {
		return false
	}
	if len(left) <= 6 && len(right) <= 6 {
		for _, a := range left {
			for _, b := range right {
				if a == b {
					return true
				}
			}
		}
		return false
	}
	i, j := 0, 0
	for i < len(left) && j < len(right) {
		if left[i].Namespace == right[j].Namespace {
			if left[i].Value == right[j].Value {
				return true
			}
			if left[i].Value < right[j].Value {
				i++
			} else {
				j++
			}
		} else if left[i].Namespace < right[j].Namespace {
			i++
		} else {
			j++
		}
	}
	return false
}

func titleIdentityNormalized(left, right ServerItem, leftSeries, rightSeries string) bool {
	if left.NormalizedTitle == "" || left.NormalizedTitle != right.NormalizedTitle || left.Year == 0 || left.Year != right.Year {
		return false
	}
	if left.MediaType == providers.MediaEpisode {
		return leftSeries == rightSeries &&
			left.SeasonNumber == right.SeasonNumber && left.EpisodeNumber == right.EpisodeNumber
	}
	return true
}

func titleEvidence(item ServerItem) string {
	if item.MediaType == providers.MediaEpisode {
		return fmt.Sprintf("%s (%d), S%02dE%02d", item.SeriesTitle, item.Year, item.SeasonNumber, item.EpisodeNumber)
	}
	return fmt.Sprintf("%s (%d)", item.Title, item.Year)
}

func newCandidate(left, right ServerItem, status MatchStatus, reason, evidence string) Candidate {
	leftID, rightID := orderedPair(left.ID, right.ID)
	return Candidate{ID: id.Derive("match-candidate", leftID, rightID), LeftID: leftID, RightID: rightID, Status: status, Reason: reason, Evidence: evidence}
}

func normalizeTitle(value string) string {
	var builder strings.Builder
	space := false
	for _, character := range strings.ToLower(strings.TrimSpace(value)) {
		if unicode.IsLetter(character) || unicode.IsDigit(character) {
			builder.WriteRune(character)
			space = false
		} else if !space && builder.Len() > 0 {
			builder.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(builder.String())
}

func normalizePath(value string) string {
	value = strings.ReplaceAll(strings.TrimSpace(value), "\\", "/")
	if value == "" {
		return ""
	}
	return strings.ToLower(path.Clean(value))
}
