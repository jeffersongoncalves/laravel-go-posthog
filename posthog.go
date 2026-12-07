// Package posthog is a PostHog client for Laravel for Go: event capture (single and batch),
// identify, alias, feature flags, and the project API (persons, HogQL, insights, session
// recordings).
package posthog

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/httpclient"
)

// APIError is an error status from PostHog. Message comes from detail, message or error; Body is
// the whole JSON body.
type APIError struct {
	Status  int
	Message string
	Body    map[string]any
}

func (e *APIError) Error() string { return "posthog: " + e.Message }

// Result is a PostHog answer.
type Result = map[string]any

// Config holds the package settings.
type Config struct {
	Host           string        // POSTHOG_HOST, default https://app.posthog.com
	ProjectAPIKey  string        // POSTHOG_PROJECT_API_KEY, public key for capture and flags
	PersonalAPIKey string        // POSTHOG_PERSONAL_API_KEY, for the project API
	ProjectID      string        // POSTHOG_PROJECT_ID
	Timeout        time.Duration // POSTHOG_TIMEOUT in seconds, default 10
}

// DefaultConfig is the config without env vars.
func DefaultConfig() Config {
	return Config{Host: "https://app.posthog.com", Timeout: 10 * time.Second}
}

// PostHog is the PostHog client.
type PostHog struct {
	configure []func(cfg *Config)
	config    Config
}

// New returns the package. configure runs after the env vars.
func New(configure ...func(cfg *Config)) *PostHog {
	cfg := DefaultConfig()
	for _, c := range configure {
		c(&cfg)
	}
	return &PostHog{configure: configure, config: cfg}
}

// WithConfig returns a client for cfg (for use without registering the package).
func WithConfig(cfg Config) *PostHog { return &PostHog{config: cfg} }

// Register reads POSTHOG_*.
func (p *PostHog) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := DefaultConfig()
	cfg.Host = env.String("POSTHOG_HOST", cfg.Host)
	cfg.ProjectAPIKey = env.String("POSTHOG_PROJECT_API_KEY", "")
	cfg.PersonalAPIKey = env.String("POSTHOG_PERSONAL_API_KEY", "")
	cfg.ProjectID = env.String("POSTHOG_PROJECT_ID", "")
	cfg.Timeout = time.Duration(env.Int("POSTHOG_TIMEOUT", 10)) * time.Second
	for _, c := range p.configure {
		c(&cfg)
	}
	p.config = cfg
	app.Services(p)
	return nil
}

// From resolves the registered service.
func From(ctx context.Context) *PostHog { return laravel.ServicesOf[*PostHog](ctx) }

func (p *PostHog) http() *httpclient.Client {
	return httpclient.BaseURL(strings.TrimRight(p.config.Host, "/")).Timeout(p.config.Timeout).AcceptJSON()
}

func (p *PostHog) projectPath(path string) string {
	return "/api/projects/" + p.config.ProjectID + "/" + strings.TrimLeft(path, "/")
}

func decode(res *httpclient.Response, err error) (Result, error) {
	if err != nil {
		return nil, err
	}
	var body Result
	_ = json.Unmarshal(res.Body, &body)
	if res.Failed() {
		e := &APIError{Status: res.Status, Message: fmt.Sprintf("PostHog API error (HTTP %d).", res.Status), Body: body}
		for _, key := range []string{"detail", "message", "error"} {
			if s, ok := body[key].(string); ok {
				e.Message = s
				break
			}
		}
		return nil, e
	}
	return body, nil
}

// Ingest posts to a public ingestion endpoint, adding the project api_key to the body.
func (p *PostHog) Ingest(ctx context.Context, path string, query url.Values, body map[string]any) (Result, error) {
	data := map[string]any{"api_key": p.config.ProjectAPIKey}
	maps.Copy(data, body)
	return decode(p.http().Query(query).JSON(data).Post(ctx, path))
}

// Get reads the project API with the personal API key.
func (p *PostHog) Get(ctx context.Context, path string, query url.Values) (Result, error) {
	return decode(p.http().Token(p.config.PersonalAPIKey).Query(query).Get(ctx, p.projectPath(path)))
}

// Post writes to the project API with the personal API key.
func (p *PostHog) Post(ctx context.Context, path string, body any) (Result, error) {
	return decode(p.http().Token(p.config.PersonalAPIKey).JSON(body).Post(ctx, p.projectPath(path)))
}

// Capture captures one event; properties may be nil.
func (p *PostHog) Capture(ctx context.Context, event, distinctID string, properties map[string]any) (Result, error) {
	if properties == nil {
		properties = map[string]any{}
	}
	return p.Ingest(ctx, "/capture/", nil, map[string]any{"event": event, "distinct_id": distinctID, "properties": properties})
}

// Event is one event of a Batch.
type Event struct {
	Event      string         `json:"event"`
	DistinctID string         `json:"distinct_id"`
	Properties map[string]any `json:"properties,omitempty"`
}

// Batch captures many events.
func (p *PostHog) Batch(ctx context.Context, events []Event) (Result, error) {
	return p.Ingest(ctx, "/batch/", nil, map[string]any{"batch": events})
}

// Identify $sets person properties.
func (p *PostHog) Identify(ctx context.Context, distinctID string, properties map[string]any) (Result, error) {
	return p.Capture(ctx, "$identify", distinctID, map[string]any{"$set": properties})
}

// Alias links an alias to a distinct id.
func (p *PostHog) Alias(ctx context.Context, distinctID, alias string) (Result, error) {
	return p.Capture(ctx, "$create_alias", distinctID, map[string]any{"alias": alias})
}

// FeatureFlags returns every flag for a user: key to true/false or the variant name. groups may
// be nil.
func (p *PostHog) FeatureFlags(ctx context.Context, distinctID string, groups map[string]any) (map[string]any, error) {
	body := map[string]any{"distinct_id": distinctID}
	if groups != nil {
		body["groups"] = groups
	}
	res, err := p.Ingest(ctx, "/decide", url.Values{"v": {"3"}}, body)
	if err != nil {
		return nil, err
	}
	flags, _ := res["featureFlags"].(map[string]any)
	if flags == nil {
		flags = map[string]any{}
	}
	return flags, nil
}

// FeatureFlag returns one flag's value, nil when the user doesn't get it.
func (p *PostHog) FeatureFlag(ctx context.Context, key, distinctID string, groups map[string]any) (any, error) {
	flags, err := p.FeatureFlags(ctx, distinctID, groups)
	if err != nil {
		return nil, err
	}
	return flags[key], nil
}

// IsFeatureEnabled is true for an enabled flag or any variant.
func (p *PostHog) IsFeatureEnabled(ctx context.Context, key, distinctID string, groups map[string]any) (bool, error) {
	value, err := p.FeatureFlag(ctx, key, distinctID, groups)
	switch v := value.(type) {
	case bool:
		return v, err
	case string:
		return v != "", err
	}
	return false, err
}

// Persons lists persons, or the ones of distinctID when not "".
func (p *PostHog) Persons(ctx context.Context, distinctID string) (Result, error) {
	query := url.Values{}
	if distinctID != "" {
		query.Set("distinct_id", distinctID)
	}
	return p.Get(ctx, "persons/", query)
}

// Query runs a HogQL query.
func (p *PostHog) Query(ctx context.Context, hogql string) (Result, error) {
	return p.Post(ctx, "query/", map[string]any{"query": map[string]string{"kind": "HogQLQuery", "query": hogql}})
}

// Insights lists insights.
func (p *PostHog) Insights(ctx context.Context, query url.Values) (Result, error) {
	return p.Get(ctx, "insights/", query)
}

// SessionRecordings lists session recordings.
func (p *PostHog) SessionRecordings(ctx context.Context, query url.Values) (Result, error) {
	return p.Get(ctx, "session_recordings/", query)
}
