package transcript

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Custom error types
type ErrTranscriptsDisabled struct{ VideoID string }

// ErrNoTranscriptFound means the video has captions, but none in the
// requested languages. Manual and Generated list the language codes that
// are available, so the user can pick one.
type ErrNoTranscriptFound struct {
	VideoID   string
	Requested []string
	Manual    []string
	Generated []string
}

func (e ErrTranscriptsDisabled) Error() string {
	return fmt.Sprintf("transcripts are disabled for video: %s", e.VideoID)
}

func (e ErrNoTranscriptFound) Error() string {
	return fmt.Sprintf(
		"no transcript found for video %s in requested languages: %s (available manually created: %s; generated: %s)",
		e.VideoID,
		strings.Join(e.Requested, ", "),
		languageList(e.Manual),
		languageList(e.Generated),
	)
}

// ErrIPBlocked means YouTube is refusing requests from this IP address,
// either with HTTP 429 or by serving a reCAPTCHA page.
type ErrIPBlocked struct{ VideoID string }

func (e ErrIPBlocked) Error() string {
	return fmt.Sprintf("YouTube is blocking requests from your IP address (video %s); wait a while or try another network", e.VideoID)
}

// ErrYouTubeRequestFailed means a request to YouTube returned an HTTP error
// status other than 429.
type ErrYouTubeRequestFailed struct {
	VideoID    string
	StatusCode int
}

func (e ErrYouTubeRequestFailed) Error() string {
	return fmt.Sprintf("request to YouTube failed for video %s: HTTP %d %s", e.VideoID, e.StatusCode, http.StatusText(e.StatusCode))
}

// ErrPoTokenRequired means the caption track can only be downloaded with a
// Proof of Origin token, which this client cannot generate.
type ErrPoTokenRequired struct{ VideoID string }

func (e ErrPoTokenRequired) Error() string {
	return fmt.Sprintf("YouTube requires a PO token to download captions for video %s", e.VideoID)
}

// ErrEmptyTranscript means the caption track downloaded successfully but
// held no caption lines.
type ErrEmptyTranscript struct {
	VideoID      string
	LanguageCode string
}

func (e ErrEmptyTranscript) Error() string {
	return fmt.Sprintf("the %s caption track for video %s is empty", e.LanguageCode, e.VideoID)
}

// checkStatus turns an HTTP error response into ErrIPBlocked (429) or
// ErrYouTubeRequestFailed (any other non-2xx status).
func checkStatus(resp *http.Response, videoID string) error {
	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		return &ErrIPBlocked{VideoID: videoID}
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		return &ErrYouTubeRequestFailed{VideoID: videoID, StatusCode: resp.StatusCode}
	}
	return nil
}

func languageList(codes []string) string {
	if len(codes) == 0 {
		return "none"
	}
	return strings.Join(codes, ", ")
}

// InnerTubeContext represents the YouTube InnerTube API context
type InnerTubeContext struct {
	Client struct {
		ClientName    string `json:"clientName"`
		ClientVersion string `json:"clientVersion"`
	} `json:"client"`
}

// InnerTubeRequest represents the request to YouTube's InnerTube API
type InnerTubeRequest struct {
	Context InnerTubeContext `json:"context"`
	VideoID string           `json:"videoId"`
}

// InnerTubeResponse represents the response from YouTube's InnerTube API
type InnerTubeResponse struct {
	Captions struct {
		PlayerCaptionsTracklistRenderer struct {
			CaptionTracks []CaptionTrack `json:"captionTracks"`
		} `json:"playerCaptionsTracklistRenderer"`
	} `json:"captions"`
	PlayabilityStatus struct {
		Status string `json:"status"`
		Reason string `json:"reason,omitempty"`
	} `json:"playabilityStatus"`
}

// TranscriptResponse represents a single caption entry
type TranscriptResponse struct {
	Text     string  `json:"text"`
	Start    float64 `json:"start"`
	Duration float64 `json:"duration"`
}

// TranscriptFetcher handles fetching transcripts from YouTube
type TranscriptFetcher struct {
	httpClient *http.Client
	// youtubeURL is the scheme and host for the watch page and InnerTube API.
	youtubeURL string
}

func NewTranscriptFetcher() *TranscriptFetcher {
	return &TranscriptFetcher{
		httpClient: &http.Client{
			// Covers the whole exchange including the body, and a long
			// video's caption track can take several seconds to arrive.
			Timeout: 30 * time.Second,
		},
		youtubeURL: "https://www.youtube.com",
	}
}

func extractVideoID(url string) (string, error) {
	patterns := []string{
		`(?:v=|\/)([0-9A-Za-z_-]{11}).*`,
		`(?:youtu\.be\/)([0-9A-Za-z_-]{11})`,
	}

	for _, pattern := range patterns {
		re := regexp.MustCompile(pattern)
		if matches := re.FindStringSubmatch(url); len(matches) > 1 {
			return matches[1], nil
		}
	}

	return "", fmt.Errorf("could not extract video ID from URL: %s", url)
}

// Fetch returns the video's title and its transcript in the first of
// languages (highest priority first) that the video has captions for.
func (f *TranscriptFetcher) Fetch(videoURL string, languages []string) (string, []TranscriptResponse, error) {
	if len(languages) == 0 {
		return "", nil, errors.New("at least one language code is required")
	}

	// 1. Extract video ID
	videoID, err := extractVideoID(videoURL)
	if err != nil {
		return "", nil, fmt.Errorf("invalid video ID: %w", err)
	}

	// 2. Fetch video page to get title and API key
	watchURL := fmt.Sprintf("%s/watch?v=%s", f.youtubeURL, videoID)
	req, err := http.NewRequest("GET", watchURL, nil)
	if err != nil {
		return "", nil, fmt.Errorf("failed to create request: %w", err)
	}

	// Add headers to mimic browser request
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/91.0.4472.124 Safari/537.36")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")

	resp, err := f.httpClient.Do(req)
	if err != nil {
		return "", nil, fmt.Errorf("failed to fetch video page: %w", err)
	}
	defer resp.Body.Close()
	if err := checkStatus(resp, videoID); err != nil {
		return "", nil, err
	}

	// 3. Read and parse HTML
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", nil, fmt.Errorf("failed to read response body: %w", err)
	}

	htmlBody := string(body)

	// Extract title
	title, err := extractTitle(htmlBody)
	if err != nil {
		return "", nil, fmt.Errorf("failed to extract video title: %w", err)
	}

	// Extract InnerTube API key
	apiKey, err := extractInnerTubeAPIKey(htmlBody, videoID)
	if err != nil {
		return "", nil, fmt.Errorf("failed to extract API key: %w", err)
	}

	// 4. Fetch captions using InnerTube API
	innerTubeResp, err := f.fetchInnerTubeData(videoID, apiKey)
	if err != nil {
		return "", nil, fmt.Errorf("failed to fetch InnerTube data: %w", err)
	}

	// Check playability status
	if innerTubeResp.PlayabilityStatus.Status != "OK" {
		return "", nil, fmt.Errorf("video is not playable: %s - %s", innerTubeResp.PlayabilityStatus.Status, innerTubeResp.PlayabilityStatus.Reason)
	}

	// Extract caption tracks
	captionTracks := innerTubeResp.Captions.PlayerCaptionsTracklistRenderer.CaptionTracks
	if len(captionTracks) == 0 {
		return "", nil, &ErrTranscriptsDisabled{VideoID: videoID}
	}

	// 5. Fetch and parse the transcript in the preferred language
	track, err := selectTrack(videoID, captionTracks, languages)
	if err != nil {
		return "", nil, err
	}
	transcript, err := f.fetchCaptionTrack(videoID, track)
	if err != nil {
		return "", nil, err
	}

	return title, transcript, nil
}

func extractTitle(htmlText string) (string, error) {
	parts := strings.Split(htmlText, "<title>")
	if len(parts) < 2 {
		return "", errors.New("could not find <title> tag in html")
	}
	// Find the end of the title
	rawTitle := strings.Split(parts[1], " - YouTube</title>")[0]
	return html.UnescapeString(rawTitle), nil
}

func extractInnerTubeAPIKey(html string, videoID string) (string, error) {
	// Pattern to extract the InnerTube API key from the HTML
	pattern := `"INNERTUBE_API_KEY":\s*"([a-zA-Z0-9_-]+)"`
	re := regexp.MustCompile(pattern)
	matches := re.FindStringSubmatch(html)

	if len(matches) > 1 {
		return matches[1], nil
	}

	// Check if there's a reCAPTCHA (IP blocked)
	if strings.Contains(html, `class="g-recaptcha"`) {
		return "", &ErrIPBlocked{VideoID: videoID}
	}

	return "", fmt.Errorf("could not extract InnerTube API key for video: %s", videoID)
}

func (f *TranscriptFetcher) fetchInnerTubeData(videoID string, apiKey string) (*InnerTubeResponse, error) {
	// Create InnerTube API request
	innerTubeReq := InnerTubeRequest{
		Context: InnerTubeContext{
			Client: struct {
				ClientName    string `json:"clientName"`
				ClientVersion string `json:"clientVersion"`
			}{
				ClientName:    "ANDROID",
				ClientVersion: "20.10.38",
			},
		},
		VideoID: videoID,
	}

	jsonData, err := json.Marshal(innerTubeReq)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal InnerTube request: %w", err)
	}

	// Make POST request to InnerTube API
	url := fmt.Sprintf("%s/youtubei/v1/player?key=%s", f.youtubeURL, apiKey)
	req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("failed to create InnerTube request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept-Language", "en-US")

	resp, err := f.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch InnerTube data: %w", err)
	}
	defer resp.Body.Close()

	if err := checkStatus(resp, videoID); err != nil {
		return nil, err
	}

	// Parse response
	var innerTubeResp InnerTubeResponse
	if err := json.NewDecoder(resp.Body).Decode(&innerTubeResp); err != nil {
		return nil, fmt.Errorf("failed to parse InnerTube response: %w", err)
	}

	return &innerTubeResp, nil
}

// fetchCaptionTrack downloads and parses one caption track. A track with no
// caption lines is an error, because YouTube answers some refused requests
// with an empty 200 response.
func (f *TranscriptFetcher) fetchCaptionTrack(videoID string, track CaptionTrack) ([]TranscriptResponse, error) {
	// Remove &fmt=srv3 from the URL as the Python library does
	url := strings.Replace(track.BaseURL, "&fmt=srv3", "", 1)
	// Tracks marked exp=xpe need a PO token and come back empty without one.
	if strings.Contains(url, "&exp=xpe") {
		return nil, &ErrPoTokenRequired{VideoID: videoID}
	}

	resp, err := f.httpClient.Get(url)
	if err != nil {
		return nil, fmt.Errorf("failed to download caption track: %w", err)
	}
	defer resp.Body.Close()
	if err := checkStatus(resp, videoID); err != nil {
		return nil, err
	}

	transcript, err := parseCaptionXML(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to parse caption track: %w", err)
	}
	if len(transcript) == 0 {
		return nil, &ErrEmptyTranscript{VideoID: videoID, LanguageCode: track.LanguageCode}
	}
	return transcript, nil
}

func parseCaptionXML(body io.Reader) ([]TranscriptResponse, error) {
	// Parse XML response
	decoder := xml.NewDecoder(body)
	var transcript []TranscriptResponse

	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}

		switch se := token.(type) {
		case xml.StartElement:
			if se.Name.Local == "text" {
				var entry TranscriptResponse
				// Get start and duration attributes
				for _, attr := range se.Attr {
					switch attr.Name.Local {
					case "start":
						entry.Start, _ = strconv.ParseFloat(attr.Value, 64)
					case "dur":
						entry.Duration, _ = strconv.ParseFloat(attr.Value, 64)
					}
				}
				// Get text content
				if textToken, err := decoder.Token(); err == nil {
					if text, ok := textToken.(xml.CharData); ok {
						entry.Text = html.UnescapeString(string(text))
					}
				}
				transcript = append(transcript, entry)
			}
		}
	}

	return transcript, nil
}
