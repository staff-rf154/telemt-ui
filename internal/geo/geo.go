// Package geo resolves IP addresses to country/ASN using MaxMind mmdb files.
package geo

import (
	"container/list"
	"net"
	"net/netip"
	"os"
	"sync"
	"time"

	"github.com/oschwald/maxminddb-golang"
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

// Resolver reads GeoLite2 databases and caches results.
type Resolver struct {
	city *maxminddb.Reader
	asn  *maxminddb.Reader

	mu       sync.Mutex
	cache    map[string]*list.Element
	lru      *list.List
	capacity int

	buildTime time.Time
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
	r.city = openDB(cityPath, "GeoLite2-City", logf)
	r.asn = openDB(asnPath, "GeoLite2-ASN", logf)
	if r.city != nil || r.asn != nil {
		r.buildTime = time.Now().UTC()
	}
	return r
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
func (r *Resolver) Available() bool { return r != nil && (r.city != nil || r.asn != nil) }

// BuildTime returns the load timestamp.
func (r *Resolver) BuildTime() time.Time {
	if r == nil {
		return time.Time{}
	}
	return r.buildTime
}

// Close closes the databases.
func (r *Resolver) Close() error {
	if r == nil {
		return nil
	}
	var err error
	if r.city != nil {
		err = r.city.Close()
	}
	if r.asn != nil {
		if e := r.asn.Close(); e != nil && err == nil {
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
	if cached, ok := r.getCache(ipStr); ok {
		return cached
	}
	info := r.lookupUncached(addr)
	r.putCache(ipStr, info)
	return info
}

func (r *Resolver) lookupUncached(addr netip.Addr) Info {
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
