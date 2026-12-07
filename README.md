![Laravel Go PostHog](banners/laravel-go-posthog.png)

# Laravel Go PostHog

[![Release](https://img.shields.io/github/v/release/jeffersongoncalves/laravel-go-posthog?style=flat-square)](https://github.com/jeffersongoncalves/laravel-go-posthog/releases)
[![Tests](https://img.shields.io/github/actions/workflow/status/jeffersongoncalves/laravel-go-posthog/tests.yml?branch=main&label=tests&style=flat-square)](https://github.com/jeffersongoncalves/laravel-go-posthog/actions/workflows/tests.yml)
[![License](https://img.shields.io/github/license/jeffersongoncalves/laravel-go-posthog?style=flat-square)](LICENSE.md)

PostHog client for [Laravel for Go](https://go.laravel.com): event capture (single and batch), identify, alias, feature flags, and the project API (persons, HogQL, insights, session recordings).

Go port of [jeffersongoncalves/laravel-posthog](https://github.com/jeffersongoncalves/laravel-posthog). Failures are a `*posthog.APIError` whose `Message` comes from the body's `detail`, `message` or `error`.

> Laravel for Go is in beta (0.x). This module follows it and may break with it until 1.0.

## Installation

```bash
go get github.com/jeffersongoncalves/laravel-go-posthog
```

```go
import posthog "github.com/jeffersongoncalves/laravel-go-posthog"

laravel.Options{
	Packages: []laravel.Package{posthog.New()},
}
```

## Configuration

| Env | Default | Meaning |
|---|---|---|
| `POSTHOG_HOST` | `https://app.posthog.com` | |
| `POSTHOG_PROJECT_API_KEY` | | Public key, for capture and flags |
| `POSTHOG_PERSONAL_API_KEY` | | For the project API |
| `POSTHOG_PROJECT_ID` | | |
| `POSTHOG_TIMEOUT` | `10` | Seconds |

## Usage

```go
ph := posthog.From(r)

ph.Capture(r, "signup", userID, map[string]any{"plan": "pro"})
ph.Batch(r, []posthog.Event{{Event: "view", DistinctID: userID}})
ph.Identify(r, userID, map[string]any{"email": email})
ph.Alias(r, userID, anonymousID)

on, err := ph.IsFeatureEnabled(r, "beta", userID, nil) // true for an enabled flag or any variant
variant, err := ph.FeatureFlag(r, "checkout", userID, nil)
flags, err := ph.FeatureFlags(r, userID, map[string]any{"company": "acme"})

persons, err := ph.Persons(r, userID)
rows, err := ph.Query(r, "SELECT count() FROM events")
insights, err := ph.Insights(r, url.Values{"limit": {"10"}})
recordings, err := ph.SessionRecordings(r, nil)
```

## Testing

```bash
go test ./...
```

## License

The MIT License (MIT). See [LICENSE](LICENSE.md).
