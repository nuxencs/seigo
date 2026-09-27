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
	index := make(map[string]int, len(ordered))
	parents := make([]int, len(ordered))
	manualMembers := make(map[string]bool)
	for position := range ordered {
		index[ordered[position].ID] = position
		parents[position] = position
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
			manualMembers[link.LeftID] = true
			manualMembers[link.RightID] = true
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
	statuses := make(map[string]MatchStatus)
	reasons := make(map[string]string)
	for _, pair := range plausiblePairs(ordered, pathMatching) {
		left, right := pair.left, pair.right
		a, b := ordered[left], ordered[right]
		if dismissedPairs[ManualLink{LeftID: a.ID, RightID: b.ID}] {
			continue
		}
		if find(left) == find(right) && (manualMembers[a.ID] || manualMembers[b.ID]) {
			continue
		}
		pathMatch := pathMatching && a.NormalizedPath != "" && a.NormalizedPath == b.NormalizedPath
		if pathMatch && sameStorageGroup(a, b) {
			union(left, right)
			reason := "Exact path within shared storage group"
			reasons[a.ID], reasons[b.ID] = reason, reason
			continue
		}
		titleMatch := titleIdentity(a, b)
		strongMatch, strongReason := exactStrongIdentity(a, b)
		conflict, conflictEvidence := strongConflict(a, b)
		if strongMatch && !conflict {
			union(left, right)
			reasons[a.ID], reasons[b.ID] = strongReason, strongReason
			continue
		}
		if conflict && (strongMatch || pathMatch || titleMatch) {
			candidate := newCandidate(a, b, MatchConflict, "Strong provider IDs disagree", conflictEvidence)
			candidates = append(candidates, candidate)
			statuses[a.ID], statuses[b.ID] = MatchConflict, MatchConflict
			continue
		}
		if pathMatch {
			union(left, right)
			reason := "Exact normalized media path"
			reasons[a.ID], reasons[b.ID] = reason, reason
			continue
		}
		if titleMatch {
			candidate := newCandidate(a, b, MatchSuggested, "Title and year require Operator review", titleEvidence(a))
			candidates = append(candidates, candidate)
			if statuses[a.ID] != MatchConflict {
				statuses[a.ID] = MatchSuggested
			}
			if statuses[b.ID] != MatchConflict {
				statuses[b.ID] = MatchSuggested
			}
		}
	}

	componentSize := make(map[int]int)
	componentManual := make(map[int]bool)
	for position := range ordered {
		root := find(position)
		componentSize[root]++
		if manualMembers[ordered[position].ID] {
			componentManual[root] = true
		}
	}
	decisions := make([]Decision, 0, len(ordered))
	for position, item := range ordered {
		root := find(position)
		status := statuses[item.ID]
		reason := reasons[item.ID]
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
		decisions = append(decisions, Decision{
			ServerItemID: item.ID, CanonicalID: id.Derive("canonical-media", ordered[root].ID),
			Status: status, Reason: reason,
		})
	}
	sort.Slice(candidates, func(left, right int) bool { return candidates[left].ID < candidates[right].ID })
	return MatchResult{Decisions: decisions, Candidates: candidates}
}

type itemPair struct {
	left  int
	right int
}

func plausiblePairs(items []ServerItem, pathMatching bool) []itemPair {
	buckets := make(map[string][]int)
	for index, item := range items {
		keys := make(map[string]bool)
		identityIDs := item.DirectIDs
		coordinate := ""
		if item.MediaType == providers.MediaEpisode {
			coordinate = fmt.Sprintf("\x00%d\x00%d", item.SeasonNumber, item.EpisodeNumber)
			identityIDs = item.SeriesIDs
		}
		for _, providerID := range identityIDs {
			keys["identity\x00"+string(item.MediaType)+"\x00"+providerID.Namespace+"\x00"+providerID.Value+coordinate] = true
		}
		if pathMatching && item.NormalizedPath != "" {
			keys["path\x00"+string(item.MediaType)+"\x00"+item.NormalizedPath] = true
		}
		if item.NormalizedTitle != "" && item.Year != 0 {
			titleKey := "title\x00" + string(item.MediaType) + "\x00" + item.NormalizedTitle + fmt.Sprintf("\x00%d", item.Year)
			if item.MediaType == providers.MediaEpisode {
				titleKey += "\x00" + normalizeTitle(item.SeriesTitle) + coordinate
			}
			keys[titleKey] = true
		}
		for key := range keys {
			buckets[key] = append(buckets[key], index)
		}
	}

	pairSet := make(map[itemPair]bool)
	for _, positions := range buckets {
		for left := range positions {
			for right := left + 1; right < len(positions); right++ {
				leftIndex, rightIndex := positions[left], positions[right]
				if items[leftIndex].ConnectionID == items[rightIndex].ConnectionID || items[leftIndex].MediaType != items[rightIndex].MediaType {
					continue
				}
				pairSet[itemPair{left: leftIndex, right: rightIndex}] = true
			}
		}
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
	leftByNamespace := idSets(leftIDs)
	rightByNamespace := idSets(rightIDs)
	namespaces := make([]string, 0, len(leftByNamespace))
	for namespace := range leftByNamespace {
		namespaces = append(namespaces, namespace)
	}
	sort.Strings(namespaces)
	conflicts := make([]string, 0)
	for _, namespace := range namespaces {
		leftValues := leftByNamespace[namespace]
		rightValues, ok := rightByNamespace[namespace]
		if !ok {
			continue
		}
		shared := false
		for value := range leftValues {
			if rightValues[value] {
				shared = true
				break
			}
		}
		if !shared {
			conflicts = append(conflicts, fmt.Sprintf("%s values differ", strings.ToUpper(namespace)))
		}
	}
	return len(conflicts) > 0, strings.Join(conflicts, "; ")
}

func sameStorageGroup(left, right ServerItem) bool {
	leftGroup := strings.TrimSpace(left.StorageGroup)
	return leftGroup != "" && strings.EqualFold(leftGroup, strings.TrimSpace(right.StorageGroup))
}

func sharedID(left, right []providers.ProviderID) bool {
	set := make(map[string]bool, len(left))
	for _, value := range left {
		set[value.Namespace+"\x00"+value.Value] = true
	}
	for _, value := range right {
		if set[value.Namespace+"\x00"+value.Value] {
			return true
		}
	}
	return false
}

func idSets(values []providers.ProviderID) map[string]map[string]bool {
	result := make(map[string]map[string]bool)
	for _, value := range values {
		if result[value.Namespace] == nil {
			result[value.Namespace] = make(map[string]bool)
		}
		result[value.Namespace][value.Value] = true
	}
	return result
}

func titleIdentity(left, right ServerItem) bool {
	if left.NormalizedTitle == "" || left.NormalizedTitle != right.NormalizedTitle || left.Year == 0 || left.Year != right.Year {
		return false
	}
	if left.MediaType == providers.MediaEpisode {
		return normalizeTitle(left.SeriesTitle) == normalizeTitle(right.SeriesTitle) &&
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
