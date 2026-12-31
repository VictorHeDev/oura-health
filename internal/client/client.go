package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/VictorHeDev/oura-health/internal/models"
	"github.com/VictorHeDev/oura-health/internal/ourahttp"
	"github.com/VictorHeDev/oura-health/internal/version"
)

const baseURL = "https://api.ouraring.com/v2/usercollection"

type OuraClient struct {
	// BaseURL is a field rather than a constant so tests can point the client
	// at an httptest server instead of the live API.
	BaseURL string
	Token   string
	HTTP    *http.Client
	sleep   func(context.Context, time.Duration) error
}

func NewOuraClient(token string) *OuraClient {
	return &OuraClient{
		BaseURL: baseURL,
		Token:   token,
		HTTP:    &http.Client{Timeout: 30 * time.Second},
		sleep:   sleepWithContext,
	}
}

func sleepWithContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (c *OuraClient) DailySleep(ctx context.Context, startDate, endDate string) ([]models.DailySleep, error) {
	return getAll[models.DailySleep](ctx, c, "daily_sleep", startDate, endDate)
}

func (c *OuraClient) DailyActivity(ctx context.Context, startDate, endDate string) ([]models.DailyActivity, error) {
	return getAll[models.DailyActivity](ctx, c, "daily_activity", startDate, endDate)
}

func (c *OuraClient) DailyReadiness(
	ctx context.Context,
	startDate, endDate string,
) ([]models.DailyReadiness, error) {
	return getAll[models.DailyReadiness](ctx, c, "daily_readiness", startDate, endDate)
}

// getAll walks Oura's cursor pagination. Each page carries a next_token; the
// loop stops when that token is empty. Results are appended in page order so the
// caller sees the same order the API served.
func getAll[T any](ctx context.Context, c *OuraClient, path, startDate, endDate string) ([]T, error) {
	var all []T
	nextToken := ""

	for {
		params := dateRange(startDate, endDate)
		if nextToken != "" {
			params.Set("next_token", nextToken)
		}

		var page models.Response[T]
		if err := c.get(ctx, path, params, &page); err != nil {
			return nil, err
		}

		all = append(all, page.Data...)
		if page.NextToken == "" {
			return all, nil
		}
		nextToken = page.NextToken
	}
}

// WalkPages fetches each page for a resource and passes the raw response body
// to fn. The bytes are the original API response, so callers can store them
// without losing fields or null-vs-absent information.
func (c *OuraClient) WalkPages(ctx context.Context, path, startDate, endDate string, fn func([]byte) error) error {
	params := dateRange(startDate, endDate)
	if path == "heartrate" {
		var err error
		params, err = heartRateDateRange(startDate, endDate)
		if err != nil {
			return fmt.Errorf("invalid heartrate date range: %w", err)
		}
	}

	nextToken := ""
	for {
		if nextToken != "" {
			params.Set("next_token", nextToken)
		}

		body, next, err := c.fetchPage(ctx, path, params)
		if err != nil {
			return err
		}
		if err := fn(body); err != nil {
			return err
		}
		if next == "" {
			return nil
		}
		nextToken = next
	}
}

func (c *OuraClient) fetchPage(ctx context.Context, path string, params url.Values) ([]byte, string, error) {
	const maxAttempts = 4

	backoff := 500 * time.Millisecond
	for i := range maxAttempts {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/"+path, nil)
		if err != nil {
			return nil, "", fmt.Errorf("build %s request: %w", path, err)
		}
		req.URL.RawQuery = params.Encode()
		req.Header.Set("Authorization", "Bearer "+c.Token)
		req.Header.Set("User-Agent", version.UserAgent)

		resp, err := c.HTTP.Do(req)
		if err != nil {
			return nil, "", fmt.Errorf("get %s: %w", path, err)
		}

		if resp.StatusCode == http.StatusOK {
			body, err := io.ReadAll(resp.Body)
			resp.Body.Close()
			if err != nil {
				return nil, "", fmt.Errorf("read %s: %w", path, err)
			}
			var envelope struct {
				Data      json.RawMessage `json:"data"`
				NextToken string          `json:"next_token"`
			}
			if err := json.Unmarshal(body, &envelope); err != nil {
				return nil, "", fmt.Errorf("decode %s: %w", path, err)
			}
			if data := strings.TrimSpace(string(envelope.Data)); len(data) == 0 || data[0] != '[' {
				return nil, "", fmt.Errorf("decode %s: expected a data array", path)
			}
			return body, envelope.NextToken, nil
		}

		resp.Body.Close()
		status := fmt.Errorf("get %s: %w", path, ourahttp.StatusError(resp.StatusCode))
		if !shouldRetry(resp.StatusCode) || i == maxAttempts-1 {
			return nil, "", status
		}

		wait := retryDelay(resp.Header.Get("Retry-After"), backoff)
		deadline, bounded := ctx.Deadline()
		if wait > maxRetryWait || (bounded && wait >= time.Until(deadline)) {
			return nil, "", fmt.Errorf("%w (Retry-After exceeds retry budget)", status)
		}
		if err := c.sleep(ctx, wait); err != nil {
			return nil, "", err
		}
		backoff *= 2
		if backoff > 8*time.Second {
			backoff = 8 * time.Second
		}
	}

	return nil, "", fmt.Errorf("get %s: exhausted retries", path)
}

func shouldRetry(status int) bool {
	return status == http.StatusTooManyRequests || status >= 500
}

const maxRetryWait = 5 * time.Minute

func retryDelay(retryAfter string, fallback time.Duration) time.Duration {
	retryAfter = strings.TrimSpace(retryAfter)
	seconds, err := strconv.ParseUint(retryAfter, 10, 64)
	switch {
	case errors.Is(err, strconv.ErrRange), seconds > uint64(maxRetryWait/time.Second):
		return maxRetryWait + time.Second
	case err == nil:
		return time.Duration(seconds) * time.Second
	}
	if at, err := http.ParseTime(retryAfter); err == nil {
		return max(0, time.Until(at))
	}
	return fallback
}

func (c *OuraClient) get(ctx context.Context, path string, params url.Values, out any) error {
	body, _, err := c.fetchPage(ctx, path, params)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("decode %s: %w", path, err)
	}
	return nil
}

func dateRange(startDate, endDate string) url.Values {
	return url.Values{
		"start_date": {startDate},
		"end_date":   {endDate},
	}
}

func heartRateDateRange(startDate, endDate string) (url.Values, error) {
	start, err := time.Parse(time.DateOnly, startDate)
	if err != nil {
		return nil, fmt.Errorf("parse start date: %w", err)
	}
	end, err := time.Parse(time.DateOnly, endDate)
	if err != nil {
		return nil, fmt.Errorf("parse end date: %w", err)
	}
	if end.Before(start) {
		return nil, fmt.Errorf("end date is before start date")
	}
	return url.Values{
		"start_datetime": {start.UTC().Format(time.RFC3339)},
		"end_datetime":   {end.AddDate(0, 0, 1).UTC().Format(time.RFC3339)},
	}, nil
}
