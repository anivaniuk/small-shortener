package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

type Config struct {
	BaseURL     string
	Duration    time.Duration
	Concurrency int
}

type Stats struct {
	TotalRequests  int64
	SuccessCount   int64
	ErrorCount     int64
	Latencies      []time.Duration
	Errors         []string
	mu             sync.Mutex
}

func (s *Stats) Record(latency time.Duration, success bool, errMsg string) {
	s.mu.Lock()
	s.Latencies = append(s.Latencies, latency)
	if errMsg != "" && len(s.Errors) < 100 { // Keep first 100 errors
		s.Errors = append(s.Errors, errMsg)
	}
	s.mu.Unlock()

	atomic.AddInt64(&s.TotalRequests, 1)
	if success {
		atomic.AddInt64(&s.SuccessCount, 1)
	} else {
		atomic.AddInt64(&s.ErrorCount, 1)
	}
}

func (s *Stats) Report(name string, duration time.Duration) {
	s.mu.Lock()
	latencies := make([]time.Duration, len(s.Latencies))
	copy(latencies, s.Latencies)
	errors := make([]string, len(s.Errors))
	copy(errors, s.Errors)
	s.mu.Unlock()

	if len(latencies) == 0 {
		fmt.Printf("\n%s: No requests completed\n", name)
		return
	}

	sort.Slice(latencies, func(i, j int) bool {
		return latencies[i] < latencies[j]
	})

	var total time.Duration
	for _, l := range latencies {
		total += l
	}

	rps := float64(s.TotalRequests) / duration.Seconds()

	fmt.Printf("\n=== %s ===\n", name)
	fmt.Printf("Total Requests:  %d\n", s.TotalRequests)
	fmt.Printf("Successful:      %d\n", s.SuccessCount)
	fmt.Printf("Failed:          %d\n", s.ErrorCount)
	fmt.Printf("RPS:             %.2f req/s\n", rps)
	fmt.Printf("\nLatency:\n")
	fmt.Printf("  Min:    %v\n", latencies[0])
	fmt.Printf("  Max:    %v\n", latencies[len(latencies)-1])
	fmt.Printf("  Avg:    %v\n", total/time.Duration(len(latencies)))
	fmt.Printf("  p50:    %v\n", percentile(latencies, 50))
	fmt.Printf("  p90:    %v\n", percentile(latencies, 90))
	fmt.Printf("  p99:    %v\n", percentile(latencies, 99))

	if len(errors) > 0 {
		fmt.Printf("\nErrors (showing up to %d):\n", len(errors))
		// Deduplicate errors for cleaner output
		errorCounts := make(map[string]int)
		for _, e := range errors {
			errorCounts[e]++
		}
		for err, count := range errorCounts {
			fmt.Printf("  [%dx] %s\n", count, err)
		}
	}
}

func percentile(sorted []time.Duration, p int) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	idx := (len(sorted) - 1) * p / 100
	return sorted[idx]
}

func main() {
	baseURL := flag.String("url", "http://localhost:3000", "Base URL of the service")
	duration := flag.Duration("duration", 10*time.Second, "Test duration")
	concurrency := flag.Int("concurrency", 50, "Number of concurrent workers")
	flag.Parse()

	cfg := Config{
		BaseURL:     *baseURL,
		Duration:    *duration,
		Concurrency: *concurrency,
	}

	fmt.Printf("Load Test Configuration:\n")
	fmt.Printf("  URL:         %s\n", cfg.BaseURL)
	fmt.Printf("  Duration:    %v\n", cfg.Duration)
	fmt.Printf("  Concurrency: %d\n", cfg.Concurrency)

	// Create HTTP client with connection pooling
	client := &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			MaxIdleConns:        cfg.Concurrency * 2,
			MaxIdleConnsPerHost: cfg.Concurrency * 2,
			IdleConnTimeout:     90 * time.Second,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse // Don't follow redirects
		},
	}

	// Test 1: URL Creation (POST /shorten)
	fmt.Println("\n--- Testing URL Creation (POST /shorten) ---")
	createStats := runCreateTest(client, cfg)
	createStats.Report("URL Creation", cfg.Duration)

	// Collect some codes for redirect testing
	codes := collectCodes(client, cfg.BaseURL, 1000)
	if len(codes) == 0 {
		fmt.Println("No codes available for redirect test")
		os.Exit(1)
	}
	fmt.Printf("\nCollected %d codes for redirect testing\n", len(codes))

	// Test 2: Redirect (GET /:code)
	fmt.Println("\n--- Testing Redirect (GET /:code) ---")
	redirectStats := runRedirectTest(client, cfg, codes)
	redirectStats.Report("Redirect", cfg.Duration)
}

func runCreateTest(client *http.Client, cfg Config) *Stats {
	stats := &Stats{}
	var wg sync.WaitGroup
	stop := make(chan struct{})

	// Start workers
	for i := 0; i < cfg.Concurrency; i++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			counter := 0
			for {
				select {
				case <-stop:
					return
				default:
					counter++
					url := fmt.Sprintf("https://example.com/test/%d/%d", workerID, counter)
					start := time.Now()
					success, errMsg := createShortURL(client, cfg.BaseURL, url)
					stats.Record(time.Since(start), success, errMsg)
				}
			}
		}(i)
	}

	// Run for duration
	time.Sleep(cfg.Duration)
	close(stop)
	wg.Wait()

	return stats
}

func runRedirectTest(client *http.Client, cfg Config, codes []string) *Stats {
	stats := &Stats{}
	var wg sync.WaitGroup
	stop := make(chan struct{})

	// Start workers
	for i := 0; i < cfg.Concurrency; i++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			counter := 0
			for {
				select {
				case <-stop:
					return
				default:
					code := codes[counter%len(codes)]
					counter++
					start := time.Now()
					success, errMsg := getRedirect(client, cfg.BaseURL, code)
					stats.Record(time.Since(start), success, errMsg)
				}
			}
		}(i)
	}

	// Run for duration
	time.Sleep(cfg.Duration)
	close(stop)
	wg.Wait()

	return stats
}

func createShortURL(client *http.Client, baseURL, originalURL string) (bool, string) {
	body, _ := json.Marshal(map[string]string{"url": originalURL})
	resp, err := client.Post(baseURL+"/shorten", "application/json", bytes.NewReader(body))
	if err != nil {
		return false, fmt.Sprintf("POST /shorten: %v", err)
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusCreated {
		return false, fmt.Sprintf("POST /shorten: status %d, body: %s", resp.StatusCode, string(respBody))
	}
	return true, ""
}

func getRedirect(client *http.Client, baseURL, code string) (bool, string) {
	resp, err := client.Get(baseURL + "/" + code)
	if err != nil {
		return false, fmt.Sprintf("GET /%s: %v", code, err)
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusMovedPermanently {
		return false, fmt.Sprintf("GET /%s: status %d, body: %s", code, resp.StatusCode, string(respBody))
	}
	return true, ""
}

func collectCodes(client *http.Client, baseURL string, count int) []string {
	codes := make([]string, 0, count)
	for i := 0; i < count; i++ {
		body, _ := json.Marshal(map[string]string{"url": fmt.Sprintf("https://example.com/collect/%d", i)})
		resp, err := client.Post(baseURL+"/shorten", "application/json", bytes.NewReader(body))
		if err != nil {
			continue
		}
		var result struct {
			Code string `json:"code"`
		}
		json.NewDecoder(resp.Body).Decode(&result)
		resp.Body.Close()
		if result.Code != "" {
			codes = append(codes, result.Code)
		}
	}
	return codes
}
