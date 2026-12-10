package client

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/VictorHeDev/oura-health/internal/models"
	"github.com/VictorHeDev/oura-health/internal/version"
)

const baseURL = "https://api.ouraring.com/v2/usercollection"

type OuraClient struct {
	// BaseURL is a field rather than a constant so tests can point the client
	// at an httptest server instead of the live API.
	BaseURL string
	Token   string
	HTTP    *http.Client
}

func NewOuraClient(token string) *OuraClient {
	return &OuraClient{
		BaseURL: baseURL,
		Token:   token,
		HTTP:    &http.Client{Timeout: 30 * time.Second},
	}
}

func (c *OuraClient) DailySleep(startDate, endDate string) ([]models.DailySleep, error) {
	var resp models.Response[models.DailySleep]
	err := c.get("daily_sleep", dateRange(startDate, endDate), &resp)
	return resp.Data, err
}

func (c *OuraClient) DailyActivity(startDate, endDate string) ([]models.DailyActivity, error) {
	var resp models.Response[models.DailyActivity]
	err := c.get("daily_activity", dateRange(startDate, endDate), &resp)
	return resp.Data, err
}

func (c *OuraClient) DailyReadiness(startDate, endDate string) ([]models.DailyReadiness, error) {
	var resp models.Response[models.DailyReadiness]
	err := c.get("daily_readiness", dateRange(startDate, endDate), &resp)
	return resp.Data, err
}

func (c *OuraClient) get(path string, params url.Values, out any) error {
	req, err := http.NewRequest(http.MethodGet, c.BaseURL+"/"+path, nil)
	if err != nil {
		return fmt.Errorf("build %s request: %w", path, err)
	}
	req.URL.RawQuery = params.Encode()
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("User-Agent", version.UserAgent)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("get %s: %w", path, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("get %s: %s: %s", path, resp.Status, strings.TrimSpace(string(body)))
	}

	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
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
