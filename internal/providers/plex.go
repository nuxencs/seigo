package providers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	plexInventoryExcludeElements = "Genre,Director,Writer,Country,Role,Producer,Collection,Field,Similar,Chapter,Marker,Image,UltraBlurColors,Location,Ratings"
	plexPlaybackExcludeElements  = "Media," + plexInventoryExcludeElements
	plexExcludeFields            = "summary,tagline,thumb,art,parentThumb,grandparentThumb,grandparentArt,contentRating,audienceRating,rating,studio,originallyAvailableAt,contentRatingAge,audienceRatingImage,ratingImage"
	plexPlaybackExcludeFields    = plexExcludeFields + ",title,grandparentTitle,parentTitle,parentKey,grandparentKey,key,guid,parentGuid,grandparentGuid,grandparentSlug,type,slug,addedAt,updatedAt,librarySectionTitle,librarySectionID,librarySectionKey,index,parentIndex,year,originalTitle,parentRatingKey,grandparentRatingKey,grandparentTheme,chapterSource,mediaCount,mediaCountOptimized"
)

type PlexAdapter struct {
	serverClient providerClient
	cloudClient  providerClient
	cloudURL     string
}

type plexPlaybackItem struct {
	RatingKey    string `json:"ratingKey"`
	Duration     int64  `json:"duration"`
	ViewCount    int    `json:"viewCount"`
	ViewOffset   int64  `json:"viewOffset"`
	LastViewedAt int64  `json:"lastViewedAt"`
}

type plexGUID struct {
	ID string `json:"id"`
}

type plexMediaItem struct {
	RatingKey            string     `json:"ratingKey"`
	GUID                 string     `json:"guid"`
	Type                 string     `json:"type"`
	Title                string     `json:"title"`
	Year                 int        `json:"year"`
	Duration             int64      `json:"duration"`
	GrandparentTitle     string     `json:"grandparentTitle"`
	GrandparentRatingKey string     `json:"grandparentRatingKey"`
	ParentIndex          int        `json:"parentIndex"`
	Index                int        `json:"index"`
	GUIDs                []plexGUID `json:"Guid"`
	Media                []struct {
		Parts []struct {
			File string `json:"file"`
		} `json:"Part"`
	} `json:"Media"`
	ViewCount    int   `json:"viewCount"`
	ViewOffset   int64 `json:"viewOffset"`
	LastViewedAt int64 `json:"lastViewedAt"`
}

func NewPlexAdapter(client *http.Client, cloudURL string) *PlexAdapter {
	providerHTTP := providerClient{httpClient: client, kind: Plex}
	return &PlexAdapter{serverClient: providerHTTP, cloudClient: providerHTTP, cloudURL: cloudURL}
}

func (adapter *PlexAdapter) Inspect(ctx context.Context, endpoint Endpoint) (ServerInfo, error) {
	var response struct {
		MediaContainer struct {
			MachineIdentifier string `json:"machineIdentifier"`
			FriendlyName      string `json:"friendlyName"`
			Version           string `json:"version"`
		} `json:"MediaContainer"`
	}
	if err := adapter.serverClient.getJSON(ctx, endpoint, "/", &response); err != nil {
		return ServerInfo{}, err
	}
	return ServerInfo{
		ID:      response.MediaContainer.MachineIdentifier,
		Name:    response.MediaContainer.FriendlyName,
		Version: response.MediaContainer.Version,
	}, nil
}

func (adapter *PlexAdapter) DiscoverAccounts(
	ctx context.Context,
	endpoint Endpoint,
	server ServerInfo,
) ([]RemoteAccount, error) {
	cloudEndpoint := Endpoint{BaseURL: adapter.cloudURL, Token: endpoint.Token}
	var current struct {
		ID           int64  `json:"id"`
		UUID         string `json:"uuid"`
		Username     string `json:"username"`
		Title        string `json:"title"`
		FriendlyName string `json:"friendlyName"`
		Email        string `json:"email"`
	}
	if err := adapter.cloudClient.getJSON(ctx, cloudEndpoint, "/api/v2/user", &current); err != nil {
		return nil, err
	}
	currentID := firstNonEmpty(current.UUID, strconv.FormatInt(current.ID, 10))
	accounts := []RemoteAccount{{
		RemoteID:        currentID,
		Name:            firstNonEmpty(current.FriendlyName, current.Title, current.Username, current.Email, currentID),
		IsAdministrator: true,
		CredentialState: CredentialConnection,
	}}

	var home struct {
		Users []struct {
			ID           int64  `json:"id"`
			UUID         string `json:"uuid"`
			Username     string `json:"username"`
			Title        string `json:"title"`
			FriendlyName string `json:"friendlyName"`
			Email        string `json:"email"`
			Admin        bool   `json:"admin"`
			Restricted   bool   `json:"restricted"`
		} `json:"users"`
	}
	if err := adapter.cloudClient.getJSON(ctx, cloudEndpoint, "/api/v2/home/users", &home); err == nil {
		for _, user := range home.Users {
			remoteID := firstNonEmpty(user.UUID, strconv.FormatInt(user.ID, 10))
			if remoteID == currentID || remoteID == "" {
				continue
			}
			accounts = append(accounts, RemoteAccount{
				RemoteID:        remoteID,
				Name:            firstNonEmpty(user.FriendlyName, user.Title, user.Username, user.Email, remoteID),
				IsAdministrator: user.Admin,
				CredentialState: CredentialRequiresPIN,
			})
		}
	}

	externalAccounts, err := adapter.discoverExternalAccounts(ctx, cloudEndpoint, server.ID)
	if err == nil {
		accounts = mergeAccounts(accounts, externalAccounts)
	}
	sort.Slice(accounts, func(left, right int) bool { return accounts[left].Name < accounts[right].Name })
	return accounts, nil
}

func (adapter *PlexAdapter) DiscoverLibraries(ctx context.Context, endpoint Endpoint) ([]Library, error) {
	var response struct {
		MediaContainer struct {
			Directories []struct {
				Key   string `json:"key"`
				Title string `json:"title"`
				Type  string `json:"type"`
			} `json:"Directory"`
		} `json:"MediaContainer"`
	}
	if err := adapter.serverClient.getJSON(ctx, endpoint, "/library/sections", &response); err != nil {
		return nil, err
	}
	libraries := make([]Library, 0, len(response.MediaContainer.Directories))
	for _, directory := range response.MediaContainer.Directories {
		libraries = append(libraries, Library{
			RemoteID:       directory.Key,
			Name:           directory.Title,
			CollectionType: directory.Type,
			Supported:      SupportedCollectionType(directory.Type),
		})
	}
	sort.Slice(libraries, func(left, right int) bool { return libraries[left].Name < libraries[right].Name })
	return libraries, nil
}

func (adapter *PlexAdapter) ReadInventory(ctx context.Context, request InventoryRequest) ([]InventoryItem, error) {
	read := func(mediaType int, excludeElements string, visit func([]plexMediaItem)) error {
		const pageSize = 1000
		query := url.Values{}
		query.Set("type", strconv.Itoa(mediaType))
		query.Set("includeGuids", "1")
		query.Set("excludeElements", excludeElements)
		query.Set("excludeFields", plexExcludeFields)
		path := "/library/sections/" + url.PathEscape(request.LibraryRemoteID) + "/all?" + query.Encode()
		readCount := 0
		for start := 0; ; start += pageSize {
			var response struct {
				MediaContainer struct {
					TotalSize int             `json:"totalSize"`
					Metadata  []plexMediaItem `json:"Metadata"`
				} `json:"MediaContainer"`
			}
			headers := make(http.Header)
			headers.Set("X-Plex-Container-Start", strconv.Itoa(start))
			headers.Set("X-Plex-Container-Size", strconv.Itoa(pageSize))
			if err := adapter.serverClient.getJSONWithHeaders(ctx, request.Endpoint, path, headers, &response); err != nil {
				return err
			}
			visit(response.MediaContainer.Metadata)
			readCount += len(response.MediaContainer.Metadata)
			if len(response.MediaContainer.Metadata) < pageSize ||
				(response.MediaContainer.TotalSize > 0 && readCount >= response.MediaContainer.TotalSize) {
				break
			}
		}
		return nil
	}

	seriesIDs := make(map[string][]ProviderID)
	remoteType, mediaType := 1, MediaMovie
	if request.CollectionType != "movie" {
		remoteType, mediaType = 4, MediaEpisode
		if err := read(2, plexPlaybackExcludeElements, func(shows []plexMediaItem) {
			for _, show := range shows {
				seriesIDs[show.RatingKey] = parsePlexGUIDs(show.GUIDs)
			}
		}); err != nil {
			return nil, err
		}
	}
	// Convert each page before reading the next; raw metadata does not span the library.
	pages := make([][]InventoryItem, 0)
	if err := read(remoteType, plexInventoryExcludeElements, func(values []plexMediaItem) {
		page := make([]InventoryItem, len(values))
		for index, value := range values {
			page[index] = plexInventoryItem(value, mediaType, seriesIDs[value.GrandparentRatingKey])
		}
		pages = append(pages, page)
	}); err != nil {
		return nil, err
	}
	result := slices.Concat(pages...)
	if result == nil {
		result = []InventoryItem{}
	}
	return result, nil
}

func (adapter *PlexAdapter) ReadAccountPlayback(ctx context.Context, request InventoryRequest) ([]PlaybackRecord, error) {
	remoteType := 1
	if request.CollectionType != "movie" {
		remoteType = 4
	}
	query := url.Values{}
	query.Set("type", strconv.Itoa(remoteType))
	query.Set("excludeElements", plexPlaybackExcludeElements)
	query.Set("excludeFields", plexPlaybackExcludeFields)
	records := make([]PlaybackRecord, 0)
	if err := adapter.readPlaybackPages(ctx, request.Endpoint, request.LibraryRemoteID, query, func(values []plexPlaybackItem) {
		for _, value := range values {
			if value.RatingKey == "" {
				continue
			}
			records = append(records, PlaybackRecord{
				RemoteID: value.RatingKey,
				Playback: plexPlaybackFromFields(value.ViewCount, value.ViewOffset, value.Duration, value.LastViewedAt),
			})
		}
	}); err != nil {
		return nil, err
	}
	return records, nil
}

func (adapter *PlexAdapter) ReadActivePlayback(ctx context.Context, request InventoryRequest) ([]PlaybackRecord, error) {
	remoteType := 1
	watchedKey, inProgressKey := "unwatched", "inProgress"
	if request.CollectionType != "movie" {
		remoteType = 4
		watchedKey, inProgressKey = "episode.unwatched", "episode.inProgress"
	}
	seen := make(map[string]struct{})
	records := make([]PlaybackRecord, 0)
	collect := func(filterKey, filterValue string) error {
		query := url.Values{}
		query.Set("type", strconv.Itoa(remoteType))
		query.Set(filterKey, filterValue)
		query.Set("excludeElements", plexPlaybackExcludeElements)
		query.Set("excludeFields", plexPlaybackExcludeFields)
		return adapter.readPlaybackPages(ctx, request.Endpoint, request.LibraryRemoteID, query, func(values []plexPlaybackItem) {
			for _, value := range values {
				if value.RatingKey == "" {
					continue
				}
				if _, exists := seen[value.RatingKey]; exists {
					continue
				}
				seen[value.RatingKey] = struct{}{}
				records = append(records, PlaybackRecord{
					RemoteID: value.RatingKey,
					Playback: plexPlaybackFromFields(value.ViewCount, value.ViewOffset, value.Duration, value.LastViewedAt),
				})
			}
		})
	}
	if err := collect(watchedKey, "0"); err != nil {
		return nil, err
	}
	if err := collect(inProgressKey, "1"); err != nil {
		return nil, err
	}
	return records, nil
}

func (adapter *PlexAdapter) SupportsAccountWidePoll() bool {
	return false
}

func (adapter *PlexAdapter) ReadRecentWatched(ctx context.Context, request InventoryRequest, start, limit int) (WatchedHeadPage, error) {
	remoteType, watchedKey := 1, "unwatched"
	if request.CollectionType != "movie" {
		remoteType, watchedKey = 4, "episode.unwatched"
	}
	query := url.Values{}
	query.Set("type", strconv.Itoa(remoteType))
	query.Set(watchedKey, "0")
	query.Set("sort", "lastViewedAt:desc")
	query.Set("excludeElements", plexPlaybackExcludeElements)
	query.Set("excludeFields", plexPlaybackExcludeFields)
	path := "/library/sections/" + url.PathEscape(request.LibraryRemoteID) + "/all?" + query.Encode()
	headers := make(http.Header)
	headers.Set("X-Plex-Container-Start", strconv.Itoa(start))
	headers.Set("X-Plex-Container-Size", strconv.Itoa(limit))
	var response struct {
		MediaContainer struct {
			TotalSize int                `json:"totalSize"`
			Metadata  []plexPlaybackItem `json:"Metadata"`
		} `json:"MediaContainer"`
	}
	if err := adapter.serverClient.getJSONWithHeaders(ctx, request.Endpoint, path, headers, &response); err != nil {
		return WatchedHeadPage{}, err
	}
	records := make([]PlaybackRecord, 0, len(response.MediaContainer.Metadata))
	for _, value := range response.MediaContainer.Metadata {
		if value.RatingKey == "" {
			continue
		}
		records = append(records, PlaybackRecord{
			RemoteID: value.RatingKey,
			Playback: plexPlaybackFromFields(value.ViewCount, value.ViewOffset, value.Duration, value.LastViewedAt),
		})
	}
	return WatchedHeadPage{
		TotalWatched: response.MediaContainer.TotalSize,
		Records:      records,
	}, nil
}

func (adapter *PlexAdapter) ReadInProgress(ctx context.Context, request InventoryRequest) ([]PlaybackRecord, error) {
	remoteType, inProgressKey := 1, "inProgress"
	if request.CollectionType != "movie" {
		remoteType, inProgressKey = 4, "episode.inProgress"
	}
	query := url.Values{}
	query.Set("type", strconv.Itoa(remoteType))
	query.Set(inProgressKey, "1")
	query.Set("excludeElements", plexPlaybackExcludeElements)
	query.Set("excludeFields", plexPlaybackExcludeFields)
	records := make([]PlaybackRecord, 0)
	if err := adapter.readPlaybackPages(ctx, request.Endpoint, request.LibraryRemoteID, query, func(values []plexPlaybackItem) {
		for _, value := range values {
			if value.RatingKey == "" {
				continue
			}
			records = append(records, PlaybackRecord{
				RemoteID: value.RatingKey,
				Playback: plexPlaybackFromFields(value.ViewCount, value.ViewOffset, value.Duration, value.LastViewedAt),
			})
		}
	}); err != nil {
		return nil, err
	}
	return records, nil
}

func (adapter *PlexAdapter) readPlaybackPages(
	ctx context.Context,
	endpoint Endpoint,
	libraryRemoteID string,
	query url.Values,
	visit func([]plexPlaybackItem),
) error {
	const pageSize = 2000
	path := "/library/sections/" + url.PathEscape(libraryRemoteID) + "/all?" + query.Encode()
	readCount := 0
	for start := 0; ; start += pageSize {
		var response struct {
			MediaContainer struct {
				TotalSize int                `json:"totalSize"`
				Metadata  []plexPlaybackItem `json:"Metadata"`
			} `json:"MediaContainer"`
		}
		headers := make(http.Header)
		headers.Set("X-Plex-Container-Start", strconv.Itoa(start))
		headers.Set("X-Plex-Container-Size", strconv.Itoa(pageSize))
		if err := adapter.serverClient.getJSONWithHeaders(ctx, endpoint, path, headers, &response); err != nil {
			return err
		}
		visit(response.MediaContainer.Metadata)
		readCount += len(response.MediaContainer.Metadata)
		if len(response.MediaContainer.Metadata) < pageSize ||
			(response.MediaContainer.TotalSize > 0 && readCount >= response.MediaContainer.TotalSize) {
			break
		}
	}
	return nil
}

func plexInventoryItem(value plexMediaItem, mediaType MediaType, seriesIDs []ProviderID) InventoryItem {
	path := ""
	if len(value.Media) > 0 && len(value.Media[0].Parts) > 0 {
		path = value.Media[0].Parts[0].File
	}
	return InventoryItem{
		RemoteID: value.RatingKey, Type: mediaType, Title: value.Title, Year: value.Year,
		SeriesTitle: value.GrandparentTitle, SeasonNumber: value.ParentIndex, EpisodeNumber: value.Index,
		DurationMS: value.Duration, Path: path, DirectIDs: parsePlexGUIDs(value.GUIDs), SeriesIDs: seriesIDs,
		Playback: plexPlayback(value),
	}
}

func plexPlayback(value plexMediaItem) Playback {
	return plexPlaybackFromFields(value.ViewCount, value.ViewOffset, value.Duration, value.LastViewedAt)
}

func plexPlaybackFromFields(viewCount int, viewOffset, duration, lastViewedAtUnix int64) Playback {
	status := PlaybackUnwatched
	if viewCount > 0 {
		status = PlaybackWatched
	} else if viewOffset > 0 {
		status = PlaybackInProgress
	}
	lastPlayedAt := time.Time{}
	if lastViewedAtUnix > 0 {
		lastPlayedAt = time.Unix(lastViewedAtUnix, 0).UTC()
	}
	return Playback{Status: status, PositionMS: viewOffset, DurationMS: duration, LastPlayedAt: lastPlayedAt}
}

func (adapter *PlexAdapter) WritePlaybackState(ctx context.Context, request StateWriteRequest) error {
	query := url.Values{}
	query.Set("identifier", "com.plexapp.plugins.library")
	query.Set("key", request.RemoteItemID)
	requestPath := ""
	method := http.MethodGet
	switch request.Playback.Status {
	case PlaybackWatched:
		requestPath = "/:/scrobble"
	case PlaybackUnwatched:
		requestPath = "/:/unscrobble"
	case PlaybackInProgress:
		if request.PreviousStatus == PlaybackWatched {
			unwatch := url.Values{}
			unwatch.Set("identifier", "com.plexapp.plugins.library")
			unwatch.Set("key", request.RemoteItemID)
			if err := adapter.serverClient.sendJSON(ctx, http.MethodGet, request.Endpoint, "/:/unscrobble?"+unwatch.Encode(), nil); err != nil {
				return err
			}
		}
		requestPath = "/:/timeline/"
		method = http.MethodPost
		query.Set("ratingKey", request.RemoteItemID)
		query.Set("key", "/library/metadata/"+request.RemoteItemID)
		query.Set("state", "stopped")
		query.Set("time", strconv.FormatInt(request.Playback.PositionMS, 10))
		query.Set("duration", strconv.FormatInt(request.Playback.DurationMS, 10))
		query.Set("X-Plex-Client-Identifier", "seigo")
	default:
		return fmt.Errorf("unsupported playback status %q", request.Playback.Status)
	}
	return adapter.serverClient.sendJSON(ctx, method, request.Endpoint, requestPath+"?"+query.Encode(), nil)
}

func (adapter *PlexAdapter) ReadPlayback(ctx context.Context, request PlaybackReadRequest) (Playback, bool, error) {
	var response struct {
		MediaContainer struct {
			Metadata []plexPlaybackItem `json:"Metadata"`
		} `json:"MediaContainer"`
	}
	query := url.Values{}
	query.Set("excludeElements", plexPlaybackExcludeElements)
	query.Set("excludeFields", plexPlaybackExcludeFields)
	requestPath := "/library/metadata/" + url.PathEscape(request.RemoteItemID) + "?" + query.Encode()
	if err := adapter.serverClient.getJSON(ctx, request.Endpoint, requestPath, &response); err != nil {
		if errors.Is(err, ErrNotFound) {
			return Playback{}, false, nil
		}
		return Playback{}, false, err
	}
	if len(response.MediaContainer.Metadata) == 0 {
		return Playback{}, false, nil
	}
	item := response.MediaContainer.Metadata[0]
	return plexPlaybackFromFields(item.ViewCount, item.ViewOffset, item.Duration, item.LastViewedAt), true, nil
}

func (adapter *PlexAdapter) ActiveSessions(ctx context.Context, request ActiveSessionRequest) ([]ActiveSession, error) {
	var response struct {
		MediaContainer struct {
			Metadata []struct {
				RatingKey string `json:"ratingKey"`
				User      struct {
					Title string `json:"title"`
				} `json:"User"`
			} `json:"Metadata"`
		} `json:"MediaContainer"`
	}
	if err := adapter.serverClient.getJSON(ctx, request.Endpoint, "/status/sessions", &response); err != nil {
		return nil, err
	}
	result := make([]ActiveSession, 0, len(response.MediaContainer.Metadata))
	for _, session := range response.MediaContainer.Metadata {
		if session.RatingKey == "" {
			continue
		}
		result = append(result, ActiveSession{
			RemoteItemID: session.RatingKey, AccountName: session.User.Title,
		})
	}
	return result, nil
}

func (adapter *PlexAdapter) ProvisionAccountCredential(ctx context.Context, request AccountCredentialRequest) (string, error) {
	pin := strings.TrimSpace(request.PIN)
	if len(pin) != 4 {
		return "", errors.New("Plex PIN must contain exactly 4 digits")
	}
	for _, value := range pin {
		if value < '0' || value > '9' {
			return "", errors.New("Plex PIN must contain exactly 4 digits")
		}
	}
	if request.ServerID == "" || request.AccountRemoteID == "" {
		return "", errors.New("Plex account credential request is incomplete")
	}

	cloudEndpoint := Endpoint{BaseURL: adapter.cloudURL, Token: request.Endpoint.Token}
	query := url.Values{}
	query.Set("pin", pin)
	var switched struct {
		AuthToken string `json:"authToken"`
	}
	requestPath := "/api/v2/home/users/" + url.PathEscape(request.AccountRemoteID) + "/switch?" + query.Encode()
	if err := adapter.cloudClient.postJSON(ctx, cloudEndpoint, requestPath, &switched); err != nil {
		return "", fmt.Errorf("switch Plex Home user: %w", err)
	}
	if switched.AuthToken == "" {
		return "", errors.New("Plex did not return a temporary account token")
	}

	resourcesEndpoint := Endpoint{BaseURL: adapter.cloudURL, Token: switched.AuthToken}
	var resources []struct {
		Provides         string `json:"provides"`
		ClientIdentifier string `json:"clientIdentifier"`
		AccessToken      string `json:"accessToken"`
	}
	if err := adapter.cloudClient.getJSON(ctx, resourcesEndpoint, "/api/v2/resources?includeIPv6=1&includeHttps=1&includeRelay=1", &resources); err != nil {
		return "", fmt.Errorf("resolve Plex server credential: %w", err)
	}
	for _, resource := range resources {
		if resource.Provides == "server" && resource.ClientIdentifier == request.ServerID && resource.AccessToken != "" {
			return resource.AccessToken, nil
		}
	}
	return "", errors.New("Plex did not return an account credential for this server")
}

func (adapter *PlexAdapter) discoverExternalAccounts(
	ctx context.Context,
	endpoint Endpoint,
	serverID string,
) ([]RemoteAccount, error) {
	var users struct {
		Users []struct {
			ID       string `xml:"id,attr"`
			UUID     string `xml:"uuid,attr"`
			Title    string `xml:"title,attr"`
			Username string `xml:"username,attr"`
			Email    string `xml:"email,attr"`
		} `xml:"User"`
	}
	if err := adapter.cloudClient.getXML(ctx, endpoint, "/api/users", &users); err != nil {
		return nil, err
	}
	var shares struct {
		Servers []struct {
			UserID      string `xml:"userID,attr"`
			AccessToken string `xml:"accessToken,attr"`
		} `xml:"SharedServer"`
	}
	if err := adapter.cloudClient.getXML(ctx, endpoint, "/api/servers/"+serverID+"/shared_servers", &shares); err != nil {
		return nil, err
	}
	tokens := make(map[string]string, len(shares.Servers))
	for _, share := range shares.Servers {
		tokens[share.UserID] = share.AccessToken
	}
	accounts := make([]RemoteAccount, 0, len(users.Users))
	for _, user := range users.Users {
		remoteID := firstNonEmpty(user.UUID, user.ID)
		if remoteID == "" {
			continue
		}
		state := CredentialRequiresPIN
		token := tokens[user.ID]
		if token != "" {
			state = CredentialAccount
		}
		accounts = append(accounts, RemoteAccount{
			RemoteID:        remoteID,
			Name:            firstNonEmpty(user.Title, user.Username, user.Email, remoteID),
			CredentialState: state,
			Token:           token,
		})
	}
	return accounts, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" && value != "0" {
			return value
		}
	}
	return ""
}

func mergeAccounts(existing, additions []RemoteAccount) []RemoteAccount {
	seen := make(map[string]struct{}, len(existing))
	for _, account := range existing {
		seen[account.RemoteID] = struct{}{}
	}
	for _, account := range additions {
		if _, ok := seen[account.RemoteID]; ok {
			continue
		}
		existing = append(existing, account)
		seen[account.RemoteID] = struct{}{}
	}
	return existing
}
