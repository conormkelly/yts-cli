package transcript

import (
	"errors"
	"strings"
	"testing"
)

func manual(lang string) CaptionTrack {
	return CaptionTrack{BaseURL: "https://example.test/" + lang, LanguageCode: lang}
}

func generated(lang string) CaptionTrack {
	return CaptionTrack{BaseURL: "https://example.test/asr/" + lang, LanguageCode: lang, Kind: "asr"}
}

func TestSelectTrack(t *testing.T) {
	tests := []struct {
		name      string
		tracks    []CaptionTrack
		languages []string
		want      CaptionTrack
	}{
		{
			name:      "requested language is chosen even when another language is listed first",
			tracks:    []CaptionTrack{manual("ar"), manual("en")},
			languages: []string{"en"},
			want:      manual("en"),
		},
		{
			name:      "manual track beats generated track in the same language regardless of order",
			tracks:    []CaptionTrack{generated("en"), manual("en")},
			languages: []string{"en"},
			want:      manual("en"),
		},
		{
			name:      "generated track is used when no manual track exists in that language",
			tracks:    []CaptionTrack{manual("ar"), generated("en")},
			languages: []string{"en"},
			want:      generated("en"),
		},
		{
			name:      "earlier language preference wins over later one even if later has a manual track",
			tracks:    []CaptionTrack{manual("de"), generated("en")},
			languages: []string{"en", "de"},
			want:      generated("en"),
		},
		{
			name:      "falls through to the next preferred language when the first has no track",
			tracks:    []CaptionTrack{manual("ar"), manual("de")},
			languages: []string{"en", "de"},
			want:      manual("de"),
		},
		{
			name:      "first of duplicate manual tracks in the same language is chosen",
			tracks:    []CaptionTrack{{BaseURL: "first", LanguageCode: "en"}, {BaseURL: "second", LanguageCode: "en"}},
			languages: []string{"en"},
			want:      CaptionTrack{BaseURL: "first", LanguageCode: "en"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := selectTrack("vid12345678", tt.tracks, tt.languages)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestSelectTrackMatchesLanguageCodesExactly(t *testing.T) {
	tracks := []CaptionTrack{manual("en-GB"), generated("en-US")}

	_, err := selectTrack("vid12345678", tracks, []string{"en"})

	var notFound *ErrNoTranscriptFound
	if !errors.As(err, &notFound) {
		t.Fatalf("expected *ErrNoTranscriptFound for regional-only tracks, got %v", err)
	}
}

func TestSelectTrackNoMatchReportsRequestedAndAvailableLanguages(t *testing.T) {
	tracks := []CaptionTrack{manual("ar"), manual("fr"), generated("ar")}

	_, err := selectTrack("vid12345678", tracks, []string{"en", "de"})

	var notFound *ErrNoTranscriptFound
	if !errors.As(err, &notFound) {
		t.Fatalf("expected *ErrNoTranscriptFound, got %v", err)
	}
	msg := err.Error()
	for _, want := range []string{"vid12345678", "en, de", "manually created: ar, fr", "generated: ar"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error message %q missing %q", msg, want)
		}
	}
}

func TestSelectTrackNoMatchWithNoGeneratedTracksSaysNone(t *testing.T) {
	_, err := selectTrack("vid12345678", []CaptionTrack{manual("ar")}, []string{"en"})
	if err == nil || !strings.Contains(err.Error(), "generated: none") {
		t.Fatalf("expected 'generated: none' in error, got %v", err)
	}
}

func TestParseLanguages(t *testing.T) {
	got, err := ParseLanguages([]string{" en ", "", "de"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Join(got, ",") != "en,de" {
		t.Errorf("got %q, want [en de]", got)
	}

	if _, err := ParseLanguages([]string{" ", ""}); err == nil {
		t.Error("expected an error when no language codes remain after trimming")
	}
}
