package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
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
	List []struct {
		Dt      int64 `json:"dt"`
		Weather []struct {
			Main string `json:"main"`
		} `json:"weather"`
		Main struct {
			Temp    float64 `json:"temp"`
			TempMin float64 `json:"temp_min"`
			TempMax float64 `json:"temp_max"`
		} `json:"main"`
	} `json:"list"`
	City struct {
		Timezone int `json:"timezone"`
	} `json:"city"`
}

func fetchWeatherData() (*weatherData, error) {
	apiKey, err := loadWeatherAPIKey()
	if err != nil {
		return nil, err
	}

	endpoint := fmt.Sprintf(
		"https://api.openweathermap.org/data/2.5/forecast?lat=%.4f&lon=%.4f&units=metric",
		weatherLatitude,
		weatherLongitude,
	)

	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("weather request failed: %w", err)
	}
	query := req.URL.Query()
	query.Set("appid", apiKey)
	req.URL.RawQuery = query.Encode()

	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		// HTTP client errors can include the full URL, including appid.
		return nil, fmt.Errorf("weather fetch failed (timeout: %t)", os.IsTimeout(err))
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("weather fetch failed: %s", resp.Status)
	}

	var payload openWeatherResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, fmt.Errorf("weather response parse failed: %w", err)
	}

	if len(payload.List) == 0 {
		return nil, fmt.Errorf("weather response parse failed: forecast list was empty")
	}

	current := payload.List[0]
	condition := "Unknown"
	if len(current.Weather) > 0 && current.Weather[0].Main != "" {
		condition = current.Weather[0].Main
	}

	result := &weatherData{
		Location:       weatherLocation,
		Scale:          weatherScale,
		Condition:      condition,
		Temperature:    toDisplayTemp(current.Main.Temp, weatherScale),
		TimezoneOffset: payload.City.Timezone,
	}

	for _, item := range payload.List {
		if len(result.Hourly) == 4 {
			break
		}

		condition := "Unknown"
		if len(item.Weather) > 0 && item.Weather[0].Main != "" {
			condition = item.Weather[0].Main
		}

		result.Hourly = append(result.Hourly, hourlyForecast{
			TimeLabel:   formatHourLabel(item.Dt, payload.City.Timezone),
			Temperature: toDisplayTemp(item.Main.Temp, weatherScale),
			Condition:   condition,
		})
	}

	currentDay := formatWeatherTime(current.Dt, payload.City.Timezone).Format("2006-01-02")
	dailyBuckets := make(map[string][]struct {
		low       float64
		high      float64
		condition string
		dt        int64
	})
	dayOrder := make([]string, 0, 5)

	for _, item := range payload.List {
		dayKey := formatWeatherTime(item.Dt, payload.City.Timezone).Format("2006-01-02")
		if dayKey == currentDay {
			continue
		}

		if _, exists := dailyBuckets[dayKey]; !exists {
			if len(dayOrder) == 5 {
				continue
			}
			dayOrder = append(dayOrder, dayKey)
		}

		condition := "Unknown"
		if len(item.Weather) > 0 && item.Weather[0].Main != "" {
			condition = item.Weather[0].Main
		}

		dailyBuckets[dayKey] = append(dailyBuckets[dayKey], struct {
			low       float64
			high      float64
			condition string
			dt        int64
		}{
			low:       item.Main.TempMin,
			high:      item.Main.TempMax,
			condition: condition,
			dt:        item.Dt,
		})
	}

	for _, dayKey := range dayOrder {
		entries := dailyBuckets[dayKey]
		if len(entries) == 0 {
			continue
		}

		low := entries[0].low
		high := entries[0].high
		dayTimestamp := entries[0].dt
		conditionCounts := map[string]int{}

		for _, entry := range entries {
			low = minFloat(low, entry.low)
			high = maxFloat(high, entry.high)
			conditionCounts[entry.condition]++
		}

		result.Daily = append(result.Daily, dailyForecast{
			DayLabel:  formatDayLabel(dayTimestamp, payload.City.Timezone),
			High:      toDisplayTemp(high, weatherScale),
			Low:       toDisplayTemp(low, weatherScale),
			Condition: mostCommonCondition(conditionCounts),
		})
	}

	return result, nil
}

func loadWeatherAPIKey() (string, error) {
	if key := strings.TrimSpace(os.Getenv("OPENWEATHER_API_KEY")); key != "" {
		return key, nil
	}

	envPaths := []string{weatherEnvFile}
	if root, err := termLogonDataDir(); err == nil {
		envPaths = append([]string{filepath.Join(root, weatherEnvFile)}, envPaths...)
	}

	for _, path := range envPaths {
		if key, err := loadKeyFromEnvFile(path); err != nil {
			return "", err
		} else if key != "" {
			return key, nil
		}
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

func mostCommonCondition(counts map[string]int) string {
	if len(counts) == 0 {
		return "Unknown"
	}

	type conditionCount struct {
		condition string
		count     int
	}

	items := make([]conditionCount, 0, len(counts))
	for condition, count := range counts {
		items = append(items, conditionCount{condition: condition, count: count})
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].count == items[j].count {
			return items[i].condition < items[j].condition
		}
		return items[i].count > items[j].count
	})

	return items[0].condition
}

func minFloat(a float64, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func maxFloat(a float64, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
