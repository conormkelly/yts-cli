package transcript

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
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
}

func (f *fakeYouTube) start(t *testing.T) *TranscriptFetcher {
	t.Helper()
	if f.captionBody == "" {
		f.captionBody = captionXML
	}
	mux := http.NewServeMux()
	var srv *httptest.Server

	mux.HandleFunc("/watch", func(w http.ResponseWriter, r *http.Request) {
		if f.watchStatus != 0 {
			w.WriteHeader(f.watchStatus)
			return
		}
		w.Write([]byte(`<html><title>Test Video - YouTube</title><script>"INNERTUBE_API_KEY": "test-key"</script></html>`))
	})
	mux.HandleFunc("/youtubei/v1/player", func(w http.ResponseWriter, r *http.Request) {
		if f.playerStatus != 0 {
			w.WriteHeader(f.playerStatus)
			return
		}
		track := func(lang string) map[string]any {
			return map[string]any{
				"baseUrl":      srv.URL + "/api/timedtext?lang=" + lang + f.captionQuery + "&fmt=srv3",
				"languageCode": lang,
				"kind":         "asr",
			}
		}
		json.NewEncoder(w).Encode(map[string]any{
			"playabilityStatus": map[string]any{"status": "OK"},
			"captions": map[string]any{
				"playerCaptionsTracklistRenderer": map[string]any{
					"captionTracks": []any{track("ar"), track("en")},
				},
			},
		})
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

	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &TranscriptFetcher{httpClient: srv.Client(), youtubeURL: srv.URL}
}

func fetchEnglish(t *testing.T, f *fakeYouTube) (string, []TranscriptResponse, error) {
	t.Helper()
	return f.start(t).Fetch("https://youtu.be/"+testVideoID, []string{"en"})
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
	yt := &fakeYouTube{captionQuery: "&exp=xpe"}

	_, _, err := fetchEnglish(t, yt)

	var poToken *ErrPoTokenRequired
	if !errors.As(err, &poToken) {
		t.Fatalf("expected *ErrPoTokenRequired, got %T: %v", err, err)
	}
	if hits := yt.captionHits.Load(); hits != 0 {
		t.Errorf("caption endpoint was requested %d times; a PO-token track must not be downloaded", hits)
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

	_, _, err := fetcher.Fetch("https://youtu.be/"+testVideoID, []string{"en"})

	var blocked *ErrIPBlocked
	if !errors.As(err, &blocked) {
		t.Fatalf("expected *ErrIPBlocked, got %T: %v", err, err)
	}
}
