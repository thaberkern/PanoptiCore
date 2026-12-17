package cache

import (
	"bufio"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Cache abstracts local in-memory caching (Docker Compose) and shared Redis caching (Kubernetes).
type Cache interface {
	Get(key string) ([]byte, bool)
	Set(key string, value []byte, ttl time.Duration)
	InvalidatePrefix(prefix string)
	InvalidateAll()
	Stats() (hits, misses uint64)
}

type memEntry struct {
	data      []byte
	expiresAt time.Time
}

// MemoryCache is a thread-safe bounded in-memory TTL cache.
type MemoryCache struct {
	mu         sync.RWMutex
	entries    map[string]memEntry
	maxEntries int
	hits       atomic.Uint64
	misses     atomic.Uint64
}

// NewMemoryCache creates a bounded MemoryCache.
func NewMemoryCache(maxEntries int) *MemoryCache {
	if maxEntries <= 0 {
		maxEntries = 2048
	}
	return &MemoryCache{
		entries:    make(map[string]memEntry, 128),
		maxEntries: maxEntries,
	}
}

func (m *MemoryCache) Get(key string) ([]byte, bool) {
	m.mu.RLock()
	e, ok := m.entries[key]
	m.mu.RUnlock()
	if !ok || time.Now().After(e.expiresAt) {
		m.misses.Add(1)
		return nil, false
	}
	m.hits.Add(1)
	return e.data, true
}

func (m *MemoryCache) Set(key string, value []byte, ttl time.Duration) {
	if ttl <= 0 {
		ttl = time.Minute
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.entries) >= m.maxEntries {
		now := time.Now()
		for k, v := range m.entries {
			if now.After(v.expiresAt) {
				delete(m.entries, k)
			}
		}
		if len(m.entries) >= m.maxEntries {
			for k := range m.entries {
				delete(m.entries, k)
				break
			}
		}
	}
	cp := make([]byte, len(value))
	copy(cp, value)
	m.entries[key] = memEntry{data: cp, expiresAt: time.Now().Add(ttl)}
}

func (m *MemoryCache) InvalidatePrefix(prefix string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k := range m.entries {
		if strings.HasPrefix(k, prefix) {
			delete(m.entries, k)
		}
	}
}

func (m *MemoryCache) InvalidateAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	clear(m.entries)
}

func (m *MemoryCache) Stats() (hits, misses uint64) {
	return m.hits.Load(), m.misses.Load()
}

// RedisCache speaks RESP over TCP to a Redis instance (with automatic fallback to MemoryCache on transient network errors).
type RedisCache struct {
	addr     string
	password string
	fallback *MemoryCache
	hits     atomic.Uint64
	misses   atomic.Uint64
}

// NewFromEnv returns a RedisCache when redisURL is set (e.g. redis://redis:6379), otherwise a MemoryCache.
func NewFromEnv(redisURL string) Cache {
	mem := NewMemoryCache(4096)
	if strings.TrimSpace(redisURL) == "" {
		return mem
	}
	addr := strings.TrimSpace(redisURL)
	password := ""
	if strings.HasPrefix(addr, "redis://") {
		if u, err := url.Parse(addr); err == nil {
			addr = u.Host
			if u.User != nil {
				password, _ = u.User.Password()
			}
		}
	}
	if !strings.Contains(addr, ":") {
		addr += ":6379"
	}
	return &RedisCache{
		addr:     addr,
		password: password,
		fallback: mem,
	}
}

func (r *RedisCache) Get(key string) ([]byte, bool) {
	val, err := r.execRESP("GET", "pc:"+key)
	if err == nil && val != nil {
		r.hits.Add(1)
		return val, true
	}
	if data, ok := r.fallback.Get(key); ok {
		r.hits.Add(1)
		return data, true
	}
	r.misses.Add(1)
	return nil, false
}

func (r *RedisCache) Set(key string, value []byte, ttl time.Duration) {
	r.fallback.Set(key, value, ttl)
	secs := int(ttl.Seconds())
	if secs <= 0 {
		secs = 60
	}
	_, _ = r.execRESP("SETEX", "pc:"+key, strconv.Itoa(secs), string(value))
}

func (r *RedisCache) InvalidatePrefix(prefix string) {
	r.fallback.InvalidatePrefix(prefix)
	_, _ = r.execRESP("FLUSHDB")
}

func (r *RedisCache) InvalidateAll() {
	r.fallback.InvalidateAll()
	_, _ = r.execRESP("FLUSHDB")
}

func (r *RedisCache) Stats() (hits, misses uint64) {
	return r.hits.Load(), r.misses.Load()
}

func (r *RedisCache) execRESP(args ...string) ([]byte, error) {
	conn, err := net.DialTimeout("tcp", r.addr, 500*time.Millisecond)
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(1 * time.Second))

	rw := bufio.NewReadWriter(bufio.NewReader(conn), bufio.NewWriter(conn))
	if r.password != "" {
		if err := writeRESPCommand(rw, "AUTH", r.password); err != nil {
			return nil, err
		}
		if _, err := readRESP(rw.Reader); err != nil {
			return nil, err
		}
	}
	if err := writeRESPCommand(rw, args...); err != nil {
		return nil, err
	}
	return readRESP(rw.Reader)
}

func writeRESPCommand(rw *bufio.ReadWriter, args ...string) error {
	if _, err := fmt.Fprintf(rw, "*%d\r\n", len(args)); err != nil {
		return err
	}
	for _, a := range args {
		if _, err := fmt.Fprintf(rw, "$%d\r\n%s\r\n", len(a), a); err != nil {
			return err
		}
	}
	return rw.Flush()
}

func readRESP(rd *bufio.Reader) ([]byte, error) {
	line, err := rd.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
	if len(line) == 0 {
		return nil, nil
	}
	switch line[0] {
	case '+', ':':
		return []byte(line[1:]), nil
	case '-':
		return nil, fmt.Errorf("redis error: %s", line[1:])
	case '$':
		n, err := strconv.Atoi(line[1:])
		if err != nil || n < 0 {
			return nil, nil
		}
		buf := make([]byte, n+2)
		if _, err := rd.Read(buf); err != nil {
			return nil, err
		}
		return buf[:n], nil
	}
	return nil, nil
}
