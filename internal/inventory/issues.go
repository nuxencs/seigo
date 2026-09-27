package inventory

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

var issueURL = regexp.MustCompile(`https?://[^\s"<>]+`)

// SummarizeIssues groups repeated provider failures and omits request paths and queries.
func SummarizeIssues(issues []ScanIssue) string {
	counts := make(map[string]int)
	order := make([]string, 0)
	for _, issue := range issues {
		message := issue.Message
		switch {
		case strings.Contains(message, "connect: connection refused"):
			message = "connection refused"
		case strings.Contains(message, "context deadline exceeded"), strings.Contains(message, "i/o timeout"):
			message = "request timed out"
		default:
			message = issueURL.ReplaceAllStringFunc(message, func(raw string) string {
				parsed, err := url.Parse(raw)
				if err != nil {
					return "[server URL]"
				}
				return parsed.Scheme + "://" + parsed.Host
			})
		}
		if issue.ConnectionName != "" {
			message = issue.ConnectionName + ": " + message
		}
		if counts[message] == 0 {
			order = append(order, message)
		}
		counts[message]++
	}
	parts := make([]string, 0, 4)
	remaining := len(issues)
	for _, message := range order[:min(3, len(order))] {
		count := counts[message]
		remaining -= count
		if count > 1 {
			message += fmt.Sprintf(" (%d issues)", count)
		}
		parts = append(parts, message)
	}
	if remaining > 0 {
		parts = append(parts, fmt.Sprintf("%d more issues", remaining))
	}
	return strings.Join(parts, "; ")
}
