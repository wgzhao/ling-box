package ipdb

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func buildTarball(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, content := range files {
		hdr := &tar.Header{
			Name:     name,
			Mode:     0o644,
			Size:     int64(len(content)),
			Typeflag: tar.TypeReg,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatalf("tar header %s: %v", name, err)
		}
		if _, err := tw.Write(content); err != nil {
			t.Fatalf("tar write %s: %v", name, err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("tar close: %v", err)
	}
	if err := gz.Close(); err != nil {
		t.Fatalf("gzip close: %v", err)
	}
	return buf.Bytes()
}

// testClient returns an in-memory HTTP client serving fixture on /good
// and 404 on /bad, counting requests without binding a network socket.
func testClient(fixture []byte) (*http.Client, *int) {
	hits := 0
	client := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			hits++
			if r.URL.Path == "/bad" {
				return &http.Response{
					StatusCode: http.StatusNotFound,
					Status:     "404 Not Found",
					Body:       io.NopCloser(strings.NewReader("not found")),
					Header:     make(http.Header),
				}, nil
			}
			return &http.Response{
				StatusCode:    http.StatusOK,
				Status:        "200 OK",
				ContentLength: int64(len(fixture)),
				Body:          io.NopCloser(bytes.NewReader(fixture)),
				Header:        make(http.Header),
			}, nil
		}),
	}
	return client, &hits
}

func setSources(t *testing.T, urls []string) {
	t.Helper()
	orig := Sources
	Sources = urls
	t.Cleanup(func() { Sources = orig })
}

func sampleFixture(t *testing.T) []byte {
	t.Helper()
	return buildIPDB(t, ipVersionV4|ipVersionV6, standardFields, map[string]int{"CN": 0}, []fixturePrefix{
		{cidr: "1.2.3.0/24", values: []string{"中国", "广东", "深圳", "", "", "电信", "CN", "AP"}},
	})
}

func TestEnsureDownloads(t *testing.T) {
	fixture := sampleFixture(t)
	client, hits := testClient(fixture)
	setSources(t, []string{"http://mirror.test/bad", "http://mirror.test/good"})

	path := filepath.Join(t.TempDir(), "qqwry.ipdb")
	var progress bytes.Buffer
	downloaded, err := Ensure(path, false, client, &progress, true)
	if err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	if !downloaded {
		t.Error("Ensure: expected a download")
	}
	if *hits != 2 {
		t.Errorf("server hits = %d, want 2", *hits)
	}
	for _, want := range []string{"downloading qqwry.ipdb", "downloaded qqwry.ipdb", path} {
		if !strings.Contains(progress.String(), want) {
			t.Errorf("progress output %q missing %q", progress.String(), want)
		}
	}
	if !strings.Contains(progress.String(), "%") {
		t.Errorf("interactive progress output %q missing percentage steps", progress.String())
	}

	db, err := Open(path)
	if err != nil {
		t.Fatalf("Open(downloaded): %v", err)
	}
	if rec, err := db.QueryStr("1.2.3.4"); err != nil || rec.Location() != "中国 广东 深圳 电信" {
		t.Errorf("QueryStr on downloaded db = %q, %v", rec.Location(), err)
	}

	// Second call skips download when file exists.
	downloaded, err = Ensure(path, false, client, nil, false)
	if err != nil || downloaded {
		t.Errorf("Ensure(existing) = %v, %v; want false, nil", downloaded, err)
	}
	if *hits != 2 {
		t.Errorf("server hits after Ensure(existing) = %d, want 2", *hits)
	}

	// Force re-downloads.
	downloaded, err = Ensure(path, true, client, nil, false)
	if err != nil || !downloaded {
		t.Errorf("Ensure(force) = %v, %v; want true, nil", downloaded, err)
	}
	if *hits != 4 {
		t.Errorf("server hits after Ensure(force) = %d, want 4", *hits)
	}
}

func TestEnsureDownloadsFromNPMTarball(t *testing.T) {
	fixture := sampleFixture(t)
	tgz := buildTarball(t, map[string][]byte{
		"package/package.json": []byte(`{"name":"qqwry.ipdb"}`),
		"package/qqwry.ipdb":   fixture,
	})
	metaJSON := `{"name":"qqwry.ipdb","version":"2026.12.9","dist":{"tarball":"http://npmmirror.test/qqwry.ipdb/-/qqwry.ipdb-2026.12.9.tgz"}}`

	hits := 0
	client := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			hits++
			switch r.URL.Path {
			case "/qqwry.ipdb/latest":
				return &http.Response{
					StatusCode:    http.StatusOK,
					Status:        "200 OK",
					ContentLength: int64(len(metaJSON)),
					Body:          io.NopCloser(strings.NewReader(metaJSON)),
					Header:        make(http.Header),
				}, nil
			case "/qqwry.ipdb/-/qqwry.ipdb-2026.12.9.tgz":
				return &http.Response{
					StatusCode:    http.StatusOK,
					Status:        "200 OK",
					ContentLength: int64(len(tgz)),
					Body:          io.NopCloser(bytes.NewReader(tgz)),
					Header:        make(http.Header),
				}, nil
			default:
				return &http.Response{
					StatusCode: http.StatusNotFound,
					Status:     "404 Not Found",
					Body:       io.NopCloser(strings.NewReader("not found")),
					Header:     make(http.Header),
				}, nil
			}
		}),
	}
	setSources(t, []string{"http://npmmirror.test/qqwry.ipdb/latest"})

	path := filepath.Join(t.TempDir(), "qqwry.ipdb")
	var progress bytes.Buffer
	downloaded, err := Ensure(path, false, client, &progress, true)
	if err != nil {
		t.Fatalf("Ensure(npm tarball): %v", err)
	}
	if !downloaded {
		t.Error("Ensure: expected a download")
	}
	if hits != 2 {
		t.Errorf("server hits = %d, want 2 (metadata + tarball)", hits)
	}
	if !strings.Contains(progress.String(), "qqwry.ipdb-2026.12.9.tgz") {
		t.Errorf("progress output %q missing tarball URL", progress.String())
	}

	db, err := Open(path)
	if err != nil {
		t.Fatalf("Open(extracted): %v", err)
	}
	if rec, err := db.QueryStr("1.2.3.4"); err != nil || rec.Location() != "中国 广东 深圳 电信" {
		t.Errorf("QueryStr on extracted db = %q, %v", rec.Location(), err)
	}
}

func TestEnsureTarballMissingIPDBFallsBack(t *testing.T) {
	fixture := sampleFixture(t)
	badTgz := buildTarball(t, map[string][]byte{
		"package/README.md": []byte("no database here"),
	})
	metaJSON := `{"dist":{"tarball":"http://npmmirror.test/bad.tgz"}}`

	client := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			switch r.URL.Path {
			case "/qqwry.ipdb/latest":
				return &http.Response{
					StatusCode: http.StatusOK,
					Status:     "200 OK",
					Body:       io.NopCloser(strings.NewReader(metaJSON)),
					Header:     make(http.Header),
				}, nil
			case "/bad.tgz":
				return &http.Response{
					StatusCode: http.StatusOK,
					Status:     "200 OK",
					Body:       io.NopCloser(bytes.NewReader(badTgz)),
					Header:     make(http.Header),
				}, nil
			case "/fallback.ipdb":
				return &http.Response{
					StatusCode: http.StatusOK,
					Status:     "200 OK",
					Body:       io.NopCloser(bytes.NewReader(fixture)),
					Header:     make(http.Header),
				}, nil
			default:
				return &http.Response{
					StatusCode: http.StatusNotFound,
					Status:     "404 Not Found",
					Body:       io.NopCloser(strings.NewReader("not found")),
					Header:     make(http.Header),
				}, nil
			}
		}),
	}
	setSources(t, []string{
		"http://npmmirror.test/qqwry.ipdb/latest",
		"http://mirror.test/fallback.ipdb",
	})

	path := filepath.Join(t.TempDir(), "qqwry.ipdb")
	if _, err := Ensure(path, false, client, nil, false); err != nil {
		t.Fatalf("Ensure(fallback): %v", err)
	}
	if _, err := Open(path); err != nil {
		t.Fatalf("Open(fallback): %v", err)
	}
}

func TestEnsureProgressNonInteractive(t *testing.T) {
	fixture := sampleFixture(t)
	client, _ := testClient(fixture)
	setSources(t, []string{"http://mirror.test/good"})

	var progress bytes.Buffer
	if _, err := Ensure(filepath.Join(t.TempDir(), "qqwry.ipdb"), false, client, &progress, false); err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	if !strings.Contains(progress.String(), "downloaded qqwry.ipdb") {
		t.Errorf("progress output %q missing completion notice", progress.String())
	}
	if strings.Contains(progress.String(), "%") {
		t.Errorf("non-interactive progress output %q contains percentage steps", progress.String())
	}
}

func TestEnsureAllSourcesFail(t *testing.T) {
	client, _ := testClient(nil)
	setSources(t, []string{"http://mirror.test/bad"})

	path := filepath.Join(t.TempDir(), "qqwry.ipdb")
	downloaded, err := Ensure(path, false, client, nil, false)
	if err == nil {
		t.Fatal("Ensure: expected error, got nil")
	}
	if downloaded {
		t.Error("Ensure: expected no download")
	}
	if !strings.Contains(err.Error(), "http://mirror.test/bad") {
		t.Errorf("error %q does not mention the source URL", err)
	}
	if _, statErr := os.Stat(path); !errors.Is(statErr, os.ErrNotExist) {
		t.Error("failed download left a file behind")
	}
}

func TestEnsureRejectsGarbage(t *testing.T) {
	fixture := sampleFixture(t)
	client, _ := testClient([]byte("not an ipdb file"))
	setSources(t, []string{"http://mirror.test/good"})

	path := filepath.Join(t.TempDir(), "qqwry.ipdb")
	if err := os.WriteFile(path, fixture, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Ensure(path, true, client, nil, false); err == nil {
		t.Fatal("Ensure: expected error for garbage download, got nil")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, fixture) {
		t.Error("existing database was clobbered by a failed update")
	}
}

func TestDefaultPath(t *testing.T) {
	path, err := DefaultPath()
	if err != nil {
		t.Fatalf("DefaultPath: %v", err)
	}
	if !strings.HasSuffix(path, filepath.Join("ling-box", "qqwry.ipdb")) {
		t.Errorf("DefaultPath() = %q, want suffix %q", path, filepath.Join("ling-box", "qqwry.ipdb"))
	}
}

func TestDefaultDirFallback(t *testing.T) {
	fail := func() (string, error) { return "", errors.New("unavailable") }
	ok := func(d string) func() (string, error) {
		return func() (string, error) { return d, nil }
	}
	tests := []struct {
		name    string
		cache   func() (string, error)
		config  func() (string, error)
		home    func() (string, error)
		want    string
		wantErr bool
	}{
		{name: "cache dir first", cache: ok("/cache"), config: ok("/config"), home: ok("/home"), want: "/cache"},
		{name: "config dir fallback", cache: fail, config: ok("/config"), home: ok("/home"), want: "/config"},
		{name: "home fallback", cache: fail, config: fail, home: ok("/home"), want: "/home"},
		{name: "all unavailable", cache: fail, config: fail, home: fail, wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := defaultDir(tc.cache, tc.config, tc.home)
			if tc.wantErr {
				if err == nil {
					t.Fatal("defaultDir: expected error, got nil")
				}
				return
			}
			if err != nil || got != tc.want {
				t.Errorf("defaultDir() = %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}
