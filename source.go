package xmegadrive_downloader

import (
	"context"
	"fmt"
	"mime"
	"net/url"
	"slices"
	"strconv"
	"strings"

	downloader "github.com/BRUHItsABunny/go-downloader"
	browserutil "github.com/RoyalFlyBy/go-browser-util"
	"github.com/RoyalFlyBy/go-xmegadrive/api"
	"github.com/RoyalFlyBy/go-xmegadrive/constants"
)

// library is what the downloader uses of the client library, so that tests can replace it.
type library interface {
	GetVideo(ctx context.Context, identifier string) (*api.Video, error)
	GetDirectURL(ctx context.Context, streamURL string, referer ...string) (*api.DirectURL, error)
}

// source implements downloader.Source. Nothing in it changes after it was made, since its
// methods are called from several goroutines.
type source struct {
	client  library
	browser *browserutil.Browser
	env     downloader.Env
	pid     bool
}

// Items implements downloader.Source.
func (s *source) Items(_ context.Context, _ downloader.Target, input, _ string) (downloader.Page, error) {
	id, err := videoID(input)
	if err != nil {
		return downloader.Page{}, fmt.Errorf("api.NormalizeVideo: %w", err)
	}
	return downloader.Page{Items: []downloader.Item{{ID: id, Title: id}}}, nil
}

// videoID turns a video page URL, path, embed URL, bare slug or numeric id into the short
// identifier GetVideo accepts, so that {id} in file names stays readable.
func videoID(input string) (string, error) {
	normalized, err := api.NormalizeVideo(input)
	if err != nil {
		return "", err
	}
	parsed, err := url.Parse(normalized)
	if err != nil {
		return "", fmt.Errorf("url.Parse: %w", err)
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) == 2 && (parts[0] == "videos" || parts[0] == "embed") && parts[1] != "" {
		return parts[1], nil
	}
	return strings.TrimSpace(input), nil
}

// Plan implements downloader.Source.
func (s *source) Plan(ctx context.Context, item downloader.Item) (*downloader.Plan, error) {
	video, err := s.client.GetVideo(ctx, item.ID)
	if err != nil {
		return nil, fmt.Errorf("client.GetVideo: %w", err)
	}
	formats := videoFormats(video.Streams)
	if len(formats) == 0 {
		return nil, fmt.Errorf("video %q has no streams", item.ID)
	}
	picked, err := s.env.Options.Choices.Pick(formats)
	if err != nil {
		return nil, fmt.Errorf("Choices.Pick: %w", err)
	}
	stream := picked.Data.(*api.VideoStream)

	// The player passes the video page as the referer of get_file; the optional referer
	// argument sends the same and reports it back on the resolved result.
	direct, err := s.client.GetDirectURL(ctx, stream.URL, video.URL)
	if err != nil {
		return nil, fmt.Errorf("client.GetDirectURL: %w", err)
	}
	if direct.URL == "" {
		return nil, fmt.Errorf("could not resolve the direct URL of %q", stream.URL)
	}

	referer := strings.TrimSpace(direct.Referer)
	if referer == "" {
		referer = constants.BaseURL + "/"
	}
	file := fileName(video, item.ID, s.pid) + extension(stream, direct.ContentType)
	title := strings.TrimSpace(video.Title)
	if title == "" {
		title = item.Title
	}
	plan := downloader.FilePlan(title, file, downloader.Download{
		URL:     direct.URL,
		Headers: api.StreamHeadersForBrowser(s.browser, referer),
	})
	plan.Formats, plan.Picked = formats, []downloader.Format{picked}
	plan.Variables = map[string]string{"uploader": uploaderName(video)}
	return plan, nil
}

// videoFormats describes the streams best first, so that the first one left after the
// user's choices is the best of them. The player's own order breaks ties.
func videoFormats(streams []*api.VideoStream) []downloader.Format {
	valid := make([]*api.VideoStream, 0, len(streams))
	for _, stream := range streams {
		if stream != nil && stream.URL != "" {
			valid = append(valid, stream)
		}
	}
	slices.SortStableFunc(valid, func(a, b *api.VideoStream) int {
		return qualityRank(b) - qualityRank(a)
	})

	formats := make([]downloader.Format, 0, len(valid))
	for i, stream := range valid {
		values := map[string]string{"quality": qualityTier(stream)}
		if label := strings.TrimSpace(stream.Label); label != "" {
			values["label"] = label
		}
		if ext := strings.TrimPrefix(strings.TrimSpace(stream.Extension), "."); ext != "" {
			values["extension"] = ext
		}
		formats = append(formats, downloader.Format{
			ID:     strconv.Itoa(i + 1),
			Values: values,
			Data:   stream,
		})
	}
	return formats
}

func qualityRank(stream *api.VideoStream) int {
	switch {
	case stream.UHD:
		return 2
	case stream.HD:
		return 1
	default:
		return 0
	}
}

func qualityTier(stream *api.VideoStream) string {
	switch qualityRank(stream) {
	case 2:
		return "uhd"
	case 1:
		return "hd"
	default:
		return "sd"
	}
}

func uploaderName(video *api.Video) string {
	if video.Uploader == nil {
		return ""
	}
	return strings.TrimSpace(video.Uploader.Name)
}

// fileName builds "<uploader> - <title>", optionally prefixed with the video id. It falls
// back to the slug when the page has no title.
func fileName(video *api.Video, fallbackID string, prefixID bool) string {
	uploader := uploaderName(video)
	title := strings.TrimSpace(video.Title)
	slug := strings.TrimSpace(video.Slug)
	if slug == "" {
		slug = fallbackID
	}

	var name string
	switch {
	case uploader != "" && title != "":
		name = uploader + " - " + title
	case title != "":
		name = title
	case uploader != "":
		name = uploader + " - " + slug
	default:
		name = slug
	}
	name = downloader.FileName(name)
	if name == "" {
		name = "xmegadrive"
	}
	if prefixID {
		id := slug
		if video.ID > 0 {
			id = strconv.FormatInt(video.ID, 10)
		}
		name = downloader.FileName("[" + id + "] " + name)
	}
	return name
}

// extension returns the stream's own extension, falling back to the resolved content type
// and then to .mp4.
func extension(stream *api.VideoStream, contentType string) string {
	ext := strings.TrimSpace(stream.Extension)
	if ext == "" {
		if mediaType, _, err := mime.ParseMediaType(contentType); err == nil {
			switch mediaType {
			case "video/webm":
				ext = ".webm"
			case "video/mp2t":
				ext = ".ts"
			default:
				ext = ".mp4"
			}
		} else {
			ext = ".mp4"
		}
	}
	if !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	return ext
}
