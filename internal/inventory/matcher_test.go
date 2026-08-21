package inventory

import (
	"testing"

	"github.com/nuxencs/seigo/internal/providers"
)

func TestMatchConfidenceHierarchy(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		items      []SourceItem
		wantStatus MatchStatus
		wantReason string
		candidates int
	}{
		{
			name: "movie provider ID",
			items: []SourceItem{
				movie("a", "account-a", "Arrival", 2016, "/a/arrival.mkv", "tmdb", "329865"),
				movie("b", "account-b", "Arrival", 2016, "/b/arrival.mkv", "tmdb", "329865"),
			},
			wantStatus: MatchAutomatic, wantReason: "Exact provider ID",
		},
		{
			name: "episode series ID and coordinates",
			items: []SourceItem{
				episode("a", "account-a", "Pilot", "Severance", 2022, 1, 1, "tvdb", "371980"),
				episode("b", "account-b", "Good News About Hell", "Severance", 2022, 1, 1, "tvdb", "371980"),
			},
			wantStatus: MatchAutomatic, wantReason: "Exact series provider ID and S01E01",
		},
		{
			name: "path with conflicting IDs",
			items: []SourceItem{
				movie("a", "account-a", "Heat", 1995, "/media/Heat (1995)/Heat.mkv", "tmdb", "949"),
				movie("b", "account-b", "Heat", 1995, "\\media\\Heat (1995)\\Heat.mkv", "tmdb", "950"),
			},
			wantStatus: MatchConflict, wantReason: "", candidates: 1,
		},
		{
			name: "normalized path",
			items: []SourceItem{
				movie("a", "account-a", "Unknown", 0, "/Media/Film/File.mkv", "", ""),
				movie("b", "account-b", "Unknown", 0, "\\media\\film\\file.mkv", "", ""),
			},
			wantStatus: MatchAutomatic, wantReason: "Exact normalized media path",
		},
		{
			name: "title and year suggestion",
			items: []SourceItem{
				movie("a", "account-a", "Perfect Days", 2023, "/one.mkv", "", ""),
				movie("b", "account-b", "Perfect Days", 2023, "/two.mkv", "", ""),
			},
			wantStatus: MatchSuggested, candidates: 1,
		},
		{
			name:       "unmatched",
			items:      []SourceItem{movie("a", "account-a", "Only Here", 2020, "", "", "")},
			wantStatus: MatchUnmatched, wantReason: "No exact identity evidence",
		},
	}

	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			result := Match(test.items, nil, true)
			if len(result.Decisions) == 0 || result.Decisions[0].Status != test.wantStatus {
				t.Fatalf("Match() decisions = %#v, want status %q", result.Decisions, test.wantStatus)
			}
			if test.wantReason != "" && result.Decisions[0].Reason != test.wantReason {
				t.Fatalf("Match() reason = %q, want %q", result.Decisions[0].Reason, test.wantReason)
			}
			if len(result.Candidates) != test.candidates {
				t.Fatalf("Match() candidates = %d, want %d", len(result.Candidates), test.candidates)
			}
		})
	}
}

func TestManualMatchOverridesSuggestion(t *testing.T) {
	t.Parallel()
	items := []SourceItem{
		movie("a", "account-a", "Perfect Days", 2023, "/one.mkv", "", ""),
		movie("b", "account-b", "Perfect Days", 2023, "/two.mkv", "", ""),
	}
	result := Match(items, []ManualLink{{LeftID: "a", RightID: "b"}}, true)
	if len(result.Candidates) != 0 {
		t.Fatalf("Match() candidates = %#v, want none", result.Candidates)
	}
	for _, decision := range result.Decisions {
		if decision.Status != MatchManual || decision.CanonicalID != result.Decisions[0].CanonicalID {
			t.Fatalf("Match() decision = %#v, want one manual group", decision)
		}
	}
}

func movie(id, account, title string, year int, mediaPath, namespace, value string) SourceItem {
	item := SourceItem{ID: id, PersonID: "person", RemoteAccountID: account, MediaType: providers.MediaMovie, Title: title, NormalizedTitle: normalizeTitle(title), Year: year, Path: mediaPath, NormalizedPath: normalizePath(mediaPath)}
	if namespace != "" {
		item.DirectIDs = []providers.ProviderID{{Namespace: namespace, Value: value}}
	}
	return item
}

func episode(id, account, title, series string, year, season, number int, namespace, value string) SourceItem {
	return SourceItem{
		ID: id, PersonID: "person", RemoteAccountID: account, MediaType: providers.MediaEpisode,
		Title: title, NormalizedTitle: normalizeTitle(title), SeriesTitle: series, Year: year,
		SeasonNumber: season, EpisodeNumber: number,
		SeriesIDs: []providers.ProviderID{{Namespace: namespace, Value: value}},
	}
}
