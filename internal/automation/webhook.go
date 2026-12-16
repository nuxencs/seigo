package automation

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"slices"
	"strings"
	"time"

	syncdomain "github.com/nuxencs/seigo/internal/sync"
)

type webhookEvent struct {
	account  *syncdomain.PlaybackRefreshHint
	request  reconcileRequest
	progress bool
	ignored  bool
}

type progressBatch struct {
	request     reconcileRequest
	first, last time.Time
	timer       *time.Timer
}

func parseWebhook(connectionID, contentType string, payload []byte) webhookEvent {
	result := webhookEvent{request: reconcileRequest{trigger: TriggerWebhook, connectionID: connectionID, events: 1, fallbackReason: "invalid_payload"}}
	jsonPayload := payload
	mediaType, parameters, err := mime.ParseMediaType(contentType)
	if err == nil && mediaType == "multipart/form-data" {
		boundary := parameters["boundary"]
		if boundary == "" {
			return result
		}
		parts := multipart.NewReader(bytes.NewReader(payload), boundary)
		jsonPayload = nil
		for {
			part, partErr := parts.NextPart()
			if errors.Is(partErr, io.EOF) {
				break
			}
			if partErr != nil {
				return result
			}
			if part.FormName() == "payload" {
				jsonPayload, err = io.ReadAll(part)
				_ = part.Close()
				if err != nil {
					return result
				}
				break
			}
			_ = part.Close()
		}
	}
	if len(jsonPayload) == 0 {
		return result
	}
	var event struct {
		SaveReason       string `json:"SaveReason"`
		Event            string `json:"event"`
		NotificationType string `json:"NotificationType"`
		UserID           string `json:"UserId"`
		Username         string `json:"Username"`
		NotificationUser string `json:"NotificationUsername"`
		ItemID           string `json:"ItemId"`
		ItemType         string `json:"ItemType"`
		Name             string `json:"Name"`
		Account          struct {
			Title string `json:"title"`
		} `json:"Account"`
		Metadata struct {
			RatingKey   string `json:"ratingKey"`
			Title       string `json:"title"`
			SeriesTitle string `json:"grandparentTitle"`
			Season      int    `json:"parentIndex"`
			Episode     int    `json:"index"`
			Type        string `json:"type"`
		} `json:"Metadata"`
		User struct {
			ID   string `json:"Id"`
			Name string `json:"Name"`
		} `json:"User"`
		Item struct {
			ID   string `json:"Id"`
			Name string `json:"Name"`
			Type string `json:"Type"`
		} `json:"Item"`
	}
	if err := json.Unmarshal(jsonPayload, &event); err != nil {
		return result
	}
	eventName := strings.ToLower(firstWebhookValue(event.Event, event.NotificationType))
	result.request.eventName = eventName
	result.request.fallbackReason = "non_playback_event"
	switch eventName {
	case "media.rate", "admin.database.backup", "admin.database.corrupted", "device.new", "playbackreport", "authenticationfailure", "authenticationsuccess", "sessionstart", "sessionend":
		result.ignored = true
		return result
	case "media.play", "media.resume", "media.progress", "playbackstart", "playbackstarted", "playback.started", "playbackprogress", "playback.progress":
		result.progress = true
	case "media.pause", "media.stop", "media.scrobble", "media.unscrobble", "playbackstop", "playbackstopped", "playback.stopped", "playbackpause", "playback.paused", "markplayed", "markunplayed":
	case "userdatasaved", "userdatachanged", "userdata.changed":
		reason := strings.ToLower(event.SaveReason)
		result.progress = reason == "playbackprogress" || reason == "playbackstart"
	default:
		return result
	}
	itemType := strings.ToLower(firstWebhookValue(event.Metadata.Type, event.ItemType, event.Item.Type))
	if itemType != "" && itemType != "movie" && itemType != "episode" {
		result.ignored = true
		return result
	}
	hint := syncdomain.PlaybackRefreshHint{
		ConnectionID: connectionID, AccountRemoteID: firstWebhookValue(event.UserID, event.User.ID),
		AccountName:  firstWebhookValue(event.Account.Title, event.NotificationUser, event.Username, event.User.Name),
		RemoteItemID: firstWebhookValue(event.Metadata.RatingKey, event.ItemID, event.Item.ID),
	}
	result.account = &hint
	result.request.fallbackReason = "incomplete_hint"
	if hint.RemoteItemID != "" && (hint.AccountRemoteID != "" || hint.AccountName != "") {
		result.request.hints = []syncdomain.PlaybackRefreshHint{hint}
		title := firstWebhookValue(event.Metadata.Title, event.Item.Name, event.Name)
		if event.Metadata.SeriesTitle != "" {
			title = fmt.Sprintf("%s S%02dE%02d - %s", event.Metadata.SeriesTitle, event.Metadata.Season, event.Metadata.Episode, title)
		}
		if title != "" {
			result.request.itemTitles = map[syncdomain.PlaybackRefreshHint]string{hint: title}
		}
		result.request.fallbackReason = ""
	}
	return result
}

func firstWebhookValue(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func mergeRequests(pending *reconcileRequest, incoming reconcileRequest) {
	pending.events += incoming.events
	if pending.itemTitles == nil {
		pending.itemTitles = make(map[syncdomain.PlaybackRefreshHint]string)
	}
	for hint, title := range incoming.itemTitles {
		pending.itemTitles[hint] = title
	}
	if pending.connectionID != incoming.connectionID {
		pending.connectionID = "multiple"
	}
	if pending.eventName != incoming.eventName {
		pending.eventName = "multiple"
	}
	if len(pending.hints) == 0 || len(incoming.hints) == 0 {
		pending.hints = nil
		if pending.trigger == TriggerPoll && incoming.trigger != TriggerPoll && len(incoming.hints) == 0 {
			pending.trigger = incoming.trigger
		}
		if pending.fallbackReason == "" {
			pending.fallbackReason = incoming.fallbackReason
		}
		return
	}
	for _, hint := range incoming.hints {
		if !slices.Contains(pending.hints, hint) {
			pending.hints = append(pending.hints, hint)
		}
	}
}

// progressDelay combines about two arrivals, with a bounded wait for a quiet stream.
func progressDelay(batch *progressBatch) time.Duration {
	if batch.request.events < 2 {
		return time.Minute
	}
	cadence := batch.last.Sub(batch.first) / time.Duration(batch.request.events-1)
	return min(2*time.Minute, max(30*time.Second, 2*cadence))
}

func (service *Service) queueWebhook(event webhookEvent) {
	if service.runtimeContext().Err() != nil {
		return
	}
	request := event.request
	if len(request.hints) != 1 {
		service.trigger(request)
		return
	}
	key := request.hints[0]
	now := service.now()
	service.progressMu.Lock()
	if service.progress == nil {
		service.progress = make(map[syncdomain.PlaybackRefreshHint]*progressBatch)
	}
	batch := service.progress[key]
	if !event.progress {
		if batch != nil {
			batch.timer.Stop()
			request.events += batch.request.events
			if request.itemTitles[key] == "" && batch.request.itemTitles[key] != "" {
				request.itemTitles = map[syncdomain.PlaybackRefreshHint]string{key: batch.request.itemTitles[key]}
			}
			delete(service.progress, key)
		}
		service.progressMu.Unlock()
		service.trigger(request)
		return
	}
	if batch == nil {
		batch = &progressBatch{request: request, first: now, last: now}
		service.progress[key] = batch
		batch.timer = time.AfterFunc(time.Minute, func() { service.flushProgress(key, batch) })
	} else {
		mergeRequests(&batch.request, request)
		batch.last = now
		deadline := batch.first.Add(progressDelay(batch))
		batch.timer.Reset(max(0, deadline.Sub(now)))
	}
	service.progressMu.Unlock()
}

func (service *Service) flushProgress(key syncdomain.PlaybackRefreshHint, batch *progressBatch) {
	service.progressMu.Lock()
	if service.progress[key] != batch {
		service.progressMu.Unlock()
		return
	}
	delete(service.progress, key)
	request := batch.request
	elapsed := service.now().Sub(batch.first)
	var interval time.Duration
	if request.events > 1 {
		interval = batch.last.Sub(batch.first) / time.Duration(request.events-1)
	}
	service.progressMu.Unlock()
	if service.runtimeContext().Err() != nil {
		return
	}
	service.logger.Info().Str("connection_id", key.ConnectionID).Str("event", request.eventName).
		Int("webhook_events", request.events).Int64("batch_window_ms", elapsed.Milliseconds()).
		Int64("arrival_interval_ms", interval.Milliseconds()).Msg("progress webhooks batched")
	service.trigger(request)
}

func (service *Service) cancelProgress() {
	service.progressMu.Lock()
	defer service.progressMu.Unlock()
	for _, batch := range service.progress {
		batch.timer.Stop()
	}
	clear(service.progress)
}
