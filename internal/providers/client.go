package providers

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const maximumResponseSize = 8 << 20

var errProviderResponseTooLarge = errors.New("provider response exceeds size limit")

// NewHTTPClient creates the shared client for media-server requests.
func NewHTTPClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	// Retain the write workers' connections between bursts, including TLS sessions.
	transport.MaxIdleConnsPerHost = MaximumConcurrentStateWrites
	return &http.Client{Timeout: 30 * time.Second, Transport: transport}
}

type responseLimitReader struct {
	reader    io.Reader
	remaining int64
	read      int64
}

func (reader *responseLimitReader) Read(buffer []byte) (int, error) {
	if reader.remaining == 0 {
		var probe [1]byte
		count, err := reader.reader.Read(probe[:])
		reader.read += int64(count)
		if count > 0 {
			return 0, errProviderResponseTooLarge
		}
		return 0, err
	}
	if int64(len(buffer)) > reader.remaining {
		buffer = buffer[:reader.remaining]
	}
	count, err := reader.reader.Read(buffer)
	reader.remaining -= int64(count)
	reader.read += int64(count)
	return count, err
}

type providerClient struct {
	httpClient *http.Client
	kind       Kind
}

func (client providerClient) getJSON(ctx context.Context, endpoint Endpoint, requestPath string, target any) error {
	return client.getJSONWithHeaders(ctx, endpoint, requestPath, nil, target)
}

func (client providerClient) getJSONWithHeaders(ctx context.Context, endpoint Endpoint, requestPath string, headers http.Header, target any) error {
	return client.do(ctx, http.MethodGet, endpoint, requestPath, "application/json", headers, func(reader io.Reader) error {
		return json.UnmarshalRead(reader, target)
	})
}

func (client providerClient) postJSON(ctx context.Context, endpoint Endpoint, requestPath string, target any) error {
	return client.do(ctx, http.MethodPost, endpoint, requestPath, "application/json", nil, func(reader io.Reader) error {
		return json.UnmarshalRead(reader, target)
	})
}

func (client providerClient) getXML(ctx context.Context, endpoint Endpoint, requestPath string, target any) error {
	return client.do(ctx, http.MethodGet, endpoint, requestPath, "application/xml", nil, func(reader io.Reader) error {
		return xml.NewDecoder(reader).Decode(target)
	})
}

func (client providerClient) do(
	ctx context.Context,
	method string,
	endpoint Endpoint,
	requestPath string,
	accept string,
	headers http.Header,
	decode func(io.Reader) error,
) error {
	requestURL := strings.TrimRight(endpoint.BaseURL, "/") + "/" + strings.TrimLeft(requestPath, "/")
	request, err := http.NewRequestWithContext(ctx, method, requestURL, nil)
	if err != nil {
		return fmt.Errorf("create %s request: %w", client.kind, err)
	}
	request.Header.Set("Accept", accept)
	request.Header.Set("User-Agent", "seigo/0.1")
	for name, values := range headers {
		for _, value := range values {
			request.Header.Add(name, value)
		}
	}
	if client.kind == Plex {
		request.Header.Set("X-Plex-Token", endpoint.Token)
		request.Header.Set("X-Plex-Client-Identifier", "seigo")
		request.Header.Set("X-Plex-Product", "seigo")
	} else if client.kind == Jellyfin {
		// Jellyfin 12 disables legacy token headers by default.
		request.Header.Set("Authorization", fmt.Sprintf(`MediaBrowser Client="seigo", Device="server", DeviceId="seigo", Version="0.1", Token=%q`, endpoint.Token))
	} else {
		request.Header.Set("X-Emby-Token", endpoint.Token)
		request.Header.Set("Authorization", `MediaBrowser Client="seigo", Device="server", DeviceId="seigo", Version="0.1"`)
	}

	finishMetrics := beginRequestMetrics(ctx)
	var responseBytes int64
	defer func() { finishMetrics(responseBytes) }()
	response, err := client.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("contact %s server: %w", client.kind, err)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden {
		return ErrUnauthorized
	}
	if response.StatusCode == http.StatusNotFound {
		return fmt.Errorf("%s returned HTTP %d: %w", client.kind, response.StatusCode, ErrNotFound)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("%s returned HTTP %d", client.kind, response.StatusCode)
	}
	limited := &responseLimitReader{reader: response.Body, remaining: maximumResponseSize}
	defer func() { responseBytes = limited.read }()
	if err := decode(limited); err != nil {
		if errors.Is(err, errProviderResponseTooLarge) {
			return errProviderResponseTooLarge
		}
		return fmt.Errorf("decode %s response: %w", client.kind, err)
	}
	if _, err := io.Copy(io.Discard, limited); err != nil {
		if errors.Is(err, errProviderResponseTooLarge) {
			return errProviderResponseTooLarge
		}
		return fmt.Errorf("read %s response: %w", client.kind, err)
	}
	return nil
}

func (client providerClient) sendJSON(ctx context.Context, method string, endpoint Endpoint, requestPath string, body any) error {
	var encoded []byte
	var err error
	if body != nil {
		encoded, err = json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode %s request: %w", client.kind, err)
		}
	}
	requestURL := strings.TrimRight(endpoint.BaseURL, "/") + "/" + strings.TrimLeft(requestPath, "/")
	request, err := http.NewRequestWithContext(ctx, method, requestURL, bytes.NewReader(encoded))
	if err != nil {
		return fmt.Errorf("create %s request: %w", client.kind, err)
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "seigo/0.1")
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if client.kind == Plex {
		request.Header.Set("X-Plex-Token", endpoint.Token)
		request.Header.Set("X-Plex-Client-Identifier", "seigo")
		request.Header.Set("X-Plex-Product", "seigo")
	} else if client.kind == Jellyfin {
		// Jellyfin 12 disables legacy token headers by default.
		request.Header.Set("Authorization", fmt.Sprintf(`MediaBrowser Client="seigo", Device="server", DeviceId="seigo", Version="0.1", Token=%q`, endpoint.Token))
	} else {
		request.Header.Set("X-Emby-Token", endpoint.Token)
		request.Header.Set("Authorization", `MediaBrowser Client="seigo", Device="server", DeviceId="seigo", Version="0.1"`)
	}
	finishMetrics := beginRequestMetrics(ctx)
	var responseBytes int64
	defer func() { finishMetrics(responseBytes) }()
	response, err := client.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("contact %s server: %w", client.kind, err)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden {
		return ErrUnauthorized
	}
	if response.StatusCode == http.StatusNotFound {
		return fmt.Errorf("%s returned HTTP %d: %w", client.kind, response.StatusCode, ErrNotFound)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("%s returned HTTP %d", client.kind, response.StatusCode)
	}
	limited := &responseLimitReader{reader: response.Body, remaining: maximumResponseSize}
	_, _ = io.Copy(io.Discard, limited)
	responseBytes = limited.read
	return nil
}
