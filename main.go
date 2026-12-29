package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

var requestLog = map[string]LimitLog{}
var globalConfigs = Config{}

type LimitLog struct {
	Timestamps []string `json:"timestamps"`
}

func main() {
	configs, err := parseYAML("a.yml")
	if err != nil {
		log.Fatal(err)
	}

	for id, cfg := range configs.Configs {
		fmt.Printf("ID: %q | Rate Limit: %d per %s\n",
			id, cfg.ReqPerUnit, cfg.Unit)
	}

	http.HandleFunc("/", h1)
	http.HandleFunc("/endpoint", h2)

	log.Fatal(http.ListenAndServe(":8080", nil))
}

func h1(w http.ResponseWriter, r *http.Request) {
	id, err := parseRequest(r)
	if err != nil {
		log.Fatal("failed to parse request", err)
	}
	ok := validRequest(id)

	if !ok {
		log.Fatal("request not valid")
	}
	io.WriteString(w, "Hello from a HandleFunc #1!\n")
	fmt.Printf("%v\n", requestLog)
}

func h2(w http.ResponseWriter, r *http.Request) {
	io.WriteString(w, "Hello from a HandleFunc #2!\n")
}

type LimitRequest struct {
	ID string `json:"id"`
}

func parseRequest(r *http.Request) (string, error) {
	var s LimitRequest
	b, err := io.ReadAll(r.Body)
	if err != nil {
		return "", err
	}
	if err := json.Unmarshal(b, &s); err != nil {
		return "", fmt.Errorf("unmarshal json: %w", err)
	}
	return s.ID, nil
}

func validRequest(id string) bool {
	timestampList, ok := requestLog[id]
	if !ok {
		now := time.Now().Format(time.RFC850)
		requestLog[id] = LimitLog{Timestamps: []string{now}}
		return true
	}

	// remove all requests that were not within the last minute
	cutoff := time.Now().Add(-time.Minute)
	validTimestamps := make([]string, 0, len(timestampList.Timestamps))

	for _, ts := range timestampList.Timestamps {
		parsedTime, err := time.Parse(time.RFC850, ts)
		if err != nil {
			continue
		}
		if parsedTime.After(cutoff) {
			validTimestamps = append(validTimestamps, ts)
		}
	}

	if len(validTimestamps) >= getRateForID(id) {
		// Save the pruned list back even though request is rejected,
		// so expired timestamps don't accumulate
		requestLog[id] = LimitLog{Timestamps: validTimestamps}
		return false
	}

	// valid request: add current timestamp and save back
	now := time.Now().Format(time.RFC850)
	validTimestamps = append(validTimestamps, now)
	requestLog[id] = LimitLog{Timestamps: validTimestamps}

	return true
}

func getRateForID(id string) int {
	fmt.Println(len(globalConfigs.Configs))
	return globalConfigs.Configs[id].ReqPerUnit
}

type RateLimit struct {
	Unit       string `yaml:"unit"`
	ReqPerUnit int    `yaml:"req_per_unit"`
}

type EndpointConfig struct {
	ID        string    `yaml:"id"`
	RateLimit RateLimit `yaml:"rate_limit"`
}

type Config struct {
	Configs map[string]RateLimit
}

func parseYAML(filePath string) (*Config, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}

	var configs []EndpointConfig
	if err := yaml.Unmarshal(data, &configs); err != nil {
		return nil, fmt.Errorf("unmarshal yaml: %w", err)
	}

	globalConfigs = Config{Configs: map[string]RateLimit{}}
	for _, config := range configs {
		globalConfigs.Configs[config.ID] = RateLimit{ReqPerUnit: config.RateLimit.ReqPerUnit, Unit: config.RateLimit.Unit}
	}

	return &globalConfigs, nil
}
