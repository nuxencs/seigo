package httpapi

import (
	"fmt"
	"strings"
	"time"

	"github.com/nuxencs/seigo/internal/automation"
	syncdomain "github.com/nuxencs/seigo/internal/sync"
)

type activityFact struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

func runActivity(run automation.Run) activityItem {
	trigger := map[automation.Trigger]string{
		automation.TriggerManual: "Manual check", automation.TriggerWebhook: "Webhook check",
		automation.TriggerPoll: "Scheduled check", automation.TriggerReconcile: "Full reconciliation",
		automation.TriggerStartup: "Startup check", automation.TriggerRetry: "Retry check",
	}[run.Trigger]
	if trigger == "" {
		trigger = "Sync check"
	}
	context := run.Context
	result := fmt.Sprintf("%s, %s needing attention", activityCount(run.Writes, "change"), activityCount(run.Conflicts, "item"))
	if run.State == "running" {
		result = "Checking playback state."
	}
	if run.Failed > 0 {
		result += ", " + activityCount(run.Failed, "failure")
	}
	if run.Active > 0 {
		result += ", " + activityCount(run.Active, "active destination") + " deferred"
	}
	detail := strings.Join(nonEmptyStrings(webhookEventLabel(context.Event), context.ConnectionName, result), " · ")
	facts := []activityFact{{"Started by", triggerReason(run.Trigger)}}
	if context.Event != "" {
		facts = append(facts, activityFact{"Provider event", context.Event})
	}
	if context.ConnectionName != "" {
		facts = append(facts, activityFact{"Server", context.ConnectionName})
	}
	if context.WebhookEvents > 0 {
		facts = append(facts, activityFact{"Webhook batch", activityCount(context.WebhookEvents, "event")})
	}
	for _, target := range context.Targets {
		facts = append(facts, activityFact{"Webhook target", strings.Join(nonEmptyStrings(target.Account, target.Server, firstActivityLabel(target.Title, "Item "+target.ItemID)), " · ")})
	}
	if context.ScanMode != "" {
		scope := "Full playback scan"
		switch context.ScanMode {
		case "targeted":
			scope = activityCount(context.TargetedItems, "webhook item") + " refreshed; stored playback compared"
		case "poll":
			scope = "Active playback poll"
		}
		facts = append(facts, activityFact{"Scope", scope}, activityFact{"Compared", activityCount(context.CheckedItems, "account item")})
	}
	if context.FallbackReason != "" {
		facts = append(facts, activityFact{"Full scan reason", fallbackLabel(context.FallbackReason)})
	}
	if run.State != "running" {
		facts = append(facts, activityFact{"Playback observations", fmt.Sprint(run.Observed)}, activityFact{"Changes sent", fmt.Sprint(run.Writes)}, activityFact{"Active destinations deferred", fmt.Sprint(run.Active)}, activityFact{"Failures", fmt.Sprint(run.Failed)}, activityFact{"Open playback conflicts", fmt.Sprint(run.Conflicts)})
		if context.ScanMode != "" {
			facts = append(facts, activityFact{"Conflict results", fmt.Sprintf("%d new, %d existing, %d resolved", context.NewConflicts, context.ExistingConflicts, context.ResolvedConflicts)})
		}
	}
	if run.CompletedAt != nil {
		duration := run.CompletedAt.Sub(run.StartedAt)
		if context.DurationMS > 0 {
			duration = time.Duration(context.DurationMS) * time.Millisecond
		}
		facts = append(facts, activityFact{"Duration", duration.Round(time.Millisecond).String()})
	}
	return activityItem{ID: run.ID, Kind: "run", State: run.State, Title: trigger + " " + strings.ReplaceAll(run.State, "_", " "), Detail: detail, Diagnostic: run.ErrorMessage, Facts: facts, At: run.StartedAt}
}

func triggerReason(trigger automation.Trigger) string {
	switch trigger {
	case automation.TriggerManual:
		return "An operator requested a check"
	case automation.TriggerWebhook:
		return "A media server sent a webhook"
	case automation.TriggerPoll:
		return "The automatic check interval elapsed"
	case automation.TriggerReconcile:
		return "The full reconciliation interval elapsed"
	case automation.TriggerStartup:
		return "Seigo started"
	case automation.TriggerRetry:
		return "A previous check failed"
	default:
		return "Not recorded"
	}
}

func webhookEventLabel(event string) string {
	switch event {
	case "media.play", "playbackstart", "playbackstarted", "playback.started":
		return "Playback started"
	case "media.resume":
		return "Playback resumed"
	case "media.progress", "playbackprogress", "playback.progress":
		return "Playback progress"
	case "media.pause", "playbackpause", "playback.paused":
		return "Playback paused"
	case "media.stop", "playbackstop", "playbackstopped", "playback.stopped":
		return "Playback stopped"
	case "media.scrobble", "markplayed":
		return "Marked watched"
	case "media.unscrobble", "markunplayed":
		return "Marked unwatched"
	case "userdatasaved", "userdatachanged", "userdata.changed":
		return "Playback state changed"
	case "multiple":
		return "Multiple server events"
	default:
		return event
	}
}

func fallbackLabel(reason string) string {
	switch reason {
	case "item_not_in_inventory":
		return "The webhook item was not in the account's scanned library"
	case "provider_item_not_found":
		return "The server did not return the webhook item"
	case "account_not_found":
		return "The webhook account could not be identified"
	case "ambiguous_account":
		return "More than one account matched the webhook name"
	case "connection_not_found":
		return "The webhook server could not be found"
	case "incomplete_hint":
		return "The webhook did not identify both an account and an item"
	case "invalid_payload":
		return "The webhook payload could not be read"
	case "non_playback_event":
		return "The server event was not a playback update"
	case "initial_library_scan":
		return "A library had not been scanned yet"
	case "new_media":
		return "Active playback referenced new media not yet in the library index"
	case "missing_media":
		return "Previously watched media was removed from the server"
	default:
		return strings.ReplaceAll(reason, "_", " ")
	}
}

func playbackFacts(observation syncdomain.Observation) []activityFact {
	state := strings.ReplaceAll(string(observation.Playback.Status), "_", " ")
	position := playbackTime(observation.Playback.PositionMS)
	if observation.Playback.DurationMS > 0 {
		position += " of " + playbackTime(observation.Playback.DurationMS)
	}
	return []activityFact{{"Playback state", state}, {"Progress", position}, {"Reason", playbackReason(observation.Provenance)}}
}

func playbackTime(milliseconds int64) string {
	seconds := milliseconds / 1000
	return fmt.Sprintf("%d:%02d:%02d", seconds/3600, seconds/60%60, seconds%60)
}

func playbackReason(provenance string) string {
	switch {
	case strings.HasPrefix(provenance, "propagated from observation "):
		return "A linked account had newer playback state"
	case strings.HasPrefix(provenance, "initial sync plan "):
		return "Initial sync copied the selected starting account"
	case provenance == "confirmed outbound echo":
		return "The server confirmed a change sent by Seigo"
	case provenance == "inventory reconciliation":
		return "A sync check read playback state from the server"
	case provenance == "inventory preview":
		return "An initial sync preview read playback state"
	default:
		return provenance
	}
}
