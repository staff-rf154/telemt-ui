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
	cityFilename   = "GeoLite2-City.mmdb"
	cityV4Filename = "GeoLite2-City-IPv4.mmdb"
	cityV6Filename = "GeoLite2-City-IPv6.mmdb"
	asnFilename    = "GeoLite2-ASN.mmdb"

	// DefaultBundledDir is where Docker images place the built-in databases.
	DefaultBundledDir = "/usr/share/telemt-ui/geoip"
)

// Info is resolved geolocation.
type Info struct {
	CountryCode string
	CountryName string
	City        string
	ASN         int64
	Operator    string
	Latitude    *float64
	Longitude   *float64
	Local       bool
}

var (
	novosibirskPrefixes = []netip.Prefix{
		netip.MustParsePrefix("10.54.0.0/16"),
		netip.MustParsePrefix("172.54.0.0/16"),
	}
	novosibirskLat = 55.0084
	novosibirskLon = 82.9357
)

func isNovosibirskLocal(addr netip.Addr) bool {
	for _, prefix := range novosibirskPrefixes {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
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

// Paths contains the mmdb files selected for the resolver. City is a combined
// City database; CityV4/CityV6 are separate databases used by sapics releases.
type Paths struct {
	City   string
	CityV4 string
	CityV6 string
	ASN    string
}

// CityPath returns the path of a combined City database in dir.
func CityPath(dir string) string { return filepath.Join(dir, cityFilename) }

// CityV4Path returns the path of an IPv4-only City database in dir.
func CityV4Path(dir string) string { return filepath.Join(dir, cityV4Filename) }

// CityV6Path returns the path of an IPv6-only City database in dir.
func CityV6Path(dir string) string { return filepath.Join(dir, cityV6Filename) }

// ASNPath returns the path of an ASN database in dir.
func ASNPath(dir string) string { return filepath.Join(dir, asnFilename) }

// AutoDir returns the directory for databases downloaded by the updater.
func AutoDir(dir string) string { return filepath.Join(dir, "auto") }

// ResolvePaths selects databases in this order: manual upload, automatic
// update, explicit environment paths, then databases bundled into the image.
func ResolvePaths(dir, cityFallback, asnFallback, bundledDir string) Paths {
	var out Paths
	dir = strings.TrimSpace(dir)
	bundledDir = strings.TrimSpace(bundledDir)

	if dir != "" {
		if p := CityPath(dir); regularFile(p) {
			out.City = p
		} else {
			autoDir := AutoDir(dir)
			v4, v6 := CityV4Path(autoDir), CityV6Path(autoDir)
			if regularFile(v4) && regularFile(v6) {
				out.CityV4, out.CityV6 = v4, v6
			} else if p := CityPath(autoDir); regularFile(p) {
				out.City = p
			}
		}
		for _, candidate := range []string{ASNPath(dir), ASNPath(AutoDir(dir))} {
			if regularFile(candidate) {
				out.ASN = candidate
				break
			}
		}
	}

	if out.City == "" && out.CityV4 == "" {
		if p := strings.TrimSpace(cityFallback); p != "" && regularFile(p) {
			out.City = p
		}
	}
	if out.ASN == "" {
		if p := strings.TrimSpace(asnFallback); p != "" && regularFile(p) {
			out.ASN = p
		}
	}

	if bundledDir != "" {
		if out.City == "" && out.CityV4 == "" {
			v4, v6 := CityV4Path(bundledDir), CityV6Path(bundledDir)
			if regularFile(v4) && regularFile(v6) {
				out.CityV4, out.CityV6 = v4, v6
			} else if p := CityPath(bundledDir); regularFile(p) {
				out.City = p
			}
		}
		if out.ASN == "" {
			if p := ASNPath(bundledDir); regularFile(p) {
				out.ASN = p
			}
		}
	}
	return out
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
				return "", errors.New("ожидается база City (GeoLite2-City или sapics city ipv4/ipv6), тип базы не указан")
			}
			return "", fmt.Errorf("ожидается база City (GeoLite2-City или sapics city ipv4/ipv6), получена %q", dbType)
		}
	case "asn":
		if !strings.Contains(lower, "asn") {
			if dbType == "" {
				return "", errors.New("ожидается база ASN (GeoLite2-ASN или sapics ASN), тип базы не указан")
			}
			return "", fmt.Errorf("ожидается база ASN (GeoLite2-ASN или sapics ASN), получена %q", dbType)
		}
	default:
		return "", fmt.Errorf("неизвестный тип базы %q", kind)
	}
	return dbType, nil
}

// Resolver reads GeoLite2/sapics databases and caches results.
type Resolver struct {
	dbMu       sync.RWMutex
	city       *maxminddb.Reader
	cityV4     *maxminddb.Reader
	cityV6     *maxminddb.Reader
	asn        *maxminddb.Reader
	cityPath   string
	cityV4Path string
	cityV6Path string
	asnPath    string
	buildTime  time.Time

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
func New(paths Paths, logf func(string, ...any)) *Resolver {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	r := &Resolver{
		cache:    make(map[string]*list.Element),
		lru:      list.New(),
		capacity: 20000,
	}
	r.dbMu.Lock()
	r.cityPath = strings.TrimSpace(paths.City)
	r.cityV4Path = strings.TrimSpace(paths.CityV4)
	r.cityV6Path = strings.TrimSpace(paths.CityV6)
	r.asnPath = strings.TrimSpace(paths.ASN)
	r.city = openDB(r.cityPath, "GeoLite2-City", logf)
	r.cityV4 = openDB(r.cityV4Path, "GeoLite2-City-IPv4", logf)
	r.cityV6 = openDB(r.cityV6Path, "GeoLite2-City-IPv6", logf)
	r.asn = openDB(r.asnPath, "GeoLite2-ASN", logf)
	if r.city != nil || r.cityV4 != nil || r.cityV6 != nil || r.asn != nil {
		r.buildTime = time.Now().UTC()
	}
	r.dbMu.Unlock()
	return r
}

func closeReader(db *maxminddb.Reader) error {
	if db == nil {
		return nil
	}
	return db.Close()
}

func closeReaders(readers ...*maxminddb.Reader) error {
	var err error
	for _, db := range readers {
		if e := closeReader(db); e != nil && err == nil {
			err = e
		}
	}
	return err
}

// Reload atomically replaces all databases and clears the lookup cache.
// On error the previous databases stay active.
func (r *Resolver) Reload(paths Paths) error {
	if r == nil {
		return errors.New("geo: nil resolver")
	}
	paths.City = strings.TrimSpace(paths.City)
	paths.CityV4 = strings.TrimSpace(paths.CityV4)
	paths.CityV6 = strings.TrimSpace(paths.CityV6)
	paths.ASN = strings.TrimSpace(paths.ASN)

	newCity, err := openDBStrict(paths.City, "GeoLite2-City")
	if err != nil {
		return err
	}
	newCityV4, err := openDBStrict(paths.CityV4, "GeoLite2-City-IPv4")
	if err != nil {
		_ = closeReaders(newCity)
		return err
	}
	newCityV6, err := openDBStrict(paths.CityV6, "GeoLite2-City-IPv6")
	if err != nil {
		_ = closeReaders(newCity, newCityV4)
		return err
	}
	newASN, err := openDBStrict(paths.ASN, "GeoLite2-ASN")
	if err != nil {
		_ = closeReaders(newCity, newCityV4, newCityV6)
		return err
	}

	r.dbMu.Lock()
	old := []*maxminddb.Reader{r.city, r.cityV4, r.cityV6, r.asn}
	r.city, r.cityV4, r.cityV6, r.asn = newCity, newCityV4, newCityV6, newASN
	r.cityPath, r.cityV4Path, r.cityV6Path, r.asnPath = paths.City, paths.CityV4, paths.CityV6, paths.ASN
	if newCity != nil || newCityV4 != nil || newCityV6 != nil || newASN != nil {
		r.buildTime = time.Now().UTC()
	} else {
		r.buildTime = time.Time{}
	}
	r.clearCacheLocked()
	r.dbMu.Unlock()

	return closeReaders(old...)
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
	return r.city != nil || r.cityV4 != nil || r.cityV6 != nil || r.asn != nil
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
		ASN:       dbStatus(r.asnPath, r.asn),
		Available: r.city != nil || r.cityV4 != nil || r.cityV6 != nil || r.asn != nil,
		BuildTime: r.buildTime,
	}
	if r.cityV4Path != "" || r.cityV6Path != "" {
		out.City = splitCityStatus(r.cityV4Path, r.cityV4, r.cityV6Path, r.cityV6)
	} else {
		out.City = dbStatus(r.cityPath, r.city)
	}
	return out
}

func splitCityStatus(v4Path string, v4 *maxminddb.Reader, v6Path string, v6 *maxminddb.Reader) DBStatus {
	s4 := dbStatus(v4Path, v4)
	s6 := dbStatus(v6Path, v6)
	out := s4
	out.Loaded = s4.Loaded || s6.Loaded
	out.Size = s4.Size + s6.Size
	if s6.ModTime.After(out.ModTime) {
		out.ModTime = s6.ModTime
	}
	if out.Path == "" {
		out.Path = s6.Path
	}
	switch {
	case s4.Loaded && s6.Loaded:
		out.DatabaseType = "city ipv4+ipv6"
	case s4.DatabaseType != "":
		out.DatabaseType = s4.DatabaseType
	default:
		out.DatabaseType = s6.DatabaseType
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
	old := []*maxminddb.Reader{r.city, r.cityV4, r.cityV6, r.asn}
	r.city, r.cityV4, r.cityV6, r.asn = nil, nil, nil, nil
	r.buildTime = time.Time{}
	r.clearCacheLocked()
	r.dbMu.Unlock()
	return closeReaders(old...)
}

// Lookup resolves an IP. Private/loopback addresses are marked local.
func (r *Resolver) Lookup(ipStr string) Info {
	addr, err := netip.ParseAddr(ipStr)
	if err != nil {
		return Info{}
	}
	addr = addr.Unmap()
	if isNovosibirskLocal(addr) {
		lat, lon := novosibirskLat, novosibirskLon
		return Info{
			CountryCode: "local",
			CountryName: "Локальный",
			City:        "Новосибирск",
			Latitude:    &lat,
			Longitude:   &lon,
			Local:       true,
		}
	}
	if addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsUnspecified() {
		return Info{CountryCode: "local", CountryName: "Локальный", Local: true}
	}
	if r == nil {
		return Info{}
	}
	r.dbMu.RLock()
	defer r.dbMu.RUnlock()
	if r.city == nil && r.cityV4 == nil && r.cityV6 == nil && r.asn == nil {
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
	cityDB := r.city
	if cityDB == nil {
		if addr.Is4() {
			cityDB = r.cityV4
		} else {
			cityDB = r.cityV6
		}
	}
	if cityDB != nil {
		lookupCity(cityDB, ip, &out)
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

func lookupCity(db *maxminddb.Reader, ip net.IP, out *Info) {
	if strings.Contains(strings.ToLower(db.Metadata.DatabaseType), "geolite2-city") {
		var rec struct {
			Country struct {
				ISOCode string            `maxminddb:"iso_code"`
				Names   map[string]string `maxminddb:"names"`
			} `maxminddb:"country"`
			City struct {
				Names map[string]string `maxminddb:"names"`
			} `maxminddb:"city"`
			Location struct {
				Latitude  float64 `maxminddb:"latitude"`
				Longitude float64 `maxminddb:"longitude"`
			} `maxminddb:"location"`
		}
		if err := db.Lookup(ip, &rec); err != nil {
			return
		}
		out.CountryCode = rec.Country.ISOCode
		out.CountryName = rec.Country.Names["ru"]
		if out.CountryName == "" {
			out.CountryName = rec.Country.Names["en"]
		}
		out.City = rec.City.Names["ru"]
		if out.City == "" {
			out.City = rec.City.Names["en"]
		}
		if rec.Location.Latitude != 0 || rec.Location.Longitude != 0 {
			lat, lon := rec.Location.Latitude, rec.Location.Longitude
			out.Latitude = &lat
			out.Longitude = &lon
		}
		return
	}
	var rec struct {
		CountryCode string  `maxminddb:"country_code"`
		City        string  `maxminddb:"city"`
		State1      string  `maxminddb:"state1"`
		Latitude    float32 `maxminddb:"latitude"`
		Longitude   float32 `maxminddb:"longitude"`
	}
	if err := db.Lookup(ip, &rec); err != nil {
		return
	}
	out.CountryCode = rec.CountryCode
	out.City = rec.City
	if rec.Latitude != 0 || rec.Longitude != 0 {
		lat, lon := float64(rec.Latitude), float64(rec.Longitude)
		out.Latitude = &lat
		out.Longitude = &lon
	}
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
