package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"github.com/robfig/cron/v3"
)

// APIResponse represents the response from the monitoring API
type APIResponse struct {
	ApplicationName string `json:"applicationName"`
	Domain          string `json:"domain"`
	Version         string `json:"version"`
	UpdatedTime     string `json:"updatedTime"`
}

// VersionCache stores cached version information
type VersionCache struct {
	mu       sync.RWMutex
	versions map[string]string // key: applicationName+domain, value: version
}

var (
	versionCache = &VersionCache{
		versions: make(map[string]string),
	}
	monitoringAPIURL = "http://your-api-endpoint/check" // Configure this
	downloadAPIURL   = "http://your-api-endpoint/download"
	secretsPath      = "/mnt/secrets"
)

// CacheKey generates a unique key for caching
func CacheKey(appName, domain string) string {
	return appName + ":" + domain
}

// CheckVersionAndDownload checks for version changes and downloads if needed
func CheckVersionAndDownload() {
	resp, err := http.Get(monitoringAPIURL)
	if err != nil {
		fmt.Printf("Error calling monitoring API: %v\n", err)
		return
	}
	defer resp.Body.Close()

	var apiResp APIResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		fmt.Printf("Error decoding API response: %v\n", err)
		return
	}

	cacheKey := CacheKey(apiResp.ApplicationName, apiResp.Domain)

	versionCache.mu.RLock()
	cachedVersion, exists := versionCache.versions[cacheKey]
	versionCache.mu.RUnlock()

	// Check if version has changed
	if !exists || cachedVersion != apiResp.Version {
		fmt.Printf("Version change detected for %s: %s -> %s\n", cacheKey, cachedVersion, apiResp.Version)

		// Update cache
		versionCache.mu.Lock()
		versionCache.versions[cacheKey] = apiResp.Version
		versionCache.mu.Unlock()

		// Trigger download
		if err := downloadFile(apiResp.ApplicationName, apiResp.Domain, apiResp.Version); err != nil {
			fmt.Printf("Error downloading file: %v\n", err)
		}
	} else {
		fmt.Printf("No version change for %s (current: %s)\n", cacheKey, apiResp.Version)
	}
}

// downloadFile downloads the file from the download API
func downloadFile(appName, domain, version string) error {
	// Create download request with query parameters
	downloadURL := fmt.Sprintf("%s?applicationName=%s&domain=%s&version=%s", downloadAPIURL, appName, domain, version)

	resp, err := http.Get(downloadURL)
	if err != nil {
		return fmt.Errorf("error calling download API: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download API returned status code: %d", resp.StatusCode)
	}

	// Ensure secrets directory exists
	if err := os.MkdirAll(secretsPath, 0755); err != nil {
		return fmt.Errorf("error creating secrets directory: %w", err)
	}

	// Create file path
	fileName := filepath.Join(secretsPath, fmt.Sprintf("%s-%s-%s", appName, domain, version))

	// Create and write file
	file, err := os.Create(fileName)
	if err != nil {
		return fmt.Errorf("error creating file: %w", err)
	}
	defer file.Close()

	if _, err := io.Copy(file, resp.Body); err != nil {
		return fmt.Errorf("error writing file: %w", err)
	}

	fmt.Printf("File downloaded successfully: %s\n", fileName)
	return nil
}

// initScheduler initializes the cron scheduler
func initScheduler() (*cron.Cron, error) {
	c := cron.New()

	// Run CheckVersionAndDownload every 1 minute
	_, err := c.AddFunc("@every 1m", CheckVersionAndDownload)
	if err != nil {
		return nil, fmt.Errorf("error adding cron job: %w", err)
	}

	c.Start()
	fmt.Println("Scheduler started: Running every 1 minute")
	return c, nil
}

// setupHTTPRoutes sets up HTTP routes using net/http
func setupHTTPRoutes() *http.ServeMux {
	mux := http.NewServeMux()

	// Health check endpoint
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"status":"healthy"}`)
	})

	// Manual trigger endpoint
	mux.HandleFunc("/trigger-check", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		go CheckVersionAndDownload()
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"message":"Version check triggered"}`)
	})

	// Get cached versions
	mux.HandleFunc("/cached-versions", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		versionCache.mu.RLock()
		defer versionCache.mu.RUnlock()
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(versionCache.versions); err != nil {
			fmt.Printf("Error encoding response: %v\n", err)
		}
	})

	return mux
}

func main() {
	// Initialize scheduler
	scheduler, err := initScheduler()
	if err != nil {
		fmt.Printf("Failed to initialize scheduler: %v\n", err)
		os.Exit(1)
	}
	defer scheduler.Stop()

	// Setup HTTP routes
	mux := setupHTTPRoutes()

	// Start server on port 3000
	fmt.Println("Starting HTTP server on port 3000")
	if err := http.ListenAndServe(":3000", mux); err != nil {
		fmt.Printf("Error starting server: %v\n", err)
		os.Exit(1)
	}
}
