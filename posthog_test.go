package posthog_test

import (
	"encoding/json"
	"errors"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"

	posthog "github.com/jeffersongoncalves/laravel-go-posthog"
)

func newApp(t *testing.T) (*laraveltest.Client, *httpclienttest.Fake) {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{posthog.New()}}, laraveltest.Env(map[string]string{
		"POSTHOG_HOST":             "https://eu.posthog.com/",
		"POSTHOG_PROJECT_API_KEY":  "phc_pub",
		"POSTHOG_PERSONAL_API_KEY": "phx_secret",
		"POSTHOG_PROJECT_ID":       "7",
	}))
	return client, httpclienttest.New(client)
}

func TestCaptureAndFlags(t *testing.T) {
	client, fake := newApp(t)
	fake.Respond("eu.posthog.com/decide*", httpclienttest.JSON(map[string]any{
		"featureFlags": map[string]any{"beta": true, "checkout": "variant-b", "old": false},
	}))
	fake.Respond("*", httpclienttest.JSON(map[string]any{"status": 1}))
	ctx := client.Context()
	ph := posthog.From(ctx)
	if _, err := ph.Identify(ctx, "u1", map[string]any{"email": "a@b.c"}); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]bool{"beta": true, "checkout": true, "old": false, "missing": false} {
		if on, err := ph.IsFeatureEnabled(ctx, key, "u1", nil); err != nil || on != want {
			t.Errorf("%s = %v, %v", key, on, err)
		}
	}

	sent := fake.Sent()
	var capture struct {
		APIKey     string `json:"api_key"`
		Event      string
		Properties struct {
			Set map[string]any `json:"$set"`
		}
	}
	if sent[0].URL != "https://eu.posthog.com/capture/" || json.Unmarshal(sent[0].Body, &capture) != nil ||
		capture.APIKey != "phc_pub" || capture.Event != "$identify" || capture.Properties.Set["email"] != "a@b.c" ||
		sent[0].Header.Get("Authorization") != "" {
		t.Errorf("capture = %s %s %v", sent[0].URL, sent[0].Body, sent[0].Header)
	}
	if sent[1].URL != "https://eu.posthog.com/decide?v=3" {
		t.Errorf("decide = %s", sent[1].URL)
	}
}

func TestProjectAPIAndErrors(t *testing.T) {
	client, fake := newApp(t)
	fake.Respond("*/query/", httpclienttest.JSON(map[string]any{"detail": "Syntax error"}).WithStatus(400))
	fake.Respond("*", httpclienttest.JSON(map[string]any{"results": []any{}}))
	ctx := client.Context()
	ph := posthog.From(ctx)
	if _, err := ph.Persons(ctx, "u1"); err != nil {
		t.Fatal(err)
	}
	var api *posthog.APIError
	if _, err := ph.Query(ctx, "SELEC 1"); !errors.As(err, &api) || api.Status != 400 || api.Message != "Syntax error" {
		t.Errorf("query = %v", err)
	}

	sent := fake.Sent()
	if sent[0].URL != "https://eu.posthog.com/api/projects/7/persons/?distinct_id=u1" || sent[0].Header.Get("Authorization") != "Bearer phx_secret" {
		t.Errorf("persons = %s %v", sent[0].URL, sent[0].Header)
	}
	var query struct{ Query struct{ Kind string } }
	if json.Unmarshal(sent[1].Body, &query) != nil || query.Query.Kind != "HogQLQuery" {
		t.Errorf("query body = %s", sent[1].Body)
	}
}
