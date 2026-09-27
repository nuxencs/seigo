package inventory

import (
	"strings"
	"testing"
)

func TestIssueSummaryGroupsFailuresAndOmitsSensitiveURLs(t *testing.T) {
	summary := SummarizeIssues([]ScanIssue{
		{ConnectionName: "Jellyfin", Message: `Get "http://server/Users/one/Items?api_key=secret": dial tcp 10.0.0.1:8096: connect: connection refused`},
		{ConnectionName: "Jellyfin", Message: `Get "http://server/Users/two/Items?api_key=secret": dial tcp 10.0.0.1:8096: connect: connection refused`},
		{ConnectionName: "Plex", Message: `Get "http://user:password@plex:32400/private?X-Plex-Token=secret": EOF`},
	})
	if !strings.Contains(summary, "Jellyfin: connection refused (2 issues)") || !strings.Contains(summary, "Plex:") {
		t.Fatal(summary)
	}
	for _, sensitive := range []string{"secret", "password", "Users", "private", "10.0.0.1"} {
		if strings.Contains(summary, sensitive) {
			t.Fatalf("summary exposes %q: %s", sensitive, summary)
		}
	}
}
