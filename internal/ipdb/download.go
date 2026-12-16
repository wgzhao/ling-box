package ipdb

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Sources are the download URLs tried in order until one succeeds.
// All sources serve metowolf/qqwry.ipdb (standard edition with 8 structured
// fields). China domestic mirrors are tried first (starting with Alibaba
// Cloud's npmmirror registry tarball), followed by China-friendly CDN nodes
// and official international CDNs.
// Upstream project: https://github.com/metowolf/qqwry.ipdb (standard edition).
var Sources = []string{
	// China domestic / China-friendly mirrors
	"https://registry.npmmirror.com/qqwry.ipdb/latest",
	"https://fastly.jsdelivr.net/npm/qqwry.ipdb/qqwry.ipdb",
	// Official / international CDNs
	"https://cdn.jsdelivr.net/npm/qqwry.ipdb/qqwry.ipdb",
	"https://unpkg.com/qqwry.ipdb/qqwry.ipdb",
}

// DefaultPath returns the default database location under the platform
// cache directory:
//
//	macOS:   ~/Library/Caches/ling-box/qqwry.ipdb
//	Linux:   ~/.cache/ling-box/qqwry.ipdb (or $XDG_CACHE_HOME/ling-box)
//	Windows: %LocalAppData%\ling-box\qqwry.ipdb
//
// If the platform cache directory is unavailable, the config directory
// (e.g. ~/.config, ~/Library/Application Support, %AppData%) is used,
// falling back to the user's home directory.
func DefaultPath() (string, error) {
	dir, err := defaultDir(os.UserCacheDir, os.UserConfigDir, os.UserHomeDir)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "ling-box", "qqwry.ipdb"), nil
}

// defaultDir picks the directory for cached databases, trying the platform
// cache directory, then the config directory, then the user's home.
func defaultDir(cacheDir, configDir, homeDir func() (string, error)) (string, error) {
	for _, dir := range []func() (string, error){cacheDir, configDir} {
		if d, err := dir(); err == nil {
			return d, nil
		}
	}
	return homeDir()
}

func defaultHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 10 * time.Minute,
		Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment,
			DialContext: (&net.Dialer{
				Timeout:   10 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 15 * time.Second,
		},
	}
}

// Ensure makes sure a database exists at path, downloading it from Sources
// if it is missing or force is true. The download is atomic: the file is
// written to a temporary name, validated, then renamed into place. If
// progress is non-nil, a notice is reported before and after the download;
// with interactive set, percentage steps are reported in between.
func Ensure(path string, force bool, client *http.Client, progress io.Writer, interactive bool) (bool, error) {
	if !force {
		if _, err := os.Stat(path); err == nil {
			return false, nil
		}
	}
	if client == nil {
		client = defaultHTTPClient()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, fmt.Errorf("create cache directory: %w", err)
	}
	errs := make([]error, 0, len(Sources))
	for _, url := range Sources {
		if err := download(client, url, path, progress, interactive); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", url, err))
			continue
		}
		return true, nil
	}
	return false, fmt.Errorf("download qqwry.ipdb failed: %w", errors.Join(errs...))
}

func download(client *http.Client, url, path string, progress io.Writer, interactive bool) error {
	isTarball := strings.HasSuffix(url, ".tgz") || strings.HasSuffix(url, ".tar.gz")
	if strings.HasSuffix(url, "/latest") {
		tarballURL, err := resolveNPMTarball(client, url)
		if err != nil {
			return err
		}
		url = tarballURL
		isTarball = true
	}

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "ling-box")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("http status %s", resp.Status)
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), ".qqwry-*.ipdb")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() {
		tmp.Close()
		os.Remove(tmpName)
	}()
	if progress != nil {
		fmt.Fprintf(progress, "downloading qqwry.ipdb from %s\n", url)
	}

	src := io.Reader(resp.Body)
	if progress != nil && interactive {
		src = io.TeeReader(resp.Body, &progressWriter{out: progress, total: resp.ContentLength})
	}

	var written int64
	if isTarball {
		written, err = extractIPDBFromTarball(src, tmp)
	} else {
		written, err = io.Copy(tmp, src)
	}
	if err != nil {
		return fmt.Errorf("write: %w", err)
	}
	if progress != nil {
		if interactive {
			fmt.Fprintln(progress)
		}
		fmt.Fprintf(progress, "downloaded qqwry.ipdb (%s) to %s\n", humanSize(written), path)
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	// validate before the file replaces an existing database
	if _, err := Open(tmpName); err != nil {
		return fmt.Errorf("invalid database: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	return nil
}

// resolveNPMTarball fetches an npm registry package version document
// (e.g. https://registry.npmmirror.com/qqwry.ipdb/latest) and returns
// its dist.tarball download URL.
func resolveNPMTarball(client *http.Client, metaURL string) (string, error) {
	req, err := http.NewRequest(http.MethodGet, metaURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "ling-box")
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("http status %s", resp.Status)
	}
	var doc struct {
		Dist struct {
			Tarball string `json:"tarball"`
		} `json:"dist"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&doc); err != nil {
		return "", fmt.Errorf("decode npm metadata: %w", err)
	}
	if doc.Dist.Tarball == "" {
		return "", fmt.Errorf("npm metadata missing dist.tarball")
	}
	return doc.Dist.Tarball, nil
}

// extractIPDBFromTarball streams a gzipped tar archive and copies the
// qqwry.ipdb entry into dst.
func extractIPDBFromTarball(r io.Reader, dst io.Writer) (int64, error) {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return 0, fmt.Errorf("gzip reader: %w", err)
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return 0, fmt.Errorf("qqwry.ipdb not found in tarball")
		}
		if err != nil {
			return 0, fmt.Errorf("tar reader: %w", err)
		}
		if hdr.Typeflag == tar.TypeReg && filepath.Base(hdr.Name) == "qqwry.ipdb" {
			return io.Copy(dst, tr)
		}
	}
}

// humanSize renders a byte count in human-readable units (e.g. "40.6 MiB").
func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

// progressWriter reports download progress to out in 10% steps.
type progressWriter struct {
	out      io.Writer
	total    int64
	done     int64
	reported int64
}

func (w *progressWriter) Write(p []byte) (int, error) {
	w.done += int64(len(p))
	if w.total > 0 {
		pct := w.done * 100 / w.total
		if pct >= w.reported+10 {
			w.reported = pct - pct%10
			fmt.Fprintf(w.out, "...%d%%", w.reported)
		}
	}
	return len(p), nil
}
