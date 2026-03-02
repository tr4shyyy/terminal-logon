package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	weatherEnvFile   = ".env"
	weatherLocation  = "Manchester"
	weatherScale     = "F"
	weatherLatitude  = 42.9956
	weatherLongitude = -71.4548
)

type weatherData struct {
	Location       string
	Scale          string
	Condition      string
	Temperature    int
	TimezoneOffset int
	Hourly         []hourlyForecast
	Daily          []dailyForecast
}

type hourlyForecast struct {
	TimeLabel   string
	Temperature int
	Condition   string
}

type dailyForecast struct {
	DayLabel  string
	High      int
	Low       int
	Condition string
}

type openWeatherResponse struct {
	TimezoneOffset int `json:"timezone_offset"`
	Current        struct {
		Temp    float64 `json:"temp"`
		Weather []struct {
			Main string `json:"main"`
		} `json:"weather"`
	} `json:"current"`
	Hourly []struct {
		Dt      int64   `json:"dt"`
		Temp    float64 `json:"temp"`
		Weather []struct {
			Main string `json:"main"`
		} `json:"weather"`
	} `json:"hourly"`
	Daily []struct {
		Dt   int64 `json:"dt"`
		Temp struct {
			Min float64 `json:"min"`
			Max float64 `json:"max"`
		} `json:"temp"`
		Weather []struct {
			Main string `json:"main"`
		} `json:"weather"`
	} `json:"daily"`
}

func fetchWeatherData() (*weatherData, error) {
	apiKey, err := loadWeatherAPIKey()
	if err != nil {
		return nil, err
	}

	url := fmt.Sprintf(
		"https://api.openweathermap.org/data/3.0/onecall?lat=%.4f&lon=%.4f&units=metric&appid=%s",
		weatherLatitude,
		weatherLongitude,
		apiKey,
	)

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("weather request failed: %w", err)
	}

	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("weather fetch failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("weather fetch failed: %s", resp.Status)
	}

	var payload openWeatherResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, fmt.Errorf("weather response parse failed: %w", err)
	}

	condition := "Unknown"
	if len(payload.Current.Weather) > 0 && payload.Current.Weather[0].Main != "" {
		condition = payload.Current.Weather[0].Main
	}

	result := &weatherData{
		Location:       weatherLocation,
		Scale:          weatherScale,
		Condition:      condition,
		Temperature:    toDisplayTemp(payload.Current.Temp, weatherScale),
		TimezoneOffset: payload.TimezoneOffset,
	}

	for _, item := range payload.Hourly {
		if len(result.Hourly) == 12 {
			break
		}

		condition := "Unknown"
		if len(item.Weather) > 0 && item.Weather[0].Main != "" {
			condition = item.Weather[0].Main
		}

		result.Hourly = append(result.Hourly, hourlyForecast{
			TimeLabel:   formatHourLabel(item.Dt, payload.TimezoneOffset),
			Temperature: toDisplayTemp(item.Temp, weatherScale),
			Condition:   condition,
		})
	}

	for index, item := range payload.Daily {
		if index == 0 {
			continue
		}
		if len(result.Daily) == 7 {
			break
		}

		condition := "Unknown"
		if len(item.Weather) > 0 && item.Weather[0].Main != "" {
			condition = item.Weather[0].Main
		}

		result.Daily = append(result.Daily, dailyForecast{
			DayLabel:  formatDayLabel(item.Dt, payload.TimezoneOffset),
			High:      toDisplayTemp(item.Temp.Max, weatherScale),
			Low:       toDisplayTemp(item.Temp.Min, weatherScale),
			Condition: condition,
		})
	}

	return result, nil
}

func loadWeatherAPIKey() (string, error) {
	if key := strings.TrimSpace(os.Getenv("OPENWEATHER_API_KEY")); key != "" {
		return key, nil
	}

	if key, err := loadKeyFromEnvFile(weatherEnvFile); err != nil {
		return "", err
	} else if key != "" {
		return key, nil
	}

	return "", fmt.Errorf("OPENWEATHER_API_KEY not set and %s does not contain it", filepath.Clean(weatherEnvFile))
}

func loadKeyFromEnvFile(path string) (string, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", fmt.Errorf("weather key load failed from %s: %w", filepath.Clean(path), err)
	}

	for _, rawLine := range strings.Split(string(content), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		key, value, found := strings.Cut(line, "=")
		if !found || strings.TrimSpace(key) != "OPENWEATHER_API_KEY" {
			continue
		}

		value = strings.TrimSpace(value)
		value = strings.Trim(value, `"'`)
		if value != "" {
			return value, nil
		}
	}

	return "", nil
}

func toDisplayTemp(temp float64, scale string) int {
	if strings.EqualFold(scale, "F") {
		return int((temp*9)/5 + 32 + 0.5)
	}

	return int(temp + 0.5)
}

func formatHourLabel(unixSeconds int64, offsetSeconds int) string {
	return formatWeatherTime(unixSeconds, offsetSeconds).Format("3 PM")
}

func formatDayLabel(unixSeconds int64, offsetSeconds int) string {
	return formatWeatherTime(unixSeconds, offsetSeconds).Format("Mon")
}

func formatWeatherTime(unixSeconds int64, offsetSeconds int) time.Time {
	return time.Unix(unixSeconds+int64(offsetSeconds), 0).UTC()
}
