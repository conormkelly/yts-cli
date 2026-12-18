package transcript

import (
	"errors"
	"strings"
	"testing"
)

// Caption text is written by whoever uploaded the captions and goes straight
// to the user's terminal, so escape sequences in it must never survive Fetch.
func TestFetchStripsTerminalControlCharactersFromCaptions(t *testing.T) {
	// YouTube double-escapes caption text, so &amp;#27; decodes to ESC. This
	// one would set the clipboard (OSC 52) in terminals that allow it.
	body := `<?xml version="1.0" encoding="utf-8" ?><transcript>` +
		`<text start="0" dur="1">safe&amp;#27;]52;c;Zm9v&amp;#7; text&amp;#13;</text>` +
		`<text start="1" dur="1">tab&amp;#9;and&amp;#10;newline stay</text></transcript>`

	_, lines, err := fetchEnglish(t, &fakeYouTube{captionBody: body})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got, want := lines[0].Text, "safe]52;c;Zm9v text"; got != want {
		t.Errorf("caption = %q, want %q", got, want)
	}
	if got, want := lines[1].Text, "tab\tand\nnewline stay"; got != want {
		t.Errorf("caption = %q, want %q", got, want)
	}
}

func TestFetchStripsTerminalControlCharactersFromTheTitle(t *testing.T) {
	yt := &fakeYouTube{watchBody: `<html><title>Evil&#27;]0;pwned&#7;` + "\u009b" + `Title - YouTube</title>` +
		`<script>"INNERTUBE_API_KEY": "test-key"</script></html>`}

	title, _, err := fetchEnglish(t, yt)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := "Evil]0;pwnedTitle"; title != want {
		t.Errorf("title = %q, want %q", title, want)
	}
}

func TestExtractTitleStopsAtTheClosingTagWhenTheYouTubeSuffixIsMissing(t *testing.T) {
	title, err := extractTitle(`<html><title>Plain title</title><body>` + strings.Repeat("x", 100000) + `</body></html>`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if title != "Plain title" {
		t.Errorf("title = %q, want %q", title, "Plain title")
	}
}

func TestExtractTitleCapsAnUnterminatedTitle(t *testing.T) {
	title, err := extractTitle(`<title>` + strings.Repeat("é", 10000))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if n := len([]rune(title)); n != maxTitleRunes {
		t.Errorf("title has %d runes, want %d", n, maxTitleRunes)
	}
}

func TestFetchRefusesCaptionTracksHostedOutsideYouTube(t *testing.T) {
	yt := &fakeYouTube{captionOrigin: "http://attacker.example"}

	_, _, err := fetchEnglish(t, yt)

	if err == nil || !strings.Contains(err.Error(), "attacker.example") {
		t.Fatalf("expected an error naming the foreign caption host, got %v", err)
	}
	if hits := yt.captionHits.Load(); hits != 0 {
		t.Errorf("caption endpoint hit %d times, want 0", hits)
	}
}

func TestFetchRefusesAnOversizedResponse(t *testing.T) {
	old := maxResponseBytes
	maxResponseBytes = 1000
	t.Cleanup(func() { maxResponseBytes = old })

	yt := &fakeYouTube{watchBody: `<title>Big - YouTube</title>"INNERTUBE_API_KEY": "test-key"` + strings.Repeat(" ", 2000)}
	_, _, err := fetchEnglish(t, yt)

	if !errors.Is(err, ErrResponseTooLarge) {
		t.Fatalf("expected ErrResponseTooLarge, got %v", err)
	}
}

func TestExtractVideoID(t *testing.T) {
	const id = "dQw4w9WgXcQ"
	for _, in := range []string{
		"https://www.youtube.com/watch?v=" + id,
		"https://youtube.com/watch?v=" + id + "&t=42s",
		"https://m.youtube.com/watch?feature=share&v=" + id,
		"https://music.youtube.com/watch?v=" + id,
		"https://youtu.be/" + id,
		"https://youtu.be/" + id + "?t=1",
		"https://www.youtube.com/shorts/" + id,
		"https://www.youtube.com/live/" + id + "?si=abc",
		"https://www.youtube.com/embed/" + id,
		"youtu.be/" + id,
		"www.youtube.com/watch?v=" + id,
	} {
		got, err := extractVideoID(in)
		if err != nil || got != id {
			t.Errorf("extractVideoID(%q) = %q, %v; want %q", in, got, err, id)
		}
	}

	for _, in := range []string{
		"https://example.com/aaaaaaaaaaaa/x",
		"https://example.com/watch?v=" + id,
		"https://youtube.com.evil.example/watch?v=" + id,
		"https://www.youtube.com/watch?v=tooShort",
		"https://www.youtube.com/watch?v=has.dot.in.it",
		"https://www.youtube.com/channel/UC1234567890",
		"https://youtu.be/",
		"not a url",
	} {
		if got, err := extractVideoID(in); err == nil {
			t.Errorf("extractVideoID(%q) = %q, want an error", in, got)
		}
	}
}
