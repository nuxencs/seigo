package providers

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"time"
)

type MediaBrowserAdapter struct {
	client providerClient
}

func NewMediaBrowserAdapter(kind Kind, client *http.Client) *MediaBrowserAdapter {
	return &MediaBrowserAdapter{client: providerClient{httpClient: client, kind: kind}}
}

func (adapter *MediaBrowserAdapter) Inspect(ctx context.Context, endpoint Endpoint) (ServerInfo, error) {
	var response struct {
		ID         string `json:"Id"`
		ServerName string `json:"ServerName"`
		Version    string `json:"Version"`
	}
	if err := adapter.client.getJSON(ctx, endpoint, "/System/Info", &response); err != nil {
		return ServerInfo{}, err
	}
	if response.ID == "" || response.ServerName == "" {
		return ServerInfo{}, fmt.Errorf("%s server identity is incomplete", adapter.client.kind)
	}
	return ServerInfo{ID: response.ID, Name: response.ServerName, Version: response.Version}, nil
}

func (adapter *MediaBrowserAdapter) DiscoverAccounts(
	ctx context.Context,
	endpoint Endpoint,
	_ ServerInfo,
) ([]RemoteAccount, error) {
	var response []struct {
		ID     string `json:"Id"`
		Name   string `json:"Name"`
		Policy struct {
			IsAdministrator bool `json:"IsAdministrator"`
			IsDisabled      bool `json:"IsDisabled"`
		} `json:"Policy"`
	}
	if err := adapter.client.getJSON(ctx, endpoint, "/Users", &response); err != nil {
		return nil, err
	}
	accounts := make([]RemoteAccount, 0, len(response))
	for _, user := range response {
		if user.ID == "" || user.Name == "" {
			continue
		}
		accounts = append(accounts, RemoteAccount{
			RemoteID:        user.ID,
			Name:            user.Name,
			IsAdministrator: user.Policy.IsAdministrator,
			IsDisabled:      user.Policy.IsDisabled,
			CredentialState: CredentialConnection,
		})
	}
	sort.Slice(accounts, func(left, right int) bool { return accounts[left].Name < accounts[right].Name })
	return accounts, nil
}

func (adapter *MediaBrowserAdapter) DiscoverLibraries(ctx context.Context, endpoint Endpoint) ([]Library, error) {
	var response []struct {
		ItemID         string `json:"ItemId"`
		Name           string `json:"Name"`
		CollectionType string `json:"CollectionType"`
	}
	if err := adapter.client.getJSON(ctx, endpoint, "/Library/VirtualFolders", &response); err != nil {
		return nil, err
	}
	libraries := make([]Library, 0, len(response))
	for _, library := range response {
		if library.ItemID == "" || library.Name == "" {
			continue
		}
		libraries = append(libraries, Library{
			RemoteID:       library.ItemID,
			Name:           library.Name,
			CollectionType: library.CollectionType,
			Supported:      SupportedCollectionType(library.CollectionType),
		})
	}
	sort.Slice(libraries, func(left, right int) bool { return libraries[left].Name < libraries[right].Name })
	return libraries, nil
}

func (adapter *MediaBrowserAdapter) ReadInventory(ctx context.Context, request InventoryRequest) ([]InventoryItem, error) {
	const pageSize = 1000
	type item struct {
		ID                string            `json:"Id"`
		Type              string            `json:"Type"`
		Name              string            `json:"Name"`
		ProductionYear    int               `json:"ProductionYear"`
		SeriesID          string            `json:"SeriesId"`
		SeriesName        string            `json:"SeriesName"`
		ParentIndexNumber int               `json:"ParentIndexNumber"`
		IndexNumber       int               `json:"IndexNumber"`
		RunTimeTicks      int64             `json:"RunTimeTicks"`
		Path              string            `json:"Path"`
		ProviderIDs       map[string]string `json:"ProviderIds"`
		UserData          struct {
			Played                bool   `json:"Played"`
			PlaybackPositionTicks int64  `json:"PlaybackPositionTicks"`
			LastPlayedDate        string `json:"LastPlayedDate"`
		} `json:"UserData"`
	}

	all := make([]item, 0)
	for start := 0; ; start += pageSize {
		query := url.Values{}
		query.Set("ParentId", request.LibraryRemoteID)
		query.Set("Recursive", "true")
		query.Set("IncludeItemTypes", "Movie,Series,Episode")
		query.Set("Fields", "ProviderIds,Path,ProductionYear,SeriesId,SeriesName,ParentIndexNumber,IndexNumber,RunTimeTicks")
		query.Set("EnableImages", "false")
		query.Set("EnableUserData", "true")
		query.Set("StartIndex", strconv.Itoa(start))
		query.Set("Limit", strconv.Itoa(pageSize))
		var response struct {
			Items            []item `json:"Items"`
			TotalRecordCount int    `json:"TotalRecordCount"`
		}
		path := "/Users/" + url.PathEscape(request.AccountRemoteID) + "/Items?" + query.Encode()
		if err := adapter.client.getJSON(ctx, request.Endpoint, path, &response); err != nil {
			return nil, err
		}
		all = append(all, response.Items...)
		if len(response.Items) < pageSize || len(all) >= response.TotalRecordCount {
			break
		}
	}

	seriesIDs := make(map[string][]ProviderID)
	for _, value := range all {
		if value.Type == "Series" && value.ID != "" {
			seriesIDs[value.ID] = normalizeProviderIDs(value.ProviderIDs)
		}
	}
	result := make([]InventoryItem, 0, len(all))
	for _, value := range all {
		mediaType := MediaType("")
		switch value.Type {
		case "Movie":
			mediaType = MediaMovie
		case "Episode":
			mediaType = MediaEpisode
		default:
			continue
		}
		lastPlayedAt, _ := time.Parse(time.RFC3339Nano, value.UserData.LastPlayedDate)
		status := PlaybackUnwatched
		if value.UserData.Played {
			status = PlaybackWatched
		} else if value.UserData.PlaybackPositionTicks > 0 {
			status = PlaybackInProgress
		}
		result = append(result, InventoryItem{
			RemoteID: value.ID, Type: mediaType, Title: value.Name, Year: value.ProductionYear,
			SeriesTitle: value.SeriesName, SeasonNumber: value.ParentIndexNumber, EpisodeNumber: value.IndexNumber,
			DurationMS: value.RunTimeTicks / 10_000, Path: value.Path,
			DirectIDs: normalizeProviderIDs(value.ProviderIDs), SeriesIDs: seriesIDs[value.SeriesID],
			Playback: Playback{Status: status, PositionMS: value.UserData.PlaybackPositionTicks / 10_000, DurationMS: value.RunTimeTicks / 10_000, LastPlayedAt: lastPlayedAt},
		})
	}
	return result, nil
}

func (adapter *MediaBrowserAdapter) WritePlaybackState(ctx context.Context, request StateWriteRequest) error {
	base := "/Users/" + url.PathEscape(request.AccountRemoteID)
	itemID := url.PathEscape(request.RemoteItemID)
	switch request.Playback.Status {
	case PlaybackWatched:
		query := url.Values{}
		if !request.Playback.LastPlayedAt.IsZero() {
			query.Set("DatePlayed", request.Playback.LastPlayedAt.UTC().Format(time.RFC3339))
		}
		requestPath := base + "/PlayedItems/" + itemID
		if encoded := query.Encode(); encoded != "" {
			requestPath += "?" + encoded
		}
		return adapter.client.sendJSON(ctx, http.MethodPost, request.Endpoint, requestPath, nil)
	case PlaybackInProgress:
		body := map[string]any{"PlaybackPositionTicks": request.Playback.PositionMS * 10_000, "Played": false}
		if !request.Playback.LastPlayedAt.IsZero() {
			body["LastPlayedDate"] = request.Playback.LastPlayedAt.UTC().Format(time.RFC3339)
		}
		return adapter.client.sendJSON(ctx, http.MethodPost, request.Endpoint, base+"/Items/"+itemID+"/UserData", body)
	case PlaybackUnwatched:
		return adapter.client.sendJSON(ctx, http.MethodDelete, request.Endpoint, base+"/PlayedItems/"+itemID, nil)
	default:
		return fmt.Errorf("unsupported playback status %q", request.Playback.Status)
	}
}

func (adapter *MediaBrowserAdapter) ReadPlayback(ctx context.Context, request PlaybackReadRequest) (Playback, bool, error) {
	var response struct {
		ID           string `json:"Id"`
		RunTimeTicks int64  `json:"RunTimeTicks"`
		UserData     struct {
			Played                bool   `json:"Played"`
			PlaybackPositionTicks int64  `json:"PlaybackPositionTicks"`
			LastPlayedDate        string `json:"LastPlayedDate"`
		} `json:"UserData"`
	}
	requestPath := "/Users/" + url.PathEscape(request.AccountRemoteID) + "/Items/" + url.PathEscape(request.RemoteItemID)
	if err := adapter.client.getJSON(ctx, request.Endpoint, requestPath, &response); err != nil {
		return Playback{}, false, err
	}
	if response.ID == "" {
		return Playback{}, false, nil
	}
	lastPlayedAt, _ := time.Parse(time.RFC3339Nano, response.UserData.LastPlayedDate)
	status := PlaybackUnwatched
	if response.UserData.Played {
		status = PlaybackWatched
	} else if response.UserData.PlaybackPositionTicks > 0 {
		status = PlaybackInProgress
	}
	return Playback{
		Status: status, PositionMS: response.UserData.PlaybackPositionTicks / 10_000,
		DurationMS: response.RunTimeTicks / 10_000, LastPlayedAt: lastPlayedAt,
	}, true, nil
}

func (adapter *MediaBrowserAdapter) ActiveSessions(ctx context.Context, request ActiveSessionRequest) ([]ActiveSession, error) {
	var response []struct {
		UserID         string `json:"UserId"`
		NowPlayingItem *struct {
			ID string `json:"Id"`
		} `json:"NowPlayingItem"`
	}
	if err := adapter.client.getJSON(ctx, request.Endpoint, "/Sessions", &response); err != nil {
		return nil, err
	}
	result := make([]ActiveSession, 0, len(response))
	for _, session := range response {
		if session.NowPlayingItem != nil && session.NowPlayingItem.ID != "" {
			result = append(result, ActiveSession{
				RemoteItemID: session.NowPlayingItem.ID, AccountRemoteID: session.UserID,
			})
		}
	}
	return result, nil
}
