// Package xmegadrive_downloader is everything about XMegaDrive that its downloader needs.
package xmegadrive_downloader

import (
	"context"
	"flag"
	"strings"

	downloader "github.com/BRUHItsABunny/go-downloader"
	xmegadrive "github.com/RoyalFlyBy/go-xmegadrive"
)

// updateKeys is what "cmd/release keygen" of go-downloader printed.
var updateKeys = []string{"yRwgqW794CWmerLNIoUiz6+izF61ED8Bl74s0Htv7ds="}

// New returns the downloader.
func New(build downloader.Build) downloader.App {
	var (
		cookies string
		pid     bool
	)
	return downloader.App{
		Name:  "xmegadrive_downloader",
		Build: build,
		Targets: []downloader.Target{
			{Flag: "video", Usage: "video page URL, path, slug or numeric id"},
		},
		// The public key of releases. With it, the program has an update command.
		UpdateKeys: updateKeys,
		Variables:  []string{"uploader"},
		Choices: []downloader.Choice{
			{Name: "quality", Usage: "stream quality", Rule: downloader.Prefer, Values: []string{"uhd", "hd", "sd"}},
		},
		Flags: func(flags *flag.FlagSet) {
			flags.StringVar(&cookies, "cookies", "", `raw Cookie header for a logged-in session, e.g. "PHPSESSID=...; kt_tcookie=1"`)
			flags.BoolVar(&pid, "pid", false, "prepend [id] to file names")
		},
		New: func(_ context.Context, env downloader.Env) (downloader.Source, error) {
			client, err := newClient(env, cookies)
			if err != nil {
				return nil, err
			}
			return &source{client: client, browser: client.Browser, env: env, pid: pid}, nil
		},
	}
}

// newClient builds the client library on the HTTP client of the base, so all requests use
// the user's proxy and the exit IP check sees them.
//
// The page and the video host both need the cookies the site sets, and the base hands its
// own HTTP client to the download steps. Sharing the client library's jar with it makes
// those cookies reach the video host, including the session cookies from --cookies.
func newClient(env downloader.Env, cookies string) (*xmegadrive.Client, error) {
	opts := []xmegadrive.ClientOption{xmegadrive.WithLogger(env.Logger)}
	var (
		client *xmegadrive.Client
		err    error
	)
	if strings.TrimSpace(cookies) != "" {
		client, err = xmegadrive.NewXMegadriveClientWithCookies(env.HTTP, "", cookies, opts...)
	} else {
		client = xmegadrive.NewXMegadriveClient(env.HTTP, "", opts...)
	}
	if err != nil {
		return nil, err
	}
	if env.HTTP != nil && client.Client != nil {
		env.HTTP.Jar = client.Client.Jar
	}
	return client, nil
}
