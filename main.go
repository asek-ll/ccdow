package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"golang.org/x/net/proxy"
)

const (
	gcsBaseURL     = "https://storage.googleapis.com/claude-code-dist-86c565f3-f756-42ad-8dfa-d59b1c096819/claude-code-releases"
	defaultVersion = "latest"
)

type Config struct {
	ProxyURL       string
	Version        string
	OutputPath     string
	ShowVersion    bool
	VerifyChecksum bool
}

type Manifest struct {
	Platforms map[string]PlatformInfo `json:"platforms"`
}

type PlatformInfo struct {
	Checksum string `json:"checksum"`
}

type ProgressReader struct {
	io.Reader
	Total      int64
	Downloaded int64
	OnProgress func(downloaded, total int64)
}

func (pr *ProgressReader) Read(p []byte) (int, error) {
	n, err := pr.Reader.Read(p)
	pr.Downloaded += int64(n)
	if pr.OnProgress != nil {
		pr.OnProgress(pr.Downloaded, pr.Total)
	}
	return n, err
}

func main() {
	config := parseFlags()

	if config.ShowVersion {
		fmt.Println("Claude Code Downloader v2.0.0")
		return
	}

	// Setup HTTP client with proxy support
	client, err := createHTTPClient(config.ProxyURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error creating HTTP client: %v\n", err)
		os.Exit(1)
	}

	// Detect platform
	platform, err := detectPlatform()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error detecting platform: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Detected platform: %s\n", platform)

	// Get version
	version := config.Version
	if version == "latest" || version == "" {
		fmt.Println("Fetching latest version...")
		version, err = fetchLatestVersion(client)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error fetching latest version: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Latest version: %s\n", version)
	}

	// Download and parse manifest
	fmt.Println("Downloading manifest...")
	manifest, err := fetchManifest(client, version)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error fetching manifest: %v\n", err)
		os.Exit(1)
	}

	// Get checksum for platform
	platformInfo, ok := manifest.Platforms[platform]
	if !ok {
		fmt.Fprintf(os.Stderr, "Platform %s not found in manifest\n", platform)
		fmt.Fprintf(os.Stderr, "Available platforms:\n")
		for p := range manifest.Platforms {
			fmt.Fprintf(os.Stderr, "  - %s\n", p)
		}
		os.Exit(1)
	}

	expectedChecksum := platformInfo.Checksum
	if expectedChecksum == "" {
		fmt.Fprintf(os.Stderr, "No checksum found for platform %s\n", platform)
		os.Exit(1)
	}

	// Determine output path
	outputPath := config.OutputPath
	if outputPath == "" {
		downloadDir := filepath.Join(os.Getenv("HOME"), ".claude", "downloads")
		if err := os.MkdirAll(downloadDir, 0755); err != nil {
			fmt.Fprintf(os.Stderr, "Error creating download directory: %v\n", err)
			os.Exit(1)
		}
		outputPath = filepath.Join(downloadDir, fmt.Sprintf("claude-%s-%s", version, platform))
	}

	// Check if file already exists and verify its checksum
	if _, err := os.Stat(outputPath); err == nil {
		fmt.Printf("File already exists: %s\n", outputPath)

		if config.VerifyChecksum {
			fmt.Println("Verifying existing file checksum...")
			if err := verifyChecksum(outputPath, expectedChecksum); err == nil {
				fmt.Println("Checksum verified ✓ - file is up to date, skipping download")
				// Make sure it's executable
				if err := os.Chmod(outputPath, 0755); err != nil {
					fmt.Fprintf(os.Stderr, "Warning: failed to make binary executable: %v\n", err)
				}
				fmt.Printf("\n✓ Claude Code is already up to date: %s\n", outputPath)
				return
			} else {
				fmt.Printf("Checksum mismatch: %v\n", err)
				fmt.Println("Re-downloading file...")
			}
		}
	}

	// Download binary
	downloadURL := fmt.Sprintf("%s/%s/%s/claude", gcsBaseURL, version, platform)
	fmt.Printf("Downloading from: %s\n", downloadURL)
	fmt.Printf("Saving to: %s\n", outputPath)

	if err := downloadFile(client, downloadURL, outputPath); err != nil {
		fmt.Fprintf(os.Stderr, "\nError downloading file: %v\n", err)
		os.Exit(1)
	}

	// Verify checksum after download
	if config.VerifyChecksum {
		fmt.Println("\nVerifying checksum...")
		if err := verifyChecksum(outputPath, expectedChecksum); err != nil {
			fmt.Fprintf(os.Stderr, "Checksum verification failed: %v\n", err)
			os.Remove(outputPath)
			os.Exit(1)
		}
		fmt.Println("Checksum verified ✓")
	}

	// Make the binary executable
	if err := os.Chmod(outputPath, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: failed to make binary executable: %v\n", err)
	}

	fmt.Printf("\n✓ Successfully downloaded Claude Code to: %s\n", outputPath)
}

func parseFlags() Config {
	config := Config{}

	flag.StringVar(&config.ProxyURL, "proxy", "", "SOCKS5 proxy URL (e.g., socks5://localhost:1080)")
	flag.StringVar(&config.Version, "version", defaultVersion, "Claude Code version to download (e.g., 2.1.5 or 'latest')")
	flag.StringVar(&config.OutputPath, "output", "", "Output path for the binary (default: ~/.claude/downloads/claude-VERSION-PLATFORM)")
	flag.BoolVar(&config.ShowVersion, "v", false, "Show downloader version")
	flag.BoolVar(&config.VerifyChecksum, "verify", true, "Verify SHA256 checksum (default: true)")

	flag.Parse()

	// Check for proxy in environment variables if not specified
	if config.ProxyURL == "" {
		for _, envVar := range []string{"ALL_PROXY", "all_proxy", "HTTPS_PROXY", "https_proxy"} {
			if val := os.Getenv(envVar); val != "" {
				config.ProxyURL = val
				fmt.Printf("Using proxy from %s: %s\n", envVar, val)
				break
			}
		}
	}

	return config
}

func detectPlatform() (string, error) {
	goos := runtime.GOOS
	arch := runtime.GOARCH

	// Check for unsupported OS
	if goos == "windows" {
		return "", fmt.Errorf("Windows is not supported")
	}

	// Normalize architecture names
	switch arch {
	case "amd64":
		arch = "x64"
	case "arm64":
		arch = "arm64"
	default:
		return "", fmt.Errorf("unsupported architecture: %s", arch)
	}

	// Handle Linux with musl detection
	if goos == "linux" {
		isMusl, err := detectMusl()
		if err != nil {
			fmt.Printf("Warning: musl detection failed, assuming glibc: %v\n", err)
			isMusl = false
		}

		if isMusl {
			return fmt.Sprintf("linux-%s-musl", arch), nil
		}
		return fmt.Sprintf("linux-%s", arch), nil
	}

	// Handle Darwin (macOS)
	if goos == "darwin" {
		return fmt.Sprintf("darwin-%s", arch), nil
	}

	return "", fmt.Errorf("unsupported OS: %s", goos)
}

func detectMusl() (bool, error) {
	// Check for musl library files
	muslPaths := []string{
		"/lib/libc.musl-x86_64.so.1",
		"/lib/libc.musl-aarch64.so.1",
	}

	for _, path := range muslPaths {
		if _, err := os.Stat(path); err == nil {
			return true, nil
		}
	}

	// Check ldd output for musl
	cmd := exec.Command("ldd", "/bin/ls")
	output, err := cmd.CombinedOutput()
	if err == nil && strings.Contains(string(output), "musl") {
		return true, nil
	}

	return false, nil
}

func fetchLatestVersion(client *http.Client) (string, error) {
	url := fmt.Sprintf("%s/latest", gcsBaseURL)
	resp, err := client.Get(url)
	if err != nil {
		return "", fmt.Errorf("failed to fetch latest version: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("failed to fetch latest version: status %s", resp.Status)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read version: %w", err)
	}

	version := strings.TrimSpace(string(body))
	return version, nil
}

func fetchManifest(client *http.Client, version string) (*Manifest, error) {
	url := fmt.Sprintf("%s/%s/manifest.json", gcsBaseURL, version)
	resp, err := client.Get(url)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch manifest: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("failed to fetch manifest: status %s", resp.Status)
	}

	var manifest Manifest
	if err := json.NewDecoder(resp.Body).Decode(&manifest); err != nil {
		return nil, fmt.Errorf("failed to parse manifest: %w", err)
	}

	return &manifest, nil
}

func verifyChecksum(filepath, expectedChecksum string) error {
	file, err := os.Open(filepath)
	if err != nil {
		return fmt.Errorf("failed to open file: %w", err)
	}
	defer file.Close()

	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return fmt.Errorf("failed to compute checksum: %w", err)
	}

	actualChecksum := hex.EncodeToString(hash.Sum(nil))
	if actualChecksum != expectedChecksum {
		return fmt.Errorf("checksum mismatch: expected %s, got %s", expectedChecksum, actualChecksum)
	}

	return nil
}

func createHTTPClient(proxyURL string) (*http.Client, error) {
	transport := &http.Transport{}

	if proxyURL != "" {
		parsedURL, err := url.Parse(proxyURL)
		if err != nil {
			return nil, fmt.Errorf("invalid proxy URL: %w", err)
		}

		// Handle SOCKS5 proxy
		if parsedURL.Scheme == "socks5" {
			// Create SOCKS5 dialer
			var auth *proxy.Auth
			if parsedURL.User != nil {
				password, _ := parsedURL.User.Password()
				auth = &proxy.Auth{
					User:     parsedURL.User.Username(),
					Password: password,
				}
			}

			dialer, err := proxy.SOCKS5("tcp", parsedURL.Host, auth, proxy.Direct)
			if err != nil {
				return nil, fmt.Errorf("failed to create SOCKS5 proxy: %w", err)
			}

			transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
				return dialer.Dial(network, addr)
			}

			fmt.Printf("Using SOCKS5 proxy: %s\n", parsedURL.Host)
		} else {
			// Handle HTTP/HTTPS proxy
			transport.Proxy = http.ProxyURL(parsedURL)
			fmt.Printf("Using HTTP proxy: %s\n", proxyURL)
		}
	}

	client := &http.Client{
		Transport: transport,
		Timeout:   30 * time.Minute, // Long timeout for large downloads
	}

	return client, nil
}

func downloadFile(client *http.Client, url, filepath string) error {
	// Create the file
	out, err := os.Create(filepath)
	if err != nil {
		return fmt.Errorf("failed to create file: %w", err)
	}
	defer out.Close()

	// Get the data
	resp, err := client.Get(url)
	if err != nil {
		return fmt.Errorf("failed to download: %w", err)
	}
	defer resp.Body.Close()

	// Check server response
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("bad status: %s (URL might not exist for this platform/version)", resp.Status)
	}

	// Get file size
	size := resp.ContentLength

	// Create progress reader
	progressReader := &ProgressReader{
		Reader: resp.Body,
		Total:  size,
		OnProgress: func(downloaded, total int64) {
			if total > 0 {
				percent := float64(downloaded) / float64(total) * 100
				fmt.Printf("\rProgress: %.2f%% (%d/%d bytes)", percent, downloaded, total)
			} else {
				fmt.Printf("\rDownloaded: %d bytes", downloaded)
			}
		},
	}

	// Write the body to file with progress
	_, err = io.Copy(out, progressReader)
	if err != nil {
		return fmt.Errorf("failed to write file: %w", err)
	}

	return nil
}
