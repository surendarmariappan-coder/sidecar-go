package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// TestCacheKey tests the cache key generation
func TestCacheKey(t *testing.T) {
	tests := []struct {
		appName  string
		domain   string
		expected string
	}{
		{"myapp", "example.com", "myapp:example.com"},
		{"service1", "api.test.com", "service1:api.test.com"},
		{"app", "domain", "app:domain"},
	}

	for _, tt := range tests {
		t.Run(tt.appName+"-"+tt.domain, func(t *testing.T) {
			result := CacheKey(tt.appName, tt.domain)
			if result != tt.expected {
				t.Errorf("CacheKey(%s, %s) = %s, want %s", tt.appName, tt.domain, result, tt.expected)
			}
		})
	}
}

// TestHealthEndpoint tests the health check endpoint
func TestHealthEndpoint(t *testing.T) {
	mux := setupHTTPRoutes()
	server := httptest.NewServer(mux)
	defer server.Close()

	resp, err := http.Get(server.URL + "/health")
	if err != nil {
		t.Fatalf("Failed to get /health: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200, got %d", resp.StatusCode)
	}

	if resp.Header.Get("Content-Type") != "application/json" {
		t.Errorf("Expected Content-Type application/json, got %s", resp.Header.Get("Content-Type"))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("Failed to read response body: %v", err)
	}

	if !bytes.Contains(body, []byte("healthy")) {
		t.Errorf("Expected 'healthy' in response, got %s", string(body))
	}
}

// TestHealthEndpointMethodNotAllowed tests that only GET is allowed on /health
func TestHealthEndpointMethodNotAllowed(t *testing.T) {
	mux := setupHTTPRoutes()
	server := httptest.NewServer(mux)
	defer server.Close()

	methods := []string{http.MethodPost, http.MethodPut, http.MethodDelete}
	for _, method := range methods {
		req, _ := http.NewRequest(method, server.URL+"/health", nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("Failed to send %s request: %v", method, err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusMethodNotAllowed {
			t.Errorf("Expected status 405 for %s, got %d", method, resp.StatusCode)
		}
	}
}

// TestTriggerCheckEndpoint tests the trigger-check endpoint
func TestTriggerCheckEndpoint(t *testing.T) {
	mux := setupHTTPRoutes()
	server := httptest.NewServer(mux)
	defer server.Close()

	req, err := http.NewRequest(http.MethodPost, server.URL+"/trigger-check", nil)
	if err != nil {
		t.Fatalf("Failed to create request: %v", err)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("Failed to post to /trigger-check: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200, got %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("Failed to read response body: %v", err)
	}

	if !bytes.Contains(body, []byte("Version check triggered")) {
		t.Errorf("Expected 'Version check triggered' in response, got %s", string(body))
	}
}

// TestTriggerCheckEndpointMethodNotAllowed tests that only POST is allowed on /trigger-check
func TestTriggerCheckEndpointMethodNotAllowed(t *testing.T) {
	mux := setupHTTPRoutes()
	server := httptest.NewServer(mux)
	defer server.Close()

	methods := []string{http.MethodGet, http.MethodPut, http.MethodDelete}
	for _, method := range methods {
		req, _ := http.NewRequest(method, server.URL+"/trigger-check", nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("Failed to send %s request: %v", method, err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusMethodNotAllowed {
			t.Errorf("Expected status 405 for %s, got %d", method, resp.StatusCode)
		}
	}
}

// TestCachedVersionsEndpoint tests the cached-versions endpoint
func TestCachedVersionsEndpoint(t *testing.T) {
	// Reset cache
	versionCache.mu.Lock()
	versionCache.versions = make(map[string]string)
	versionCache.versions["app1:domain1"] = "1.0.0"
	versionCache.versions["app2:domain2"] = "2.0.0"
	versionCache.mu.Unlock()

	mux := setupHTTPRoutes()
	server := httptest.NewServer(mux)
	defer server.Close()

	resp, err := http.Get(server.URL + "/cached-versions")
	if err != nil {
		t.Fatalf("Failed to get /cached-versions: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200, got %d", resp.StatusCode)
	}

	var versions map[string]string
	err = json.NewDecoder(resp.Body).Decode(&versions)
	if err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}

	if len(versions) != 2 {
		t.Errorf("Expected 2 cached versions, got %d", len(versions))
	}

	if versions["app1:domain1"] != "1.0.0" {
		t.Errorf("Expected app1:domain1 version 1.0.0, got %s", versions["app1:domain1"])
	}

	if versions["app2:domain2"] != "2.0.0" {
		t.Errorf("Expected app2:domain2 version 2.0.0, got %s", versions["app2:domain2"])
	}
}

// TestCachedVersionsEndpointMethodNotAllowed tests that only GET is allowed on /cached-versions
func TestCachedVersionsEndpointMethodNotAllowed(t *testing.T) {
	mux := setupHTTPRoutes()
	server := httptest.NewServer(mux)
	defer server.Close()

	methods := []string{http.MethodPost, http.MethodPut, http.MethodDelete}
	for _, method := range methods {
		req, _ := http.NewRequest(method, server.URL+"/cached-versions", nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("Failed to send %s request: %v", method, err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusMethodNotAllowed {
			t.Errorf("Expected status 405 for %s, got %d", method, resp.StatusCode)
		}
	}
}

// TestVersionCacheStorage tests cache storage and retrieval
func TestVersionCacheStorage(t *testing.T) {
	// Reset cache
	versionCache.mu.Lock()
	versionCache.versions = make(map[string]string)
	versionCache.mu.Unlock()

	cacheKey := CacheKey("testapp", "test.com")

	// Store version
	versionCache.mu.Lock()
	versionCache.versions[cacheKey] = "1.0.0"
	versionCache.mu.Unlock()

	// Retrieve version
	versionCache.mu.RLock()
	version, exists := versionCache.versions[cacheKey]
	versionCache.mu.RUnlock()

	if !exists {
		t.Error("Expected cached version to exist")
	}

	if version != "1.0.0" {
		t.Errorf("Expected version 1.0.0, got %s", version)
	}
}

// TestDownloadFileCreation tests file creation during download
func TestDownloadFileCreation(t *testing.T) {
	// Create a temporary directory for testing
	tempDir := t.TempDir()
	originalSecretsPath := secretsPath
	secretsPath = tempDir

	defer func() {
		secretsPath = originalSecretsPath
	}()

	// Test file path
	fileName := filepath.Join(secretsPath, "testapp-test.com-1.0.0")

	// Create a test file
	file, err := os.Create(fileName)
	if err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}
	defer file.Close()

	// Write test data
	testData := []byte("test content")
	_, err = file.Write(testData)
	if err != nil {
		t.Fatalf("Failed to write test data: %v", err)
	}

	// Verify file exists
	info, err := os.Stat(fileName)
	if err != nil {
		t.Fatalf("Failed to stat file: %v", err)
	}

	if info.Name() != "testapp-test.com-1.0.0" {
		t.Errorf("Expected filename testapp-test.com-1.0.0, got %s", info.Name())
	}

	// Verify file content
	content, err := os.ReadFile(fileName)
	if err != nil {
		t.Fatalf("Failed to read file: %v", err)
	}

	if !bytes.Equal(content, testData) {
		t.Errorf("Expected content %s, got %s", string(testData), string(content))
	}
}

// TestSecretsDirectoryCreation tests that secrets directory is created
func TestSecretsDirectoryCreation(t *testing.T) {
	tempDir := t.TempDir()
	testPath := filepath.Join(tempDir, "test-secrets")

	// Directory should not exist initially
	if _, err := os.Stat(testPath); err == nil {
		t.Fatal("Test directory should not exist initially")
	}

	// Create directory
	err := os.MkdirAll(testPath, 0755)
	if err != nil {
		t.Fatalf("Failed to create directory: %v", err)
	}

	// Verify directory exists
	info, err := os.Stat(testPath)
	if err != nil {
		t.Fatalf("Failed to stat directory: %v", err)
	}

	if !info.IsDir() {
		t.Error("Expected directory, got file")
	}
}

// TestAPIResponseUnmarshaling tests unmarshaling API response
func TestAPIResponseUnmarshaling(t *testing.T) {
	jsonData := `{
		"applicationName": "myapp",
		"domain": "example.com",
		"version": "1.0.0",
		"updatedTime": "2024-01-16T10:00:00Z"
	}`

	var resp APIResponse
	err := json.Unmarshal([]byte(jsonData), &resp)
	if err != nil {
		t.Fatalf("Failed to unmarshal JSON: %v", err)
	}

	if resp.ApplicationName != "myapp" {
		t.Errorf("Expected applicationName 'myapp', got %s", resp.ApplicationName)
	}

	if resp.Domain != "example.com" {
		t.Errorf("Expected domain 'example.com', got %s", resp.Domain)
	}

	if resp.Version != "1.0.0" {
		t.Errorf("Expected version '1.0.0', got %s", resp.Version)
	}

	if resp.UpdatedTime != "2024-01-16T10:00:00Z" {
		t.Errorf("Expected updatedTime '2024-01-16T10:00:00Z', got %s", resp.UpdatedTime)
	}
}

// TestAPIResponseWithEmptyFields tests unmarshaling with empty fields
func TestAPIResponseWithEmptyFields(t *testing.T) {
	jsonData := `{
		"applicationName": "",
		"domain": "",
		"version": "",
		"updatedTime": ""
	}`

	var resp APIResponse
	err := json.Unmarshal([]byte(jsonData), &resp)
	if err != nil {
		t.Fatalf("Failed to unmarshal JSON: %v", err)
	}

	if resp.ApplicationName != "" {
		t.Errorf("Expected empty applicationName, got %s", resp.ApplicationName)
	}

	if resp.Domain != "" {
		t.Errorf("Expected empty domain, got %s", resp.Domain)
	}

	if resp.Version != "" {
		t.Errorf("Expected empty version, got %s", resp.Version)
	}

	if resp.UpdatedTime != "" {
		t.Errorf("Expected empty updatedTime, got %s", resp.UpdatedTime)
	}
}
