package geo

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	maxGeoIPDownload  = 300 << 20
	sapicsCityV4Asset = "geolite2-city-ipv4.mmdb"
	sapicsCityV6Asset = "geolite2-city-ipv6.mmdb"
	sapicsASNAsset    = "geolite2-asn.mmdb"
)

// UpdateStatus is a snapshot of the background updater state.
type UpdateStatus struct {
	Enabled        bool
	Interval       time.Duration
	Source         string
	FallbackSource string
	LastChecked    time.Time
	LastSuccess    time.Time
	LastError      string
	CityVersion    string
	ASNVersion     string
}

type updateFile struct {
	URL    string `json:"url"`
	ETag   string `json:"etag,omitempty"`
	Size   int64  `json:"size,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
}

type updateManifest struct {
	Source    string     `json:"source"`
	UpdatedAt time.Time  `json:"updated_at"`
	CityV4    updateFile `json:"city_ipv4"`
	CityV6    updateFile `json:"city_ipv6"`
	ASN       updateFile `json:"asn"`
}

type headMeta struct {
	ETag string
	Size int64
}

// Updater periodically downloads GeoLite2 City/ASN databases from the
// sapics/ip-location-db release and asks the caller to reload the resolver.
type Updater struct {
	sourceURL    string
	fallbackURL  string
	destDir      string
	interval     time.Duration
	initialDelay time.Duration
	client       *http.Client
	logf         func(string, ...any)
	reload       func(Paths) error
	wake         chan struct{}

	checkMu sync.Mutex
	mu      sync.Mutex
	status  UpdateStatus
}

func normalizeUpdateSource(v string) string {
	return strings.TrimRight(strings.TrimSpace(v), "/")
}

// NewUpdater creates a GeoIP updater. interval <= 0 disables automatic checks.
func NewUpdater(sourceURL, fallbackURL, destDir string, interval time.Duration, logf func(string, ...any), reload func(Paths) error) *Updater {
	if logf == nil {
		logf = log.Default().Printf
	}
	source := normalizeUpdateSource(sourceURL)
	fallback := normalizeUpdateSource(fallbackURL)
	dest := strings.TrimSpace(destDir)
	return &Updater{
		sourceURL:    source,
		fallbackURL:  fallback,
		destDir:      dest,
		interval:     interval,
		initialDelay: 5 * time.Second,
		client:       &http.Client{},
		logf:         logf,
		reload:       reload,
		wake:         make(chan struct{}, 1),
		status: UpdateStatus{
			Enabled:        interval > 0 && source != "" && dest != "",
			Interval:       interval,
			Source:         source,
			FallbackSource: fallback,
		},
	}
}

// Configure updates the source, fallback source and check interval at runtime.
func (u *Updater) Configure(sourceURL, fallbackURL string, interval time.Duration) {
	if u == nil {
		return
	}
	source := normalizeUpdateSource(sourceURL)
	fallback := normalizeUpdateSource(fallbackURL)
	u.mu.Lock()
	u.sourceURL = source
	u.fallbackURL = fallback
	u.interval = interval
	u.status.Enabled = interval > 0 && source != "" && u.destDir != ""
	u.status.Interval = interval
	u.status.Source = source
	u.status.FallbackSource = fallback
	u.status.LastError = ""
	u.mu.Unlock()
	select {
	case u.wake <- struct{}{}:
	default:
	}
}

// Start launches the periodic check loop. The first check runs shortly after
// startup so a fresh container gets updated databases without blocking boot.
func (u *Updater) Start(ctx context.Context) {
	if u == nil {
		return
	}
	go func() {
		timer := time.NewTimer(time.Hour)
		if !timer.Stop() {
			<-timer.C
		}
		var timerC <-chan time.Time
		reset := func(d time.Duration) {
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(d)
			timerC = timer.C
		}
		stop := func() {
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timerC = nil
		}
		current := func() (bool, time.Duration) {
			u.mu.Lock()
			defer u.mu.Unlock()
			return u.status.Enabled, u.interval
		}
		if enabled, _ := current(); enabled {
			reset(u.initialDelay)
		}
		for {
			select {
			case <-ctx.Done():
				stop()
				return
			case <-u.wake:
				if enabled, _ := current(); enabled {
					reset(u.initialDelay)
				} else {
					stop()
				}
			case <-timerC:
				timerC = nil
				if enabled, _ := current(); !enabled {
					continue
				}
				if err := u.Check(ctx); err != nil {
					u.logf("geoip update: %v", err)
				}
				if enabled, interval := current(); enabled {
					if interval <= 0 {
						interval = time.Hour
					}
					reset(interval)
				} else {
					stop()
				}
			}
		}
	}()
}

// Status returns a copy of the updater state.
func (u *Updater) Status() UpdateStatus {
	if u == nil {
		return UpdateStatus{}
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.status
}

// Check performs one update check when automatic updates are enabled.
func (u *Updater) Check(ctx context.Context) error {
	if u == nil {
		return nil
	}
	u.mu.Lock()
	enabled := u.status.Enabled
	u.mu.Unlock()
	if !enabled {
		return nil
	}
	return u.check(ctx)
}

// CheckNow performs one update check regardless of the schedule.
func (u *Updater) CheckNow(ctx context.Context) error {
	if u == nil {
		return errors.New("geoip updater unavailable")
	}
	return u.check(ctx)
}

func (u *Updater) check(ctx context.Context) error {
	u.checkMu.Lock()
	defer u.checkMu.Unlock()
	u.mu.Lock()
	source := u.sourceURL
	fallback := u.fallbackURL
	destDir := u.destDir
	u.mu.Unlock()
	if destDir == "" || source == "" {
		return u.fail(errors.New("источник обновления GeoIP не настроен"))
	}

	now := time.Now().UTC()
	u.mu.Lock()
	u.status.LastChecked = now
	u.mu.Unlock()

	manifest, _ := readManifest(destDir)
	bases := []string{source}
	if fallback != "" && fallback != source {
		bases = append(bases, fallback)
	}

	type assetHeads struct {
		cityV4 headMeta
		cityV6 headMeta
		asn    headMeta
	}
	var base string
	var heads assetHeads
	var lastErr error
	for _, candidate := range bases {
		var current assetHeads
		current.cityV4, lastErr = headAsset(ctx, u.client, candidate+"/"+sapicsCityV4Asset)
		if lastErr != nil {
			continue
		}
		current.cityV6, lastErr = headAsset(ctx, u.client, candidate+"/"+sapicsCityV6Asset)
		if lastErr != nil {
			continue
		}
		current.asn, lastErr = headAsset(ctx, u.client, candidate+"/"+sapicsASNAsset)
		if lastErr != nil {
			continue
		}
		base = candidate
		heads = current
		break
	}
	if base == "" {
		return u.fail(fmt.Errorf("не удалось проверить обновления: %w", lastErr))
	}

	cityV4Target := CityV4Path(destDir)
	cityV6Target := CityV6Path(destDir)
	asnTarget := ASNPath(destDir)
	force := manifest.Source != base
	needCityV4 := force || needsUpdate(manifest.CityV4, heads.cityV4, cityV4Target)
	needCityV6 := force || needsUpdate(manifest.CityV6, heads.cityV6, cityV6Target)
	needASN := force || needsUpdate(manifest.ASN, heads.asn, asnTarget)
	if !needCityV4 && !needCityV6 && !needASN {
		u.success(manifest)
		return nil
	}
	if err := os.MkdirAll(destDir, 0o750); err != nil {
		return u.fail(fmt.Errorf("создать каталог автообновления: %w", err))
	}

	type pending struct {
		manifest string
		asset    string
		kind     string
		head     headMeta
		target   string
		tmp      string
		meta     updateFile
	}
	var jobs []pending
	if needCityV4 {
		jobs = append(jobs, pending{manifest: "city_ipv4", asset: sapicsCityV4Asset, kind: "city", head: heads.cityV4, target: cityV4Target})
	}
	if needCityV6 {
		jobs = append(jobs, pending{manifest: "city_ipv6", asset: sapicsCityV6Asset, kind: "city", head: heads.cityV6, target: cityV6Target})
	}
	if needASN {
		jobs = append(jobs, pending{manifest: "asn", asset: sapicsASNAsset, kind: "asn", head: heads.asn, target: asnTarget})
	}

	cleanup := func() {
		for _, job := range jobs {
			if job.tmp != "" {
				_ = os.Remove(job.tmp)
			}
		}
	}
	for i := range jobs {
		url := base + "/" + jobs[i].asset
		tmp, meta, err := downloadAsset(ctx, u.client, url, destDir, jobs[i].kind, jobs[i].head)
		if err != nil {
			cleanup()
			return u.fail(fmt.Errorf("скачать %s: %w", jobs[i].asset, err))
		}
		jobs[i].tmp = tmp
		jobs[i].meta = meta
	}

	for i := range jobs {
		if err := os.Chmod(jobs[i].tmp, 0o644); err != nil {
			cleanup()
			return u.fail(fmt.Errorf("права %s: %w", jobs[i].asset, err))
		}
		if err := os.Rename(jobs[i].tmp, jobs[i].target); err != nil {
			cleanup()
			return u.fail(fmt.Errorf("сохранить %s: %w", jobs[i].asset, err))
		}
		jobs[i].tmp = ""
	}

	if u.reload != nil {
		paths := Paths{CityV4: cityV4Target, CityV6: cityV6Target, ASN: asnTarget}
		if err := u.reload(paths); err != nil {
			return u.fail(fmt.Errorf("применить обновление: %w", err))
		}
	}

	next := manifest
	next.Source = base
	next.UpdatedAt = time.Now().UTC()
	for _, job := range jobs {
		switch job.manifest {
		case "city_ipv4":
			next.CityV4 = job.meta
		case "city_ipv6":
			next.CityV6 = job.meta
		case "asn":
			next.ASN = job.meta
		}
	}
	if err := writeManifest(destDir, next); err != nil {
		return u.fail(fmt.Errorf("записать манифест: %w", err))
	}
	u.success(next)
	u.logf("geoip update: applied %s (city4=%s city6=%s asn=%s)", base, shortVersion(next.CityV4), shortVersion(next.CityV6), shortVersion(next.ASN))
	return nil
}

func (u *Updater) fail(err error) error {
	u.mu.Lock()
	u.status.LastError = err.Error()
	u.mu.Unlock()
	return err
}

func (u *Updater) success(manifest updateManifest) {
	u.mu.Lock()
	u.status.LastSuccess = time.Now().UTC()
	u.status.LastError = ""
	u.status.CityVersion = cityVersion(manifest)
	u.status.ASNVersion = shortVersion(manifest.ASN)
	u.mu.Unlock()
}

func cityVersion(manifest updateManifest) string {
	v4 := shortVersion(manifest.CityV4)
	v6 := shortVersion(manifest.CityV6)
	switch {
	case v4 == "":
		return v6
	case v6 == "", v4 == v6:
		return v4
	default:
		return v4 + "+" + v6
	}
}

func shortVersion(file updateFile) string {
	v := strings.TrimSpace(file.SHA256)
	if v == "" {
		v = strings.Trim(strings.TrimSpace(file.ETag), `"`)
	}
	if len(v) > 12 {
		v = v[:12]
	}
	return v
}

func needsUpdate(existing updateFile, head headMeta, target string) bool {
	info, err := os.Stat(target)
	if err != nil || !info.Mode().IsRegular() {
		return true
	}
	if head.ETag != "" && existing.ETag != "" {
		return existing.ETag != head.ETag
	}
	if head.Size > 0 && existing.Size > 0 && info.Size() == head.Size && existing.Size == head.Size {
		return false
	}
	return true
}

func headAsset(ctx context.Context, client *http.Client, url string) (headMeta, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodHead, url, nil)
	if err != nil {
		return headMeta{}, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return headMeta{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return headMeta{}, fmt.Errorf("HEAD %s: %s", url, resp.Status)
	}
	meta := headMeta{
		ETag: strings.TrimSpace(resp.Header.Get("ETag")),
		Size: resp.ContentLength,
	}
	if meta.ETag == "" && meta.Size <= 0 {
		return headMeta{}, errors.New("сервер не сообщил ETag или размер файла")
	}
	return meta, nil
}

func downloadAsset(ctx context.Context, client *http.Client, url, dir, kind string, head headMeta) (string, updateFile, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		return "", updateFile{}, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", updateFile{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return "", updateFile{}, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	tmp, err := os.CreateTemp(dir, ".geoip-*.tmp")
	if err != nil {
		return "", updateFile{}, err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()

	h := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(resp.Body, maxGeoIPDownload+1))
	closeErr := tmp.Close()
	if copyErr != nil {
		return "", updateFile{}, copyErr
	}
	if closeErr != nil {
		return "", updateFile{}, closeErr
	}
	if n > maxGeoIPDownload {
		return "", updateFile{}, errors.New("файл больше 300 МиБ")
	}
	if head.Size > 0 && n != head.Size {
		return "", updateFile{}, fmt.Errorf("размер файла %d не совпадает с ожидаемым %d", n, head.Size)
	}
	if _, err := Validate(tmpPath, kind); err != nil {
		return "", updateFile{}, err
	}
	ok = true
	return tmpPath, updateFile{
		URL:    url,
		ETag:   head.ETag,
		Size:   n,
		SHA256: hex.EncodeToString(h.Sum(nil)),
	}, nil
}

func readManifest(dir string) (updateManifest, error) {
	var out updateManifest
	data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return updateManifest{}, err
	}
	return out, nil
}

func writeManifest(dir string, manifest updateManifest) error {
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".manifest-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Chmod(tmpPath, 0o644); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, filepath.Join(dir, "manifest.json")); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}
