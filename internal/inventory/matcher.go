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

func Match(items []SourceItem, manual []ManualLink, pathMatching bool) MatchResult {
	ordered := append([]SourceItem(nil), items...)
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
	union := func(left, right int) {
		leftRoot, rightRoot := find(left), find(right)
		if leftRoot == rightRoot {
			return
		}
		if ordered[leftRoot].ID < ordered[rightRoot].ID {
			parents[rightRoot] = leftRoot
		} else {
			parents[leftRoot] = rightRoot
		}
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
	statuses := make(map[string]MatchStatus)
	reasons := make(map[string]string)
	for left := range ordered {
		for right := left + 1; right < len(ordered); right++ {
			a, b := ordered[left], ordered[right]
			if a.PersonID != b.PersonID || a.RemoteAccountID == b.RemoteAccountID || a.MediaType != b.MediaType {
				continue
			}
			if find(left) == find(right) && (manualMembers[a.ID] || manualMembers[b.ID]) {
				continue
			}
			strongMatch, strongReason := exactStrongIdentity(a, b)
			conflict, conflictEvidence := strongConflict(a, b)
			if strongMatch && !conflict {
				union(left, right)
				reasons[a.ID], reasons[b.ID] = strongReason, strongReason
				continue
			}
			pathMatch := pathMatching && a.NormalizedPath != "" && a.NormalizedPath == b.NormalizedPath
			titleMatch := titleIdentity(a, b)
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
			SourceItemID: item.ID, CanonicalID: id.Derive("canonical-media", item.PersonID, ordered[root].ID),
			Status: status, Reason: reason,
		})
	}
	sort.Slice(candidates, func(left, right int) bool { return candidates[left].ID < candidates[right].ID })
	return MatchResult{Decisions: decisions, Candidates: candidates}
}

func exactStrongIdentity(left, right SourceItem) (bool, string) {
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

func strongConflict(left, right SourceItem) (bool, string) {
	leftIDs, rightIDs := left.DirectIDs, right.DirectIDs
	if left.MediaType == providers.MediaEpisode {
		leftIDs, rightIDs = left.SeriesIDs, right.SeriesIDs
	}
	leftByNamespace := idSets(leftIDs)
	rightByNamespace := idSets(rightIDs)
	for namespace, leftValues := range leftByNamespace {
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
			return true, fmt.Sprintf("%s values differ", strings.ToUpper(namespace))
		}
	}
	return false, ""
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

func titleIdentity(left, right SourceItem) bool {
	if left.NormalizedTitle == "" || left.NormalizedTitle != right.NormalizedTitle || left.Year == 0 || left.Year != right.Year {
		return false
	}
	if left.MediaType == providers.MediaEpisode {
		return normalizeTitle(left.SeriesTitle) == normalizeTitle(right.SeriesTitle) &&
			left.SeasonNumber == right.SeasonNumber && left.EpisodeNumber == right.EpisodeNumber
	}
	return true
}

func titleEvidence(item SourceItem) string {
	if item.MediaType == providers.MediaEpisode {
		return fmt.Sprintf("%s (%d), S%02dE%02d", item.SeriesTitle, item.Year, item.SeasonNumber, item.EpisodeNumber)
	}
	return fmt.Sprintf("%s (%d)", item.Title, item.Year)
}

func newCandidate(left, right SourceItem, status MatchStatus, reason, evidence string) Candidate {
	leftID, rightID := orderedPair(left.ID, right.ID)
	return Candidate{ID: id.Derive("match-candidate", leftID, rightID), PersonID: left.PersonID, LeftID: leftID, RightID: rightID, Status: status, Reason: reason, Evidence: evidence}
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
