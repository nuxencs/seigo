# Jellyfin 12 API authentication

Research date: 2026-09-26

## Finding

Jellyfin 12 disables legacy authorization, including `X-Emby-Token`, on new and existing installations. Seigo must send the API key in the `Token` field of the `Authorization: MediaBrowser ...` header. A key can remain valid and visible in Jellyfin while requests that use the old header fail. [Sources: release announcement](https://jellyfin.org/posts/jellyfin-release-12.0/#http-api), [token parser](https://github.com/jellyfin/jellyfin/blob/ee91c75e777da41a9c4f4855e70adc604fbf2ef8/Jellyfin.Server.Implementations/Security/AuthorizationContext.cs#L84-L110).

## Release status

The release name is 12.0, rather than 10.12.0. The server reports `12.0.0`. [Source: versioning explanation](https://jellyfin.org/posts/jellyfin-release-12.0/#why-120).

At the research date, 12.1 was the latest stable release, published on 2026-09-15 UTC. The 12.0 GitHub release was published on 2026-09-08 UTC; its announcement is dated September 7. [Sources: 12.1 release](https://github.com/jellyfin/jellyfin/releases/tag/v12.1), [12.0 release](https://github.com/jellyfin/jellyfin/releases/tag/v12.0), [announcement](https://jellyfin.org/posts/jellyfin-release-12.0/).

Source inspection used the local clone of tag `v12.1`, commit `ee91c75e777da41a9c4f4855e70adc604fbf2ef8`.

## What changed

- Jellyfin reads `Token` from the `MediaBrowser` authorization header without the legacy option. It reads `X-Emby-Token` and `X-MediaBrowser-Token` only when `EnableLegacyAuthorization` is enabled. [Source: token extraction](https://github.com/jellyfin/jellyfin/blob/ee91c75e777da41a9c4f4855e70adc604fbf2ef8/Jellyfin.Server.Implementations/Security/AuthorizationContext.cs#L84-L110).
- A migration explicitly sets `EnableLegacyAuthorization` to `false` and saves the configuration. This applies the new behavior to existing installations. [Source: migration](https://github.com/jellyfin/jellyfin/blob/ee91c75e777da41a9c4f4855e70adc604fbf2ef8/Jellyfin.Server/Migrations/Routines/20260531160000_DisableLegacyAuthorization.cs#L24-L30).
- After extracting a token, Jellyfin still authenticates it against the stored API key value. The legacy authorization migration changes configuration, not key values. [Sources: API key lookup](https://github.com/jellyfin/jellyfin/blob/ee91c75e777da41a9c4f4855e70adc604fbf2ef8/Jellyfin.Server.Implementations/Security/AuthorizationContext.cs#L193-L216), [migration](https://github.com/jellyfin/jellyfin/blob/ee91c75e777da41a9c4f4855e70adc604fbf2ef8/Jellyfin.Server/Migrations/Routines/20260531160000_DisableLegacyAuthorization.cs#L24-L30).
- Re-enabling legacy authorization is a temporary compatibility option. Upstream plans to remove that option in a future release. [Source: upstream change description](https://github.com/jellyfin/jellyfin/pull/15559).

## Seigo diagnosis

Before the fix, both request paths in [the provider client](../../internal/providers/client.go), at Seigo revision `0bd691d1fa1859a9f869328e8f3daa7192ada15c`, sent the key only through `X-Emby-Token`. The `Authorization` header contained client metadata but no `Token` field.

Read-only requests to the configured server on 2026-09-26 established the failure. The server reported `12.1.0`. All three requests used the same stored key and the same `/System/Info` endpoint:

| Request | Result |
| --- | --- |
| Original Seigo headers | HTTP 401 |
| Key included in the `Authorization` header | HTTP 200 |
| Original Seigo headers, repeated | HTTP 401 |

This controlled comparison confirms that the existing key is valid. The failure is caused by how Seigo sends it. No key replacement is required for this connection. Server addresses and credentials are omitted.

## Implementation guidance

For Jellyfin, include the existing key in the supported header on both request paths:

```http
Authorization: MediaBrowser Client="seigo", Device="server", DeviceId="seigo", Version="0.1", Token="<API_KEY>"
```

The `MediaBrowser` scheme and `Token` field match the server parser. [Source: authorization parser](https://github.com/jellyfin/jellyfin/blob/ee91c75e777da41a9c4f4855e70adc604fbf2ef8/Jellyfin.Server.Implementations/Security/AuthorizationContext.cs#L229-L268).

Keep the change specific to Jellyfin. This investigation did not test a live Emby server. Regression coverage should reject a Jellyfin request that omits the key from `Authorization`, even when `X-Emby-Token` is present.

## Backward compatibility

The `Authorization: MediaBrowser ... Token="..."` format also works with the older Jellyfin versions checked below. Each version accepts the `MediaBrowser` scheme and reads the `Token` field before any legacy header fallback. No version-specific header selection is needed for these versions.

| Version | Source evidence |
| --- | --- |
| 10.9.11 | [Token extraction](https://github.com/jellyfin/jellyfin/blob/7bbdfc0d4943b1823d82cb85795a707a6e3a9b4d/Jellyfin.Server.Implementations/Security/AuthorizationContext.cs#L79-L90), [header and scheme](https://github.com/jellyfin/jellyfin/blob/7bbdfc0d4943b1823d82cb85795a707a6e3a9b4d/Jellyfin.Server.Implementations/Security/AuthorizationContext.cs#L230-L267) |
| 10.10.7 | [Token extraction](https://github.com/jellyfin/jellyfin/blob/aefb9b2cffca3ccb7a95d89af0d9fb2040de6ed3/Jellyfin.Server.Implementations/Security/AuthorizationContext.cs#L79-L90), [header and scheme](https://github.com/jellyfin/jellyfin/blob/aefb9b2cffca3ccb7a95d89af0d9fb2040de6ed3/Jellyfin.Server.Implementations/Security/AuthorizationContext.cs#L230-L267) |
| 10.11.11 | [Token extraction](https://github.com/jellyfin/jellyfin/blob/1fbd8739292cce610231be93daf43368733edf63/Jellyfin.Server.Implementations/Security/AuthorizationContext.cs#L84-L95), [header and scheme](https://github.com/jellyfin/jellyfin/blob/1fbd8739292cce610231be93daf43368733edf63/Jellyfin.Server.Implementations/Security/AuthorizationContext.cs#L229-L268) |

These checks used local clones of the exact release tags. They establish authentication compatibility from source, not complete Seigo compatibility with every API in those releases. Live verification covered Jellyfin 12.1.0 only. Earlier Jellyfin versions and Emby were not checked.

## Verification after the fix

The discovery and playback-write contract tests failed with the original headers and passed after the fix. The provider, inventory, sync, and HTTP API tests passed. `go vet ./internal/providers` also passed.

After restarting the local backend, the same Seigo connection refresh returned HTTP 200 and discovered 3 users and 5 libraries on Jellyfin 12.1.0. The automatic sync completed with zero inventory issues and zero failed operations. The existing key was unchanged.
