// Copyright © 2026 Michael Shields
// SPDX-License-Identifier: Apache-2.0

// Package githubtest is a programmable fake of the GitHub REST API and of the
// github.com download paths, for tests.
//
// A test registers the requests it expects with On and OnWeb, each with a
// canned response, runs the code under test, and compares Log with the
// requests it expects. A request that no route matches fails the test.
package githubtest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"msrl.dev/homebrew-tap/internal/bottle"
	"msrl.dev/homebrew-tap/internal/release"
)

// The tokens that Env hands to the code under test as GH_TOKEN and
// GITHUB_TOKEN, so that a test can tell which one a request carried.
const (
	TapToken    = "tap-token"
	SourceToken = "source-token"
)

const (
	apiPrefix = "/api"
	webPrefix = "/web"
)

// Response is a canned response. A zero Status means 200. Body is sent as is
// if it is a string or []byte, as JSON if otherwise non-nil, and not at all if
// nil.
type Response struct {
	Status int
	Body   any
	Header http.Header
}

// NotFound answers 404 like GitHub does.
var NotFound = Response{Status: http.StatusNotFound, Body: map[string]string{"message": "Not Found"}}

// Call is one request the fake received.
type Call struct {
	Method string
	// Path is relative to the API or web root and includes the query.
	Path   string
	Web    bool
	Header http.Header
	Body   []byte
}

// String formats a call as "METHOD path", with "web:" before the path of a
// download.
func (c Call) String() string {
	if c.Web {
		return c.Method + " web:" + c.Path
	}

	return c.Method + " " + c.Path
}

// Server is the fake. Create one with New.
type Server struct {
	tb  testing.TB
	srv *httptest.Server

	mu     sync.Mutex
	routes map[string]Response
	calls  []Call
}

// New starts a fake and stops it when the test ends.
func New(tb testing.TB) *Server {
	tb.Helper()
	s := &Server{tb: tb, routes: map[string]Response{}}
	s.srv = httptest.NewServer(http.HandlerFunc(s.handle))
	tb.Cleanup(s.srv.Close)

	return s
}

// APIURL is the value for GITHUB_API_URL.
func (s *Server) APIURL() string { return s.srv.URL + apiPrefix }

// ServerURL is the value for GITHUB_SERVER_URL.
func (s *Server) ServerURL() string { return s.srv.URL + webPrefix }

// Env returns the environment variables that point a client at the fake.
func (s *Server) Env() map[string]string {
	return map[string]string{
		"GITHUB_API_URL":    s.APIURL(),
		"GITHUB_SERVER_URL": s.ServerURL(),
		"GH_TOKEN":          TapToken,
		"GITHUB_TOKEN":      SourceToken,
	}
}

// On registers an API request. path is relative to GITHUB_API_URL, starts with
// a slash, and carries the query exactly as the client sends it.
func (s *Server) On(method, path string, resp Response) {
	s.add(method+" "+apiPrefix+path, resp)
}

// OnWeb registers a GET of a github.com path, such as an archive or a release
// download. The fake fails the test if the request carries credentials.
func (s *Server) OnWeb(path string, resp Response) {
	s.add("GET "+webPrefix+path, resp)
}

func (s *Server) add(key string, resp Response) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.routes[key] = resp
}

// Calls returns the requests received so far, in order.
func (s *Server) Calls() []Call {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]Call(nil), s.calls...)
}

// Log returns Calls formatted as strings.
func (s *Server) Log() []string {
	calls := s.Calls()
	log := make([]string, len(calls))
	for i, c := range calls {
		log[i] = c.String()
	}

	return log
}

func (s *Server) handle(w http.ResponseWriter, req *http.Request) {
	body, err := io.ReadAll(req.Body)
	if err != nil {
		s.tb.Errorf("githubtest: read request body: %v", err)
	}
	uri := req.URL.RequestURI()
	call := Call{Method: req.Method, Header: req.Header.Clone(), Body: body}
	switch {
	case strings.HasPrefix(uri, webPrefix+"/"):
		call.Web = true
		call.Path = strings.TrimPrefix(uri, webPrefix)
		if req.Header.Get("Authorization") != "" {
			s.tb.Errorf("githubtest: %s carries an Authorization header", call)
		}
	default:
		call.Path = strings.TrimPrefix(uri, apiPrefix)
	}

	s.mu.Lock()
	resp, ok := s.routes[req.Method+" "+uri]
	s.calls = append(s.calls, call)
	s.mu.Unlock()
	if !ok {
		s.tb.Errorf("githubtest: unexpected request %s", call)
		resp = Response{Status: http.StatusNotImplemented, Body: map[string]string{"message": "unexpected request"}}
	}

	for key, values := range resp.Header {
		for _, v := range values {
			w.Header().Add(key, v)
		}
	}
	var data []byte
	switch b := resp.Body.(type) {
	case nil:
	case string:
		data = []byte(b)
	case []byte:
		data = b
	default:
		if data, err = json.Marshal(b); err != nil {
			s.tb.Errorf("githubtest: encode response of %s: %v", call, err)
		}
	}
	status := resp.Status
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	if _, err := w.Write(data); err != nil {
		s.tb.Errorf("githubtest: write response of %s: %v", call, err)
	}
}

// NextPage returns the headers of a response whose next page is path on the
// API host.
func (s *Server) NextPage(path string) http.Header {
	return http.Header{"Link": {"<" + s.APIURL() + path + `>; rel="next"`}}
}

// Template returns a valid formula template for the project name.
func Template(name string) string {
	return `class Example < Formula
  desc "Example"
  homepage "https://msrl.dev/` + name + `"
  url "https://github.com/shields/` + name + `/archive/refs/tags/v@@VERSION@@.tar.gz"
  sha256 "@@SOURCE_SHA256@@"
  license "Apache-2.0"

  test { assert_equal "#{version} (@@REVISION@@)", shell_output("#{bin}/` + name + ` --version").strip }
end
`
}

// Rendered returns Template(name) as the release tools render it for tag at
// commit with the given archive.
func Rendered(name, tag, commit string, archive []byte) string {
	sum := sha256.Sum256(archive)

	return strings.NewReplacer(
		"@@VERSION@@", strings.TrimPrefix(tag, "v"),
		"@@REVISION@@", commit,
		"@@SOURCE_SHA256@@", hex.EncodeToString(sum[:]),
	).Replace(Template(name))
}

// Source serves what rendering the formula of project name at tag needs: the
// lightweight tag at commit, the template at that commit, and the archive.
func (s *Server) Source(name, tag, commit string, archive []byte) {
	repository := "/repos/shields/" + name
	object := map[string]string{"type": "commit", "sha": commit}
	ref := map[string]any{"ref": "refs/tags/" + tag, "object": object}
	s.On("GET", repository+"/git/ref/tags/"+tag, Response{Body: ref})
	s.On("GET", repository+"/contents/packaging/homebrew/formula.rb.in?ref="+commit, Response{Body: Template(name)})
	s.OnWeb("/shields/"+name+"/archive/refs/tags/"+tag+".tar.gz", Response{Body: archive})
}

// RenderedSource returns the identity and text of Rendered(name, tag, commit, archive).
func RenderedSource(name, tag, commit string, archive []byte) release.Source {
	sum := sha256.Sum256(archive)

	return release.Source{
		Name: name, Version: strings.TrimPrefix(tag, "v"), Revision: commit, SHA256: hex.EncodeToString(sum[:]),
		Formula: Rendered(name, tag, commit, archive),
	}
}

// Manifest returns a valid manifest of the bottles of source.
func Manifest(source release.Source) bottle.Manifest {
	m := bottle.Manifest{
		Name: source.Name, Version: source.Version, Revision: source.Revision, SourceSHA256: source.SHA256,
	}
	for i, tag := range bottle.Tags {
		m.Bottles = append(m.Bottles, bottle.Bottle{
			Tag: tag, Cellar: "any_skip_relocation", SHA256: strings.Repeat(string(rune('1'+i)), 64),
		})
	}

	return m
}

// BottleRelease is the tap release that the Bottle workflow publishes for a
// manifest, as the REST API returns it.
func BottleRelease(m bottle.Manifest, manifest []byte) bottle.Release {
	sum := sha256.Sum256(manifest)
	rel := bottle.Release{
		TagName: bottle.ReleaseTag(m.Name, m.Version), Immutable: true, Author: bottle.Account{Login: bottle.Publisher},
		Assets: []bottle.Asset{
			{Name: bottle.ManifestAsset, State: "uploaded", Digest: "sha256:" + hex.EncodeToString(sum[:])},
		},
	}
	for _, b := range m.Bottles {
		rel.Assets = append(rel.Assets, bottle.Asset{
			Name: bottle.File(m.Name, m.Version, b.Tag), State: "uploaded", Digest: "sha256:" + b.SHA256,
		})
	}

	return rel
}

// Bottles serves rel and manifest as the bottle release tag in tap.
func (s *Server) Bottles(tap, tag string, rel bottle.Release, manifest []byte) {
	s.On("GET", "/repos/"+tap+"/releases/tags/"+tag, Response{Body: rel})
	s.OnWeb("/"+tap+"/releases/download/"+tag+"/"+bottle.ManifestAsset, Response{Body: manifest})
}

// Bottled returns the formula that bump commits and guard expects for source
// with the bottles of m in tap. It panics on a source without a license line.
func Bottled(tap string, source release.Source, m bottle.Manifest) string {
	text, err := bottle.Formula(source, tap, m)
	if err != nil {
		panic(err)
	}

	return text
}
