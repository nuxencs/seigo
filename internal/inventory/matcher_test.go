package inventory

import (
	"testing"

	"github.com/nuxencs/seigo/internal/providers"
)

func TestMatchConfidenceHierarchy(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		items      []ServerItem
		wantStatus MatchStatus
		wantReason string
		candidates int
	}{
		{
			name: "movie provider ID",
			items: []ServerItem{
				movie("a", "account-a", "Arrival", 2016, "/a/arrival.mkv", "tmdb", "329865"),
				movie("b", "account-b", "Arrival", 2016, "/b/arrival.mkv", "tmdb", "329865"),
			},
			wantStatus: MatchAutomatic, wantReason: "Exact provider ID",
		},
		{
			name: "episode series ID and coordinates",
			items: []ServerItem{
				episode("a", "account-a", "Pilot", "Severance", 2022, 1, 1, "tvdb", "371980"),
				episode("b", "account-b", "Good News About Hell", "Severance", 2022, 1, 1, "tvdb", "371980"),
			},
			wantStatus: MatchAutomatic, wantReason: "Exact series provider ID and S01E01",
		},
		{
			name: "path with conflicting IDs",
			items: []ServerItem{
				movie("a", "account-a", "Heat", 1995, "/media/Heat (1995)/Heat.mkv", "tmdb", "949"),
				movie("b", "account-b", "Heat", 1995, "\\media\\Heat (1995)\\Heat.mkv", "tmdb", "950"),
			},
			wantStatus: MatchConflict, wantReason: "", candidates: 1,
		},
		{
			name: "normalized path",
			items: []ServerItem{
				movie("a", "account-a", "Unknown", 0, "/Media/Film/File.mkv", "", ""),
				movie("b", "account-b", "Unknown", 0, "\\media\\film\\file.mkv", "", ""),
			},
			wantStatus: MatchAutomatic, wantReason: "Exact normalized media path",
		},
		{
			name: "title and year suggestion",
			items: []ServerItem{
				movie("a", "account-a", "Perfect Days", 2023, "/one.mkv", "", ""),
				movie("b", "account-b", "Perfect Days", 2023, "/two.mkv", "", ""),
			},
			wantStatus: MatchSuggested, candidates: 1,
		},
		{
			name:       "unmatched",
			items:      []ServerItem{movie("a", "account-a", "Only Here", 2020, "", "", "")},
			wantStatus: MatchUnmatched, wantReason: "No exact identity evidence",
		},
	}

	for _, test := range tests {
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
	items := []ServerItem{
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

func TestEpisodeIdentityUsesSeriesIDsAndSharedStoragePaths(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		left       ServerItem
		right      ServerItem
		wantStatus MatchStatus
		wantReason string
		candidates int
	}{
		{
			name: "conflicting direct episode IDs do not block clean series identity",
			left: episodeWithIDs("a", "server-a", "/media/monster/s03e01.mkv",
				[]providers.ProviderID{{Namespace: "tvdb", Value: "9456661"}},
				[]providers.ProviderID{{Namespace: "imdb", Value: "tt13207736"}, {Namespace: "tvdb", Value: "389492"}}),
			right: episodeWithIDs("b", "server-b", "/other/monster/s03e01.mkv",
				[]providers.ProviderID{{Namespace: "tvdb", Value: "9723370"}},
				[]providers.ProviderID{{Namespace: "imdb", Value: "tt13207736"}, {Namespace: "tvdb", Value: "389492"}}),
			wantStatus: MatchAutomatic,
			wantReason: "Exact series provider ID and S01E01",
		},
		{
			name: "series provider conflict requires review without a trusted path",
			left: episodeWithIDs("a", "server-a", "/media/monster/s01e01.mkv",
				[]providers.ProviderID{{Namespace: "imdb", Value: "tt31187078"}},
				[]providers.ProviderID{{Namespace: "tmdb", Value: "131532"}, {Namespace: "tvdb", Value: "389492"}}),
			right: episodeWithIDs("b", "server-b", "/other/monster/s01e01.mkv",
				[]providers.ProviderID{{Namespace: "imdb", Value: "tt31187078"}},
				[]providers.ProviderID{{Namespace: "tmdb", Value: "225634"}, {Namespace: "tvdb", Value: "389492"}}),
			wantStatus: MatchConflict, candidates: 1,
		},
		{
			name: "trusted shared-storage path overrides series conflict",
			left: withStorageGroup(episodeWithIDs("a", "server-a", "/media/monster/s01e01.mkv",
				[]providers.ProviderID{{Namespace: "tvdb", Value: "9456661"}},
				[]providers.ProviderID{{Namespace: "tmdb", Value: "131532"}}), "primary"),
			right: withStorageGroup(episodeWithIDs("b", "server-b", "/media/monster/s01e01.mkv",
				[]providers.ProviderID{{Namespace: "tvdb", Value: "9723370"}},
				[]providers.ProviderID{{Namespace: "tmdb", Value: "225634"}}), "PRIMARY"),
			wantStatus: MatchAutomatic, wantReason: "Exact path within shared storage group",
		},
		{
			name: "equal path without a shared-storage group cannot override conflict",
			left: episodeWithIDs("a", "server-a", "/media/monster/s01e01.mkv",
				[]providers.ProviderID{{Namespace: "tvdb", Value: "9456661"}},
				[]providers.ProviderID{{Namespace: "tmdb", Value: "131532"}}),
			right: episodeWithIDs("b", "server-b", "/media/monster/s01e01.mkv",
				[]providers.ProviderID{{Namespace: "tvdb", Value: "9723370"}},
				[]providers.ProviderID{{Namespace: "tmdb", Value: "225634"}}),
			wantStatus: MatchConflict, candidates: 1,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			result := Match([]ServerItem{test.left, test.right}, nil, true)
			if len(result.Decisions) != 2 || result.Decisions[0].Status != test.wantStatus {
				t.Fatalf("Match() decisions = %#v, want status %q", result.Decisions, test.wantStatus)
			}
			if test.wantReason != "" && result.Decisions[0].Reason != test.wantReason {
				t.Fatalf("Match() reason = %q, want %q", result.Decisions[0].Reason, test.wantReason)
			}
			if len(result.Candidates) != test.candidates {
				t.Fatalf("Match() candidates = %#v, want %d", result.Candidates, test.candidates)
			}
		})
	}
}

func TestEpisodeDirectIDCollisionAcrossCoordinatesDoesNotCreateCandidate(t *testing.T) {
	t.Parallel()

	left := episodeWithIDs("plex-wedding", "plex", "/plex/drake-and-josh/s04e03.mkv",
		[]providers.ProviderID{{Namespace: "tvdb", Value: "313265"}},
		[]providers.ProviderID{{Namespace: "tvdb", Value: "79357"}})
	left.Title = "The Wedding"
	left.NormalizedTitle = normalizeTitle(left.Title)
	left.SeasonNumber = 4
	left.EpisodeNumber = 3

	right := episodeWithIDs("jellyfin-mindy", "jellyfin", "/jellyfin/drake-and-josh/s04e04.mkv",
		[]providers.ProviderID{{Namespace: "tvdb", Value: "313265"}},
		[]providers.ProviderID{{Namespace: "tvdb", Value: "79357"}})
	right.Title = "Mindy Loves Josh"
	right.NormalizedTitle = normalizeTitle(right.Title)
	right.SeasonNumber = 4
	right.EpisodeNumber = 4

	result := Match([]ServerItem{left, right}, nil, true)
	if len(result.Candidates) != 0 {
		t.Fatalf("Match() candidates = %#v, want none", result.Candidates)
	}
	for _, decision := range result.Decisions {
		if decision.Status != MatchUnmatched {
			t.Fatalf("Match() decision = %#v, want unmatched", decision)
		}
	}
}

func movie(id, connection, title string, year int, mediaPath, namespace, value string) ServerItem {
	item := ServerItem{ID: id, ConnectionID: connection, MediaType: providers.MediaMovie, Title: title, NormalizedTitle: normalizeTitle(title), Year: year, Path: mediaPath, NormalizedPath: normalizePath(mediaPath)}
	if namespace != "" {
		item.DirectIDs = []providers.ProviderID{{Namespace: namespace, Value: value}}
	}
	return item
}

func episode(id, connection, title, series string, year, season, number int, namespace, value string) ServerItem {
	return ServerItem{
		ID: id, ConnectionID: connection, MediaType: providers.MediaEpisode,
		Title: title, NormalizedTitle: normalizeTitle(title), SeriesTitle: series, Year: year,
		SeasonNumber: season, EpisodeNumber: number,
		SeriesIDs: []providers.ProviderID{{Namespace: namespace, Value: value}},
	}
}

func episodeWithIDs(id, connection, mediaPath string, directIDs, seriesIDs []providers.ProviderID) ServerItem {
	item := episode(id, connection, "Episode one", "Monster", 2022, 1, 1, "", "")
	item.Path = mediaPath
	item.NormalizedPath = normalizePath(mediaPath)
	item.DirectIDs = directIDs
	item.SeriesIDs = seriesIDs
	return item
}

func withStorageGroup(item ServerItem, group string) ServerItem {
	item.StorageGroup = group
	return item
}

func TestDismissedPairsStaySeparateWithNewEvidenceAndIndirectMatches(t *testing.T) {
	items := []ServerItem{
		{ID: "a", ConnectionID: "one", MediaType: providers.MediaMovie, Title: "Arrival", NormalizedTitle: "arrival", Year: 2016, DirectIDs: []providers.ProviderID{{Namespace: "imdb", Value: "same"}}},
		{ID: "b", ConnectionID: "two", MediaType: providers.MediaMovie, Title: "Arrival", NormalizedTitle: "arrival", Year: 2016, DirectIDs: []providers.ProviderID{{Namespace: "imdb", Value: "same"}}},
		{ID: "c", ConnectionID: "three", MediaType: providers.MediaMovie, Title: "Arrival", NormalizedTitle: "arrival", Year: 2016, DirectIDs: []providers.ProviderID{{Namespace: "imdb", Value: "same"}}},
	}
	result := MatchWithDismissals(items, nil, []ManualLink{{LeftID: "a", RightID: "c"}}, true)
	if result.Decisions[0].CanonicalID == result.Decisions[2].CanonicalID || len(result.Candidates) != 1 {
		t.Fatalf("dismissed pair matched: %+v", result)
	}
	restored := Match(items, nil, true)
	if restored.Decisions[0].CanonicalID != restored.Decisions[2].CanonicalID {
		t.Fatal("restored pair did not use new evidence")
	}
}
