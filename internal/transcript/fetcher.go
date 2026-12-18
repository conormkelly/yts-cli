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
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ErrResponseTooLarge means YouTube sent more than maxResponseBytes.
var ErrResponseTooLarge = errors.New("response from YouTube is too large")

// maxResponseBytes is far above a real watch page (a few MB) or caption track.
// A variable so tests can lower it.
var maxResponseBytes int64 = 32 << 20

// readBody reads resp.Body up to maxResponseBytes, failing rather than
// truncating when there is more.
func readBody(resp *http.Response) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > maxResponseBytes {
		return nil, fmt.Errorf("%w (over %d bytes)", ErrResponseTooLarge, maxResponseBytes)
	}
	return body, nil
}

// stripControl removes control characters other than tab and newline.
// Titles and captions are written by uploaders and printed to a terminal,
// where ESC, BEL, CR and C1 codes could rewrite the screen, set the window
// title or, through OSC 52, the clipboard.
func stripControl(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if r < 0x20 || (r >= 0x7f && r <= 0x9f) {
			return -1
		}
		return r
	}, s)
}

// checkSameOrigin refuses a URL from YouTube's JSON unless it has the same
// scheme and host as the watch page, so a tampered or unexpected response
// cannot send requests elsewhere.
func (f *TranscriptFetcher) checkSameOrigin(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("invalid caption track URL: %w", err)
	}
	base, err := url.Parse(f.youtubeURL)
	if err != nil {
		return fmt.Errorf("invalid YouTube base URL: %w", err)
	}
	if u.Scheme != base.Scheme || u.Host != base.Host {
		return fmt.Errorf("refusing caption track on %s://%s: expected %s://%s", u.Scheme, u.Host, base.Scheme, base.Host)
	}
	return nil
}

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

// ErrConsentCookieFailed means YouTube served its cookie consent page and
// accepting it did not work: the page had no consent value, or it came back
// again after the consent cookie was set.
type ErrConsentCookieFailed struct{ VideoID string }

func (e ErrConsentCookieFailed) Error() string {
	return fmt.Sprintf("failed to accept YouTube's cookie consent page for video %s", e.VideoID)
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
	VideoDetails struct {
		// InnerTube sends the length as a JSON string, e.g. "613".
		LengthSeconds int64 `json:"lengthSeconds,string"`
	} `json:"videoDetails"`
}

// Video is a fetched video and its transcript in the chosen language.
type Video struct {
	ID     string
	Title  string
	Length time.Duration
	Lines  []TranscriptResponse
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

func NewTranscriptFetcher() (*TranscriptFetcher, error) {
	return newFetcher(&http.Client{
		// Covers the whole exchange including the body, and a long
		// video's caption track can take several seconds to arrive.
		Timeout: 30 * time.Second,
	}, "https://www.youtube.com")
}

// newFetcher gives client a cookie jar, so a consent cookie set while
// fetching the watch page is sent on every later request to YouTube.
func newFetcher(client *http.Client, youtubeURL string) (*TranscriptFetcher, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create cookie jar: %w", err)
	}
	client.Jar = jar
	return &TranscriptFetcher{httpClient: client, youtubeURL: youtubeURL}, nil
}

var videoIDPattern = regexp.MustCompile(`^[0-9A-Za-z_-]{11}$`)

// youtubeHosts are the hosts whose watch?v= and /shorts/, /live/ and /embed/
// URLs name a video. youtu.be is handled separately.
var youtubeHosts = map[string]bool{
	"youtube.com": true, "www.youtube.com": true, "m.youtube.com": true, "music.youtube.com": true,
}

// extractVideoID accepts only YouTube video URLs, so a typo or an unrelated
// link fails here instead of fetching some other video.
func extractVideoID(videoURL string) (string, error) {
	raw := videoURL
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("could not parse URL %q: %w", videoURL, err)
	}

	var id string
	host := strings.ToLower(u.Hostname())
	segments := strings.Split(strings.Trim(u.Path, "/"), "/")
	switch {
	case host == "youtu.be":
		id = segments[0]
	case youtubeHosts[host] && u.Path == "/watch":
		id = u.Query().Get("v")
	case youtubeHosts[host] && len(segments) == 2 &&
		(segments[0] == "shorts" || segments[0] == "live" || segments[0] == "embed"):
		id = segments[1]
	}
	if !videoIDPattern.MatchString(id) {
		return "", fmt.Errorf("not a YouTube video URL: %s", videoURL)
	}
	return id, nil
}

// Fetch returns the video with its transcript in the first of languages
// (highest priority first) that the video has captions for.
func (f *TranscriptFetcher) Fetch(videoURL string, languages []string) (*Video, error) {
	if len(languages) == 0 {
		return nil, ErrNoLanguages
	}

	// 1. Extract video ID
	videoID, err := extractVideoID(videoURL)
	if err != nil {
		return nil, fmt.Errorf("invalid video ID: %w", err)
	}

	// 2. Fetch video page to get title and API key
	htmlBody, err := f.fetchVideoHTML(videoID)
	if err != nil {
		return nil, err
	}

	// 3. Parse HTML

	// Extract title
	title, err := extractTitle(htmlBody)
	if err != nil {
		return nil, fmt.Errorf("failed to extract video title: %w", err)
	}

	// Extract InnerTube API key
	apiKey, err := extractInnerTubeAPIKey(htmlBody, videoID)
	if err != nil {
		return nil, fmt.Errorf("failed to extract API key: %w", err)
	}

	// 4. Fetch captions using InnerTube API
	innerTubeResp, err := f.fetchInnerTubeData(videoID, apiKey)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch InnerTube data: %w", err)
	}

	// Check playability status
	if innerTubeResp.PlayabilityStatus.Status != "OK" {
		return nil, fmt.Errorf("video is not playable: %s - %s", innerTubeResp.PlayabilityStatus.Status, innerTubeResp.PlayabilityStatus.Reason)
	}

	// Extract caption tracks
	captionTracks := innerTubeResp.Captions.PlayerCaptionsTracklistRenderer.CaptionTracks
	if len(captionTracks) == 0 {
		return nil, &ErrTranscriptsDisabled{VideoID: videoID}
	}

	// 5. Fetch and parse the transcript in the preferred language
	track, err := selectTrack(videoID, captionTracks, languages)
	if err != nil {
		return nil, err
	}
	transcript, err := f.fetchCaptionTrack(videoID, track)
	if err != nil {
		return nil, err
	}

	length := time.Duration(innerTubeResp.VideoDetails.LengthSeconds) * time.Second
	if length == 0 {
		last := transcript[len(transcript)-1]
		length = time.Duration((last.Start + last.Duration) * float64(time.Second))
	}

	return &Video{ID: videoID, Title: title, Length: length, Lines: transcript}, nil
}

// consentFormAction marks YouTube's cookie consent page, served in place of
// the watch page to visitors from some regions (the EU among them).
const consentFormAction = `action="https://consent.youtube.com/s"`

var consentValuePattern = regexp.MustCompile(`name="v" value="(.*?)"`)

// fetchVideoHTML returns the watch page HTML. If YouTube serves its cookie
// consent page instead, it accepts consent the way youtube-transcript-api
// does, by setting CONSENT=YES+<v> from the form's hidden v field, and asks
// for the watch page once more.
func (f *TranscriptFetcher) fetchVideoHTML(videoID string) (string, error) {
	page, err := f.fetchWatchPage(videoID)
	if err != nil || !strings.Contains(page, consentFormAction) {
		return page, err
	}

	if err := f.acceptConsent(page, videoID); err != nil {
		return "", err
	}
	page, err = f.fetchWatchPage(videoID)
	if err != nil {
		return "", err
	}
	if strings.Contains(page, consentFormAction) {
		return "", &ErrConsentCookieFailed{VideoID: videoID}
	}
	return page, nil
}

func (f *TranscriptFetcher) acceptConsent(consentPage, videoID string) error {
	match := consentValuePattern.FindStringSubmatch(consentPage)
	if match == nil {
		return &ErrConsentCookieFailed{VideoID: videoID}
	}
	youtubeURL, err := url.Parse(f.youtubeURL)
	if err != nil {
		return fmt.Errorf("invalid YouTube URL %q: %w", f.youtubeURL, err)
	}
	// A host-only cookie is enough: the watch page, InnerTube API and caption
	// tracks are all served from the same host.
	f.httpClient.Jar.SetCookies(youtubeURL, []*http.Cookie{{
		Name:  "CONSENT",
		Value: "YES+" + match[1],
		Path:  "/",
	}})
	return nil
}

func (f *TranscriptFetcher) fetchWatchPage(videoID string) (string, error) {
	watchURL := fmt.Sprintf("%s/watch?v=%s", f.youtubeURL, videoID)
	req, err := http.NewRequest("GET", watchURL, nil)
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}

	// Add headers to mimic browser request
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/159.0.0.0 Safari/537.36")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")

	resp, err := f.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to fetch video page: %w", err)
	}
	defer resp.Body.Close()
	if err := checkStatus(resp, videoID); err != nil {
		return "", err
	}

	body, err := readBody(resp)
	if err != nil {
		return "", fmt.Errorf("failed to read video page: %w", err)
	}
	return string(body), nil
}

// maxTitleRunes bounds a title that has no closing tag, which would
// otherwise run to the end of the page.
const maxTitleRunes = 500

func extractTitle(htmlText string) (string, error) {
	_, rest, found := strings.Cut(htmlText, "<title>")
	if !found {
		return "", errors.New("could not find <title> tag in html")
	}
	rawTitle, _, _ := strings.Cut(rest, "</title>")
	rawTitle = strings.TrimSuffix(rawTitle, " - YouTube")
	if r := []rune(rawTitle); len(r) > maxTitleRunes {
		rawTitle = string(r[:maxTitleRunes])
	}
	return stripControl(html.UnescapeString(rawTitle)), nil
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
	playerURL := fmt.Sprintf("%s/youtubei/v1/player?key=%s", f.youtubeURL, apiKey)
	req, err := http.NewRequest("POST", playerURL, bytes.NewBuffer(jsonData))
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
	body, err := readBody(resp)
	if err != nil {
		return nil, fmt.Errorf("failed to read InnerTube response: %w", err)
	}
	if err := json.Unmarshal(body, &innerTubeResp); err != nil {
		return nil, fmt.Errorf("failed to parse InnerTube response: %w", err)
	}

	return &innerTubeResp, nil
}

// needsPoToken reports whether a caption track's exp parameter marks it as
// needing a PO token; such tracks come back empty without one. yt-dlp
// checks the same two experiment values.
func needsPoToken(captionURL string) bool {
	u, err := url.Parse(captionURL)
	if err != nil {
		return false
	}
	for _, exp := range u.Query()["exp"] {
		if exp == "xpe" || exp == "xpv" {
			return true
		}
	}
	return false
}

// fetchCaptionTrack downloads and parses one caption track. A track with no
// caption lines is an error, because YouTube answers some refused requests
// with an empty 200 response.
func (f *TranscriptFetcher) fetchCaptionTrack(videoID string, track CaptionTrack) ([]TranscriptResponse, error) {
	// Remove &fmt=srv3 from the URL as the Python library does
	captionURL := strings.Replace(track.BaseURL, "&fmt=srv3", "", 1)
	if needsPoToken(captionURL) {
		return nil, &ErrPoTokenRequired{VideoID: videoID}
	}

	if err := f.checkSameOrigin(captionURL); err != nil {
		return nil, err
	}

	resp, err := f.httpClient.Get(captionURL)
	if err != nil {
		return nil, fmt.Errorf("failed to download caption track: %w", err)
	}
	defer resp.Body.Close()
	if err := checkStatus(resp, videoID); err != nil {
		return nil, err
	}

	body, err := readBody(resp)
	if err != nil {
		return nil, fmt.Errorf("failed to download caption track: %w", err)
	}
	transcript, err := parseCaptionXML(bytes.NewReader(body))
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
						entry.Text = stripControl(html.UnescapeString(string(text)))
					}
				}
				transcript = append(transcript, entry)
			}
		}
	}

	return transcript, nil
}
