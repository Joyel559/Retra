package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type WeatherNowTool struct {
	httpClient *http.Client
}

func NewWeatherNowTool() *WeatherNowTool {
	return &WeatherNowTool{httpClient: &http.Client{Timeout: 10 * time.Second}}
}

func (t *WeatherNowTool) Name() string { return "weather_now" }

func (t *WeatherNowTool) Execute(ctx context.Context, input map[string]string) (string, error) {
	query := input["query"]
	location := extractLocation(query)
	endpoint := "https://wttr.in/" + url.PathEscape(location) + "?format=j1"

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "retrafull/1.0")

	resp, err := t.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("weather api status %d: %s", resp.StatusCode, string(b))
	}

	var payload struct {
		CurrentCondition []struct {
			TempC       string `json:"temp_C"`
			FeelsLikeC  string `json:"FeelsLikeC"`
			Humidity    string `json:"humidity"`
			WindKmph    string `json:"windspeedKmph"`
			LocalObs    string `json:"localObsDateTime"`
			Description []struct {
				Value string `json:"value"`
			} `json:"weatherDesc"`
		} `json:"current_condition"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return "", err
	}
	if len(payload.CurrentCondition) == 0 {
		return "", fmt.Errorf("no weather data returned for %s", location)
	}
	c := payload.CurrentCondition[0]
	desc := "unknown"
	if len(c.Description) > 0 && strings.TrimSpace(c.Description[0].Value) != "" {
		desc = c.Description[0].Value
	}

	return fmt.Sprintf(
		"Current weather in %s:\nCondition: %s\nTemperature: %s°C\nFeels like: %s°C\nHumidity: %s%%\nWind: %s km/h\nObserved at: %s\nSource: %s",
		strings.Title(location), desc, c.TempC, c.FeelsLikeC, c.Humidity, c.WindKmph, c.LocalObs, endpoint,
	), nil
}

func extractLocation(query string) string {
	s := strings.ToLower(strings.TrimSpace(query))
	for _, marker := range []string{"weather in", "weather at", "forecast in", "temperature in"} {
		if idx := strings.Index(s, marker); idx >= 0 {
			loc := strings.TrimSpace(query[idx+len(marker):])
			loc = strings.Trim(loc, " ?!.,")
			loc = stripTrailingTimeWords(loc)
			if loc != "" {
				return loc
			}
		}
	}
	return "nagercoil"
}

func stripTrailingTimeWords(loc string) string {
	parts := strings.Fields(strings.TrimSpace(loc))
	if len(parts) == 0 {
		return loc
	}
	drop := map[string]struct{}{
		"now": {}, "today": {}, "current": {}, "live": {},
	}
	for len(parts) > 0 {
		last := strings.ToLower(parts[len(parts)-1])
		if _, ok := drop[last]; ok {
			parts = parts[:len(parts)-1]
			continue
		}
		break
	}
	return strings.Join(parts, " ")
}
