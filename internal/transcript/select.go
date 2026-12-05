package transcript

import (
	"errors"
	"strings"
)

// CaptionTrack is one caption track listed by the InnerTube player response.
type CaptionTrack struct {
	BaseURL      string `json:"baseUrl"`
	LanguageCode string `json:"languageCode"`
	// Kind is "asr" for YouTube's automatically generated captions and empty
	// for captions uploaded by the creator or community.
	Kind string `json:"kind,omitempty"`
}

func (t CaptionTrack) isGenerated() bool {
	return t.Kind == "asr"
}

// selectTrack picks the caption track to fetch, using the same rules as the
// youtube-transcript-api Python library's find_transcript: languages are tried
// in priority order, and within a language a manually created track is
// preferred over a generated one. Language codes must match exactly, so "en"
// does not match an "en-GB" track. YouTube's track order carries no meaning,
// so it only breaks ties between duplicate tracks of the same language and kind.
func selectTrack(videoID string, tracks []CaptionTrack, languages []string) (CaptionTrack, error) {
	for _, lang := range languages {
		for _, wantGenerated := range []bool{false, true} {
			for _, track := range tracks {
				if track.LanguageCode == lang && track.isGenerated() == wantGenerated {
					return track, nil
				}
			}
		}
	}

	notFound := &ErrNoTranscriptFound{VideoID: videoID, Requested: languages}
	for _, track := range tracks {
		if track.isGenerated() {
			notFound.Generated = append(notFound.Generated, track.LanguageCode)
		} else {
			notFound.Manual = append(notFound.Manual, track.LanguageCode)
		}
	}
	return CaptionTrack{}, notFound
}

// ErrNoLanguages means no language code was given to try.
var ErrNoLanguages = errors.New("at least one language code is required")

// ParseLanguages normalises a user-supplied list of language codes, trimming
// whitespace and dropping empty entries. It errors if nothing usable remains,
// because an empty preference list can never match a track.
func ParseLanguages(raw []string) ([]string, error) {
	languages := make([]string, 0, len(raw))
	for _, lang := range raw {
		if lang = strings.TrimSpace(lang); lang != "" {
			languages = append(languages, lang)
		}
	}
	if len(languages) == 0 {
		return nil, ErrNoLanguages
	}
	return languages, nil
}
