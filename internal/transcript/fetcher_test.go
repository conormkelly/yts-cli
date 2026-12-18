package transcript

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const testVideoID = "Dpx-Us_J-EI"

const captionXML = `<?xml version="1.0" encoding="utf-8" ?><transcript>` +
	`<text start="0.5" dur="1.2">hello &amp;amp; welcome</text>` +
	`<text start="1.7" dur="2">second line</text></transcript>`

// fakeYouTube serves the three requests Fetch makes. Each status field
// overrides the response code for its endpoint; zero means 200.
type fakeYouTube struct {
	watchStatus, playerStatus, captionStatus int
	captionBody                              string
	captionQuery                             string // extra query appended to each caption baseUrl
	captionHits                              atomic.Int32
	lengthSeconds                            string // videoDetails.lengthSeconds; empty omits videoDetails
	captionOrigin                            string // overrides the scheme and host of each caption baseUrl
	watchBody                                string // overrides the watch page body

	// consentPages is how many watch-page requests get the cookie consent
	// page before the real page; -1 means every request does.
	consentPages int
	// consentPage overrides the consent page body.
	consentPage string
	watchHits   atomic.Int32

	mu      sync.Mutex
	cookies []string // Cookie header of every request, in order
}

const consentValue = "cb.20210328-17-p0.de+FX+119"

const consentPageHTML = `<html><title>Before you continue to YouTube</title>` +
	`<form action="https://consent.youtube.com/s" method="POST">` +
	`<input type="hidden" name="gl" value="DE">` +
	`<input type="hidden" name="v" value="` + consentValue + `">` +
	`<button>Accept all</button></form></html>`

func (f *fakeYouTube) start(t *testing.T) *TranscriptFetcher {
	t.Helper()
	if f.captionBody == "" {
		f.captionBody = captionXML
	}
	mux := http.NewServeMux()
	var srv *httptest.Server

	mux.HandleFunc("/watch", func(w http.ResponseWriter, r *http.Request) {
		hit := int(f.watchHits.Add(1))
		if f.consentPages < 0 || hit <= f.consentPages {
			page := f.consentPage
			if page == "" {
				page = consentPageHTML
			}
			w.Write([]byte(page))
			return
		}
		if f.watchStatus != 0 {
			w.WriteHeader(f.watchStatus)
			return
		}
		body := f.watchBody
		if body == "" {
			body = `<html><title>Test Video - YouTube</title><script>"INNERTUBE_API_KEY": "test-key"</script></html>`
		}
		w.Write([]byte(body))
	})
	mux.HandleFunc("/youtubei/v1/player", func(w http.ResponseWriter, r *http.Request) {
		if f.playerStatus != 0 {
			w.WriteHeader(f.playerStatus)
			return
		}
		origin := srv.URL
		if f.captionOrigin != "" {
			origin = f.captionOrigin
		}
		track := func(lang string) map[string]any {
			return map[string]any{
				"baseUrl":      origin + "/api/timedtext?lang=" + lang + f.captionQuery + "&fmt=srv3",
				"languageCode": lang,
				"kind":         "asr",
			}
		}
		player := map[string]any{
			"playabilityStatus": map[string]any{"status": "OK"},
			"captions": map[string]any{
				"playerCaptionsTracklistRenderer": map[string]any{
					"captionTracks": []any{track("ar"), track("en")},
				},
			},
		}
		if f.lengthSeconds != "" {
			player["videoDetails"] = map[string]any{"lengthSeconds": f.lengthSeconds}
		}
		json.NewEncoder(w).Encode(player)
	})
	mux.HandleFunc("/api/timedtext", func(w http.ResponseWriter, r *http.Request) {
		f.captionHits.Add(1)
		if f.captionStatus != 0 {
			w.WriteHeader(f.captionStatus)
			return
		}
		if r.URL.Query().Get("lang") != "en" || r.URL.Query().Has("fmt") {
			http.Error(w, "unexpected caption request: "+r.URL.RawQuery, http.StatusBadRequest)
			return
		}
		w.Write([]byte(f.captionBody))
	})

	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.cookies = append(f.cookies, r.Header.Get("Cookie"))
		f.mu.Unlock()
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	fetcher, err := newFetcher(srv.Client(), srv.URL)
	if err != nil {
		t.Fatalf("newFetcher: %v", err)
	}
	return fetcher
}

func fetchEnglish(t *testing.T, f *fakeYouTube) (string, []TranscriptResponse, error) {
	t.Helper()
	video, err := f.start(t).Fetch("https://youtu.be/"+testVideoID, []string{"en"})
	if err != nil {
		return "", nil, err
	}
	return video.Title, video.Lines, nil
}

func TestFetchReturnsVideoIDAndLengthFromVideoDetails(t *testing.T) {
	video, err := (&fakeYouTube{lengthSeconds: "613"}).start(t).Fetch("https://youtu.be/"+testVideoID, []string{"en"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if video.ID != testVideoID {
		t.Errorf("ID = %q, want %q", video.ID, testVideoID)
	}
	if video.Length != 613*time.Second {
		t.Errorf("Length = %v, want 10m13s", video.Length)
	}
}

func TestFetchFallsBackToTheLastCaptionsEndWhenVideoDetailsHasNoLength(t *testing.T) {
	video, err := (&fakeYouTube{}).start(t).Fetch("https://youtu.be/"+testVideoID, []string{"en"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// The last caption in captionXML starts at 1.7s and lasts 2s.
	if video.Length != 3700*time.Millisecond {
		t.Errorf("Length = %v, want 3.7s", video.Length)
	}
}

func TestFetchReturnsTitleAndRequestedLanguageTranscript(t *testing.T) {
	title, lines, err := fetchEnglish(t, &fakeYouTube{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if title != "Test Video" {
		t.Errorf("title = %q, want %q", title, "Test Video")
	}
	want := []TranscriptResponse{
		{Text: "hello & welcome", Start: 0.5, Duration: 1.2},
		{Text: "second line", Start: 1.7, Duration: 2},
	}
	if len(lines) != len(want) {
		t.Fatalf("got %d lines, want %d: %+v", len(lines), len(want), lines)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Errorf("line %d = %+v, want %+v", i, lines[i], want[i])
		}
	}
}

func TestFetchHTTPErrors(t *testing.T) {
	tests := []struct {
		name       string
		yt         *fakeYouTube
		wantIP     bool
		wantStatus int
	}{
		{name: "rate-limited watch page reports an IP block", yt: &fakeYouTube{watchStatus: 429}, wantIP: true},
		{name: "failing watch page reports the HTTP status", yt: &fakeYouTube{watchStatus: 500}, wantStatus: 500},
		{name: "rate-limited player API reports an IP block", yt: &fakeYouTube{playerStatus: 429}, wantIP: true},
		{name: "failing player API reports the HTTP status", yt: &fakeYouTube{playerStatus: 403}, wantStatus: 403},
		{name: "rate-limited caption download reports an IP block", yt: &fakeYouTube{captionStatus: 429}, wantIP: true},
		{name: "failing caption download reports the HTTP status", yt: &fakeYouTube{captionStatus: 403}, wantStatus: 403},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, lines, err := fetchEnglish(t, tt.yt)
			if err == nil {
				t.Fatalf("expected an error, got %d lines and no error", len(lines))
			}

			var blocked *ErrIPBlocked
			var failed *ErrYouTubeRequestFailed
			switch {
			case tt.wantIP:
				if !errors.As(err, &blocked) {
					t.Fatalf("expected *ErrIPBlocked, got %T: %v", err, err)
				}
			default:
				if !errors.As(err, &failed) {
					t.Fatalf("expected *ErrYouTubeRequestFailed, got %T: %v", err, err)
				}
				if failed.StatusCode != tt.wantStatus {
					t.Errorf("StatusCode = %d, want %d", failed.StatusCode, tt.wantStatus)
				}
			}
		})
	}
}

func TestFetchRefusesTracksThatNeedAPOToken(t *testing.T) {
	// yt-dlp treats exp=xpe and exp=xpv as needing a PO token for subtitles.
	for _, query := range []string{"&exp=xpe", "&exp=xpv", "&exp=xpo&exp=xpv"} {
		t.Run(query, func(t *testing.T) {
			yt := &fakeYouTube{captionQuery: query}

			_, _, err := fetchEnglish(t, yt)

			var poToken *ErrPoTokenRequired
			if !errors.As(err, &poToken) {
				t.Fatalf("expected *ErrPoTokenRequired, got %T: %v", err, err)
			}
			if hits := yt.captionHits.Load(); hits != 0 {
				t.Errorf("caption endpoint was requested %d times; a PO-token track must not be downloaded", hits)
			}
		})
	}
}

func TestFetchDownloadsTracksWhoseExperimentNeedsNoPOToken(t *testing.T) {
	// xpo is what YouTube serves today; xpevil only looks like xpe.
	for _, query := range []string{"&exp=xpo", "&exp=xpevil"} {
		t.Run(query, func(t *testing.T) {
			_, lines, err := fetchEnglish(t, &fakeYouTube{captionQuery: query})
			if err != nil || len(lines) == 0 {
				t.Fatalf("expected the transcript, got %d lines, err %v", len(lines), err)
			}
		})
	}
}

func TestFetchTreatsACaptionTrackWithNoLinesAsAnError(t *testing.T) {
	_, _, err := fetchEnglish(t, &fakeYouTube{captionBody: `<?xml version="1.0" encoding="utf-8" ?><transcript></transcript>`})

	var empty *ErrEmptyTranscript
	if !errors.As(err, &empty) {
		t.Fatalf("expected *ErrEmptyTranscript, got %T: %v", err, err)
	}
}

func TestFetchTreatsAnEmptyCaptionResponseAsAnError(t *testing.T) {
	// YouTube answers some blocked caption requests with 200 and no body.
	_, _, err := fetchEnglish(t, &fakeYouTube{captionBody: " "})

	var empty *ErrEmptyTranscript
	if !errors.As(err, &empty) {
		t.Fatalf("expected *ErrEmptyTranscript, got %T: %v", err, err)
	}
}

func TestFetchReportsRecaptchaPageAsIPBlock(t *testing.T) {
	yt := &fakeYouTube{}
	fetcher := yt.start(t)
	recaptcha := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<html><title>x - YouTube</title><div class="g-recaptcha"></div></html>`))
	}))
	t.Cleanup(recaptcha.Close)
	fetcher.youtubeURL = recaptcha.URL

	_, err := fetcher.Fetch("https://youtu.be/"+testVideoID, []string{"en"})

	var blocked *ErrIPBlocked
	if !errors.As(err, &blocked) {
		t.Fatalf("expected *ErrIPBlocked, got %T: %v", err, err)
	}
}

func TestFetchAcceptsCookieConsentAndSendsTheCookieOnEveryLaterRequest(t *testing.T) {
	yt := &fakeYouTube{consentPages: 1}

	_, lines, err := fetchEnglish(t, yt)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(lines) == 0 {
		t.Fatal("expected transcript lines after accepting consent")
	}

	// consent page, watch page, player API, caption track
	if len(yt.cookies) != 4 {
		t.Fatalf("got %d requests, want 4: %q", len(yt.cookies), yt.cookies)
	}
	if yt.cookies[0] != "" {
		t.Errorf("first request sent cookie %q before consent was given", yt.cookies[0])
	}
	for i, cookie := range yt.cookies[1:] {
		if cookie != "CONSENT=YES+"+consentValue {
			t.Errorf("request %d sent cookie %q, want %q", i+2, cookie, "CONSENT=YES+"+consentValue)
		}
	}
}

func TestFetchFailsWhenConsentPageKeepsComingBack(t *testing.T) {
	yt := &fakeYouTube{consentPages: -1}

	_, _, err := fetchEnglish(t, yt)

	var consent *ErrConsentCookieFailed
	if !errors.As(err, &consent) {
		t.Fatalf("expected *ErrConsentCookieFailed, got %T: %v", err, err)
	}
	if hits := yt.watchHits.Load(); hits != 2 {
		t.Errorf("watch page requested %d times, want 2 (one retry after setting the cookie)", hits)
	}
}

func TestFetchFailsWhenConsentPageHasNoConsentValue(t *testing.T) {
	yt := &fakeYouTube{
		consentPages: -1,
		consentPage:  `<html><form action="https://consent.youtube.com/s" method="POST"><button>Accept all</button></form></html>`,
	}

	_, _, err := fetchEnglish(t, yt)

	var consent *ErrConsentCookieFailed
	if !errors.As(err, &consent) {
		t.Fatalf("expected *ErrConsentCookieFailed, got %T: %v", err, err)
	}
	if hits := yt.watchHits.Load(); hits != 1 {
		t.Errorf("watch page requested %d times, want 1 (no retry without a consent value)", hits)
	}
}
