package cache_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/panopticore/panopticore/backend/internal/cache"
)

func TestMemoryCacheAndRedisFallback(t *testing.T) {
	t.Parallel()

	c := cache.NewFromEnv("")
	_, ok := c.Get("missing")
	assert.False(t, ok)

	c.Set("metamodel", []byte(`{"ok":true}`), 5*time.Minute)
	val, ok := c.Get("metamodel")
	assert.True(t, ok)
	assert.Equal(t, `{"ok":true}`, string(val))

	hits, misses := c.Stats()
	assert.Equal(t, uint64(1), hits)
	assert.Equal(t, uint64(1), misses)

	c.InvalidatePrefix("meta")
	_, ok = c.Get("metamodel")
	assert.False(t, ok)

	// RedisCache with unreachable address falls back gracefully to in-memory cache
	rc := cache.NewFromEnv("redis://127.0.0.1:59999")
	rc.Set("k1", []byte("v1"), time.Minute)
	v, ok := rc.Get("k1")
	assert.True(t, ok)
	assert.Equal(t, "v1", string(v))
	rc.InvalidateAll()
}
