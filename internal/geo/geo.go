// Package geo resolves IP addresses to country/ASN using MaxMind mmdb files.
package geo

import (
	"container/list"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/oschwald/maxminddb-golang"
)

const (
	cityFilename = "GeoLite2-City.mmdb"
	asnFilename  = "GeoLite2-ASN.mmdb"

	// DefaultBundledDir is where Docker images place the built-in databases.
	DefaultBundledDir = "/usr/share/telemt-ui/geoip"
)

// Info is resolved geolocation.
type Info struct {
	CountryCode string
	CountryName string
	ASN         int64
	Operator    string
	Latitude    *float64
	Longitude   *float64
	Local       bool
}

// DBStatus describes a geolocation database file.
type DBStatus struct {
	Loaded       bool
	Path         string
	Size         int64
	ModTime      time.Time
	DatabaseType string
}

// Status describes both geolocation databases.
type Status struct {
	City      DBStatus
	ASN       DBStatus
	Available bool
	BuildTime time.Time
}

// CityPath returns the path of an uploaded City database in dir.
func CityPath(dir string) string { return filepath.Join(dir, cityFilename) }

// ASNPath returns the path of an uploaded ASN database in dir.
func ASNPath(dir string) string { return filepath.Join(dir, asnFilename) }

// AutoDir returns the directory for databases downloaded by the updater.
func AutoDir(dir string) string { return filepath.Join(dir, "auto") }

// ResolvePaths selects databases in this order: manual upload, automatic
// update, explicit environment paths, then databases bundled into the image.
func ResolvePaths(dir, cityFallback, asnFallback, bundledDir string) (cityPath, asnPath string) {
	cityPath = strings.TrimSpace(cityFallback)
	asnPath = strings.TrimSpace(asnFallback)
	if dir = strings.TrimSpace(dir); dir != "" {
		autoDir := AutoDir(dir)
		for _, candidate := range []string{CityPath(autoDir), CityPath(dir)} {
			if regularFile(candidate) {
				cityPath = candidate
			}
		}
		for _, candidate := range []string{ASNPath(autoDir), ASNPath(dir)} {
			if regularFile(candidate) {
				asnPath = candidate
			}
		}
	}
	if bundledDir = strings.TrimSpace(bundledDir); bundledDir != "" {
		if cityPath == "" || !regularFile(cityPath) {
			if p := CityPath(bundledDir); regularFile(p) {
				cityPath = p
			}
		}
		if asnPath == "" || !regularFile(asnPath) {
			if p := ASNPath(bundledDir); regularFile(p) {
				asnPath = p
			}
		}
	}
	return cityPath, asnPath
}

func regularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// Validate checks that path is a readable MaxMind database of the expected kind.
func Validate(path, kind string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("пустой путь к базе")
	}
	db, err := maxminddb.Open(path)
	if err != nil {
		return "", fmt.Errorf("файл не является корректной mmdb-базой: %w", err)
	}
	defer db.Close()
	dbType := strings.TrimSpace(db.Metadata.DatabaseType)
	lower := strings.ToLower(dbType)
	switch kind {
	case "city":
		if !strings.Contains(lower, "city") {
			if dbType == "" {
				return "", errors.New("ожидается база City (GeoLite2-City), тип базы не указан")
			}
			return "", fmt.Errorf("ожидается база City (GeoLite2-City), получена %q", dbType)
		}
	case "asn":
		if !strings.Contains(lower, "asn") {
			if dbType == "" {
				return "", errors.New("ожидается база ASN (GeoLite2-ASN), тип базы не указан")
			}
			return "", fmt.Errorf("ожидается база ASN (GeoLite2-ASN), получена %q", dbType)
		}
	default:
		return "", fmt.Errorf("неизвестный тип базы %q", kind)
	}
	return dbType, nil
}

// Resolver reads GeoLite2 databases and caches results.
type Resolver struct {
	dbMu      sync.RWMutex
	city      *maxminddb.Reader
	asn       *maxminddb.Reader
	cityPath  string
	asnPath   string
	buildTime time.Time

	mu       sync.Mutex
	cache    map[string]*list.Element
	lru      *list.List
	capacity int
}

type cacheEntry struct {
	ip   string
	info Info
}

// New opens the databases. Missing files are allowed; invalid files are logged.
func New(cityPath, asnPath string, logf func(string, ...any)) *Resolver {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	r := &Resolver{
		cache:    make(map[string]*list.Element),
		lru:      list.New(),
		capacity: 20000,
	}
	r.dbMu.Lock()
	r.cityPath = strings.TrimSpace(cityPath)
	r.asnPath = strings.TrimSpace(asnPath)
	r.city = openDB(r.cityPath, "GeoLite2-City", logf)
	r.asn = openDB(r.asnPath, "GeoLite2-ASN", logf)
	if r.city != nil || r.asn != nil {
		r.buildTime = time.Now().UTC()
	}
	r.dbMu.Unlock()
	return r
}

// Reload atomically replaces both databases and clears the lookup cache.
// On error the previous databases stay active.
func (r *Resolver) Reload(cityPath, asnPath string) error {
	if r == nil {
		return errors.New("geo: nil resolver")
	}
	cityPath = strings.TrimSpace(cityPath)
	asnPath = strings.TrimSpace(asnPath)

	newCity, err := openDBStrict(cityPath, "GeoLite2-City")
	if err != nil {
		return err
	}
	newASN, err := openDBStrict(asnPath, "GeoLite2-ASN")
	if err != nil {
		if newCity != nil {
			_ = newCity.Close()
		}
		return err
	}

	r.dbMu.Lock()
	oldCity, oldASN := r.city, r.asn
	r.city, r.asn = newCity, newASN
	r.cityPath, r.asnPath = cityPath, asnPath
	if newCity != nil || newASN != nil {
		r.buildTime = time.Now().UTC()
	} else {
		r.buildTime = time.Time{}
	}
	r.clearCacheLocked()
	r.dbMu.Unlock()

	if oldCity != nil {
		_ = oldCity.Close()
	}
	if oldASN != nil {
		_ = oldASN.Close()
	}
	return nil
}

func openDBStrict(path, label string) (*maxminddb.Reader, error) {
	if path == "" {
		return nil, nil
	}
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("%s: %w", label, err)
	}
	db, err := maxminddb.Open(path)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", label, err)
	}
	return db, nil
}

func openDB(path, label string, logf func(string, ...any)) *maxminddb.Reader {
	if path == "" {
		return nil
	}
	if _, err := os.Stat(path); err != nil {
		logf("geo: %s не найден (%s), гео недоступно", label, path)
		return nil
	}
	db, err := maxminddb.Open(path)
	if err != nil {
		logf("geo: не удалось открыть %s (%s): %v", label, path, err)
		return nil
	}
	return db
}

// Available reports whether at least one database is loaded.
func (r *Resolver) Available() bool {
	if r == nil {
		return false
	}
	r.dbMu.RLock()
	defer r.dbMu.RUnlock()
	return r.city != nil || r.asn != nil
}

// BuildTime returns the load timestamp.
func (r *Resolver) BuildTime() time.Time {
	if r == nil {
		return time.Time{}
	}
	r.dbMu.RLock()
	defer r.dbMu.RUnlock()
	return r.buildTime
}

// Status returns details about the currently configured databases.
func (r *Resolver) Status() Status {
	if r == nil {
		return Status{}
	}
	r.dbMu.RLock()
	defer r.dbMu.RUnlock()
	out := Status{
		City:      dbStatus(r.cityPath, r.city),
		ASN:       dbStatus(r.asnPath, r.asn),
		Available: r.city != nil || r.asn != nil,
		BuildTime: r.buildTime,
	}
	return out
}

func dbStatus(path string, db *maxminddb.Reader) DBStatus {
	out := DBStatus{Path: path}
	if path != "" {
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			out.Size = info.Size()
			out.ModTime = info.ModTime().UTC()
		}
	}
	if db != nil {
		out.Loaded = true
		out.DatabaseType = db.Metadata.DatabaseType
	}
	return out
}

// Close closes the databases.
func (r *Resolver) Close() error {
	if r == nil {
		return nil
	}
	r.dbMu.Lock()
	city, asn := r.city, r.asn
	r.city, r.asn = nil, nil
	r.buildTime = time.Time{}
	r.clearCacheLocked()
	r.dbMu.Unlock()

	var err error
	if city != nil {
		err = city.Close()
	}
	if asn != nil {
		if e := asn.Close(); e != nil && err == nil {
			err = e
		}
	}
	return err
}

// Lookup resolves an IP. Private/loopback addresses are marked local.
func (r *Resolver) Lookup(ipStr string) Info {
	addr, err := netip.ParseAddr(ipStr)
	if err != nil {
		return Info{}
	}
	if addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsUnspecified() {
		return Info{CountryCode: "local", CountryName: "Локальный", Local: true}
	}
	if r == nil {
		return Info{}
	}
	r.dbMu.RLock()
	defer r.dbMu.RUnlock()
	if r.city == nil && r.asn == nil {
		return Info{}
	}
	if cached, ok := r.getCache(ipStr); ok {
		return cached
	}
	info := r.lookupUncachedLocked(addr)
	r.putCache(ipStr, info)
	return info
}

func (r *Resolver) lookupUncachedLocked(addr netip.Addr) Info {
	var out Info
	ip := net.IP(addr.AsSlice())
	if r.city != nil {
		var rec struct {
			Country struct {
				ISOCode string            `maxminddb:"iso_code"`
				Names   map[string]string `maxminddb:"names"`
			} `maxminddb:"country"`
			Location struct {
				Latitude  float64 `maxminddb:"latitude"`
				Longitude float64 `maxminddb:"longitude"`
			} `maxminddb:"location"`
		}
		if err := r.city.Lookup(ip, &rec); err == nil {
			out.CountryCode = rec.Country.ISOCode
			out.CountryName = rec.Country.Names["ru"]
			if out.CountryName == "" {
				out.CountryName = rec.Country.Names["en"]
			}
			if rec.Location.Latitude != 0 || rec.Location.Longitude != 0 {
				lat, lon := rec.Location.Latitude, rec.Location.Longitude
				out.Latitude = &lat
				out.Longitude = &lon
			}
		}
	}
	if r.asn != nil {
		var rec struct {
			Number uint   `maxminddb:"autonomous_system_number"`
			Org    string `maxminddb:"autonomous_system_organization"`
		}
		if err := r.asn.Lookup(ip, &rec); err == nil {
			out.ASN = int64(rec.Number)
			out.Operator = rec.Org
		}
	}
	return out
}

func (r *Resolver) clearCacheLocked() {
	r.mu.Lock()
	r.cache = make(map[string]*list.Element)
	r.lru.Init()
	r.mu.Unlock()
}

func (r *Resolver) getCache(ip string) (Info, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if el, ok := r.cache[ip]; ok {
		r.lru.MoveToFront(el)
		return el.Value.(*cacheEntry).info, true
	}
	return Info{}, false
}

func (r *Resolver) putCache(ip string, info Info) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if el, ok := r.cache[ip]; ok {
		el.Value.(*cacheEntry).info = info
		r.lru.MoveToFront(el)
		return
	}
	el := r.lru.PushFront(&cacheEntry{ip: ip, info: info})
	r.cache[ip] = el
	if r.lru.Len() > r.capacity {
		last := r.lru.Back()
		if last != nil {
			r.lru.Remove(last)
			delete(r.cache, last.Value.(*cacheEntry).ip)
		}
	}
}
