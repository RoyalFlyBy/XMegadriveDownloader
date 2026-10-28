package xmegadrive_downloader

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	downloader "github.com/BRUHItsABunny/go-downloader"
	"github.com/RoyalFlyBy/go-xmegadrive/api"
)

// fakeLibrary serves the test videos and resolves every stream to the test server.
type fakeLibrary struct {
	base    string
	videos  map[string]*api.Video
	lastRef string
}

func (f *fakeLibrary) GetVideo(_ context.Context, identifier string) (*api.Video, error) {
	if video := f.videos[identifier]; video != nil {
		return video, nil
	}
	return nil, errors.New("video not found")
}

func (f *fakeLibrary) GetDirectURL(_ context.Context, streamURL string, referer ...string) (*api.DirectURL, error) {
	if streamURL == "" {
		return nil, errors.New("no stream URL")
	}
	if len(referer) > 0 {
		f.lastRef = referer[0]
	}
	ext := path.Ext(strings.SplitN(streamURL, "?", 2)[0])
	return &api.DirectURL{
		URL:         f.base + "/media" + ext,
		Referer:     "https://www.xmegadrive.com/",
		Size:        5,
		ContentType: "video/mp4",
	}, nil
}

// run runs the whole downloader against a fake library, and returns the files it made.
func run(t *testing.T, library *fakeLibrary, args ...string) (code int, output, files string) {
	t.Helper()
	app := New(downloader.Build{})
	app.New = func(_ context.Context, env downloader.Env) (downloader.Source, error) {
		return &source{client: library, env: env, pid: slices.Contains(args, "--pid")}, nil
	}
	folder := t.TempDir()
	var out, stderr bytes.Buffer
	args = append(args, "--progress=json", "--output="+folder)
	code = app.Run(context.Background(), args, downloader.Streams{Out: &out, Err: &stderr}, nil)
	entries, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, filepath.Base(entry.Name()))
	}
	return code, out.String() + stderr.String(), strings.Join(names, ", ")
}

func newMediaServer(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, path.Base(r.URL.Path), time.Time{}, bytes.NewReader([]byte("media")))
	}))
	t.Cleanup(server.Close)
	return server
}

func testLibrary(server *httptest.Server) *fakeLibrary {
	video := func(id string) *api.Video {
		return &api.Video{
			ID:       42,
			Slug:     id,
			URL:      "https://www.xmegadrive.com/videos/" + id + "/",
			Title:    "A/B: " + id,
			Uploader: &api.User{Name: "Me"},
			Streams: []*api.VideoStream{
				{Label: "240p", URL: server.URL + "/sd/" + id + ".mp4", Extension: ".mp4"},
				{Label: "HQ", URL: server.URL + "/hd/" + id + ".mp4", HD: true, Extension: ".mp4"},
				{Label: "4K", URL: server.URL + "/uhd/" + id + ".mp4", UHD: true, Extension: ".mp4"},
			},
		}
	}
	return &fakeLibrary{base: server.URL, videos: map[string]*api.Video{"one": video("one"), "two": video("two")}}
}

func TestDownloads(t *testing.T) {
	server := newMediaServer(t)
	library := testLibrary(server)

	code, output, files := run(t, library, "--video=https://www.xmegadrive.com/videos/one/?x=1", "--quality=sd", "--namefmt={uploader} {id} {quality}")
	if code != downloader.ExitOK || files != "Me one sd.mp4" {
		t.Errorf("code %d, files %q\n%s", code, files, output)
	}
	if library.lastRef != "https://www.xmegadrive.com/videos/one/" {
		t.Errorf("referer = %q, want the video page URL", library.lastRef)
	}
	code, output, files = run(t, library, "--video=one")
	if code != downloader.ExitOK || files != "Me - AB one.mp4" {
		t.Errorf("code %d, files %q\n%s", code, files, output)
	}
	code, output, files = run(t, library, "one", "--pid")
	if code != downloader.ExitOK || files != "[42] Me - AB one.mp4" {
		t.Errorf("code %d, files %q\n%s", code, files, output)
	}
}

func TestItems(t *testing.T) {
	s := &source{client: &fakeLibrary{}}
	video := downloader.Target{Flag: "video"}
	for input, want := range map[string]string{
		"abc":   "abc",
		" abc ": "abc",
		"https://www.xmegadrive.com/videos/abc/?x=1": "abc",
		"/videos/abc/":                         "abc",
		"https://www.xmegadrive.com/embed/123": "123",
		"123":                                  "123",
	} {
		page, err := s.Items(context.Background(), video, input, "")
		if err != nil || len(page.Items) != 1 || page.Items[0].ID != want {
			t.Errorf("%q: got %+v, %v, want %q", input, page, err, want)
		}
	}
	if _, err := s.Items(context.Background(), video, "", ""); err == nil {
		t.Error("an empty input is an error")
	}
}

func TestVideoFormats(t *testing.T) {
	sd := &api.VideoStream{Label: "480p", URL: "sd", Extension: ".mp4"}
	hd := &api.VideoStream{Label: "720p", URL: "hd", HD: true, Extension: ".mp4"}
	uhd := &api.VideoStream{Label: "2160p", URL: "uhd", UHD: true, Extension: ".mp4"}
	formats := videoFormats([]*api.VideoStream{sd, nil, hd, uhd, {URL: ""}})
	if len(formats) != 3 || formats[0].Data != uhd || formats[1].Data != hd || formats[2].Data != sd {
		t.Fatalf("got %+v, want uhd, hd, sd", formats)
	}
	if formats[0].Values["quality"] != "uhd" || formats[1].Values["quality"] != "hd" || formats[2].Values["quality"] != "sd" {
		t.Errorf("wrong quality tiers: %+v", formats)
	}
	if formats[1].Values["label"] != "720p" || formats[1].Values["extension"] != "mp4" {
		t.Errorf("wrong format values: %+v", formats[1].Values)
	}
}

func TestFileNameAndExtension(t *testing.T) {
	video := &api.Video{ID: 42, Slug: "slug", Title: "Title: here", Uploader: &api.User{Name: "Me"}}
	if got := fileName(video, "fallback", false); got != "Me - Title here" {
		t.Errorf("fileName = %q", got)
	}
	if got := fileName(video, "fallback", true); got != "[42] Me - Title here" {
		t.Errorf("fileName with --pid = %q", got)
	}
	if got := fileName(&api.Video{Slug: "slug"}, "fallback", true); got != "[slug] slug" {
		t.Errorf("fileName without metadata = %q", got)
	}
	if got := extension(&api.VideoStream{}, "video/webm"); got != ".webm" {
		t.Errorf("extension = %q, want .webm", got)
	}
	if got := extension(&api.VideoStream{Extension: "mp4"}, "video/webm"); got != ".mp4" {
		t.Errorf("stream extension = %q, want .mp4", got)
	}
}

func TestNewClientSharesJar(t *testing.T) {
	hClient := &http.Client{}
	env := downloader.Env{HTTP: hClient}
	client, err := newClient(env, "PHPSESSID=abc123; kt_tcookie=1")
	if err != nil {
		t.Fatalf("newClient: %v", err)
	}
	if hClient.Jar == nil {
		t.Fatal("the base HTTP client did not get the client library's jar")
	}
	page, _ := url.Parse("https://www.xmegadrive.com/")
	videoHost, _ := url.Parse("https://video2.xmegadrive.com/remote_control.php")

	session := client.Session()
	if session == nil {
		t.Fatal("the session cookies were not parsed")
	}
	for _, target := range []*url.URL{page, videoHost} {
		cookies := hClient.Jar.Cookies(target)
		if !hasCookie(cookies, "PHPSESSID", "abc123") || !hasCookie(cookies, "kt_tcookie", "1") {
			t.Errorf("%s: session cookies missing from the shared jar: %+v", target, cookies)
		}
	}

	// Cookies the site sets while the client works must reach the download client too.
	client.Client.Jar.SetCookies(page, []*http.Cookie{{Name: "kt_page", Value: "fresh", Domain: ".xmegadrive.com", Path: "/"}})
	if !hasCookie(hClient.Jar.Cookies(videoHost), "kt_page", "fresh") {
		t.Error("a cookie set through the client library did not reach the base HTTP client")
	}
}

func hasCookie(cookies []*http.Cookie, name, value string) bool {
	for _, cookie := range cookies {
		if cookie.Name == name && cookie.Value == value {
			return true
		}
	}
	return false
}
