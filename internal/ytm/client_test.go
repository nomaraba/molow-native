package ytm

import (
	"context"
	"testing"

	ytm "github.com/dlcuy22/ytm-go"

	"kasaw/internal/model"
)

func TestPickBestAudioFormatPrefersOpus(t *testing.T) {
	streams := &ytm.Streams{
		Formats: []ytm.StreamFormat{
			{Itag: 140, Codec: ytm.CodecAAC, MimeType: `audio/mp4; codecs="mp4a.40.2"`, Bitrate: 128000, URL: "https://example.com/aac"},
			{Itag: 251, Codec: ytm.CodecOpus, MimeType: `audio/webm; codecs="opus"`, Bitrate: 135000, URL: "https://example.com/opus"},
		},
	}
	got, ok := pickBestAudioFormat(streams)
	if !ok || got.Itag != 251 {
		t.Fatalf("expected Opus itag 251, got ok=%v itag=%d", ok, got.Itag)
	}
	codec, ext := formatCodecAndExt(got)
	if codec != "opus" || ext != ".webm" {
		t.Fatalf("unexpected codec/ext: %s %s", codec, ext)
	}
}

func TestHomePageFiltersVideoShelvesAndMergesTaste(t *testing.T) {
	c := NewClient()
	c.homeDeps = &homeDeps{
		getBrowsePage: func(ctx context.Context, browseID string, params *string, cont *string, authed bool) (*ytm.FeedLoadResult, error) {
			if authed {
				t.Fatalf("guest mode must call browse with authed=false")
			}
			return &ytm.FeedLoadResult{
				Layouts: []ytm.MediaItemLayout{
					{
						Title:     "Quick picks",
						HasHeader: true,
						Items: []ytm.MediaItem{
							ytm.Song{ID: "s1", Name: "Song 1", Artists: []ytm.Artist{{Name: "Art 1"}}, DurationMs: 180000},
							ytm.Song{ID: "s2", Name: "Song 2", Artists: []ytm.Artist{{Name: "Art 2"}}, DurationMs: 190000},
							ytm.Song{ID: "v1", Name: "Music Video", Type: ytm.SongTypeVideo},
						},
					},
					{
						Title:     "Music videos for you",
						HasHeader: true,
						Items: []ytm.MediaItem{
							ytm.Song{ID: "v2", Name: "Video 2", Type: ytm.SongTypeVideo},
						},
					},
				},
			}, nil
		},
		getSongRelated: func(ctx context.Context, songID string) ([]ytm.RelatedGroup, error) {
			return nil, nil
		},
		loadArtist:     func(ctx context.Context, artistID string) (*ytm.Artist, error) { return nil, nil },
		getArtistRadio: func(ctx context.Context, artistID string) (*ytm.Playlist, error) { return nil, nil },
		lookupGenre:    func(ctx context.Context, artist string) string { return "" },
	}

	page, err := c.HomePage(context.Background(), model.HomeTaste{}, true)
	if err != nil {
		t.Fatalf("HomePage: %v", err)
	}
	if len(page.Shelves) == 0 {
		t.Fatalf("expected non-empty shelves")
	}
	for _, s := range page.Shelves {
		if s.ID == "videos" || s.Title == "Music videos for you" {
			t.Fatalf("video shelf must be excluded: %+v", s)
		}
		for _, tr := range s.Tracks {
			if tr.ID == "v1" || tr.ID == "v2" {
				t.Fatalf("video item leaked into shelf: %+v", tr)
			}
		}
	}
}
