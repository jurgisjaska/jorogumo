package tts

import (
	"context"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

const (
	defaultMaxClips = 64
	defaultMaxBytes = 32 * 1024 * 1024 // 32 MiB
)

type (
	// Clip stores a synthesized audio file in memory for immediate streaming to connected devices.
	Clip struct {
		ID          string
		Data        []byte
		ContentType string
		CreatedAt   time.Time
	}

	pendingClip struct {
		done chan struct{}
		clip Clip
		ok   bool
	}

	// AudioCache is a concurrency-safe bounded FIFO cache for synthesized TTS clips,
	// supporting both ready clips and in-flight pipelined clips that resolve asynchronously.
	AudioCache struct {
		mu         sync.RWMutex
		seq        atomic.Uint64
		maxClips   int
		maxBytes   int
		totalBytes int
		order      []string
		items      map[string]Clip
		pending    map[string]*pendingClip
	}
)

// CreateAudioCache builds a bounded in-memory AudioCache.
func CreateAudioCache(maxClips, maxBytes int) *AudioCache {
	if maxClips <= 0 {
		maxClips = defaultMaxClips
	}
	if maxBytes <= 0 {
		maxBytes = defaultMaxBytes
	}
	return &AudioCache{
		maxClips: maxClips,
		maxBytes: maxBytes,
		order:    make([]string, 0, maxClips),
		items:    make(map[string]Clip, maxClips),
		pending:  make(map[string]*pendingClip),
	}
}

// Put saves an audio payload in the cache and returns its generated clip ID.
func (c *AudioCache) Put(data []byte, contentType string) string {
	id := strconv.FormatUint(c.seq.Add(1), 10)
	c.store(id, data, contentType)
	return id
}

func (c *AudioCache) store(id string, data []byte, contentType string) Clip {
	cp := make([]byte, len(data))
	copy(cp, data)

	clip := Clip{
		ID:          id,
		Data:        cp,
		ContentType: contentType,
		CreatedAt:   time.Now().UTC(),
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	c.storeLocked(id, clip)
	return clip
}

func (c *AudioCache) storeLocked(id string, clip Clip) {
	if existing, ok := c.items[id]; ok {
		c.totalBytes -= len(existing.Data)
	} else {
		c.order = append(c.order, id)
	}
	c.items[id] = clip
	c.totalBytes += len(clip.Data)

	for (len(c.order) > c.maxClips || c.totalBytes > c.maxBytes) && len(c.order) > 1 {
		evictID := c.order[0]
		c.order = c.order[1:]
		if old, ok := c.items[evictID]; ok {
			c.totalBytes -= len(old.Data)
			delete(c.items, evictID)
		}
	}
}

// Reserve allocates a clip ID for an in-flight background synthesis so devices can start
// playing earlier segments immediately while later segments finish generating.
func (c *AudioCache) Reserve() (string, func(data []byte, contentType string, err error)) {
	id := strconv.FormatUint(c.seq.Add(1), 10)
	p := &pendingClip{done: make(chan struct{})}

	c.mu.Lock()
	c.pending[id] = p
	c.mu.Unlock()

	var once sync.Once
	resolve := func(data []byte, contentType string, err error) {
		once.Do(func() {
			c.mu.Lock()
			if err == nil && len(data) > 0 {
				cp := make([]byte, len(data))
				copy(cp, data)
				clip := Clip{
					ID:          id,
					Data:        cp,
					ContentType: contentType,
					CreatedAt:   time.Now().UTC(),
				}
				c.storeLocked(id, clip)
				p.clip = clip
				p.ok = true
			}
			delete(c.pending, id)
			close(p.done)
			c.mu.Unlock()
		})
	}

	return id, resolve
}

// Get retrieves a ready cached audio clip by ID without waiting.
func (c *AudioCache) Get(id string) (Clip, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	clip, ok := c.items[id]
	return clip, ok
}

// GetWait retrieves a clip by ID, waiting if the clip is currently being synthesized in the background.
func (c *AudioCache) GetWait(ctx context.Context, id string) (Clip, bool) {
	c.mu.RLock()
	if clip, ok := c.items[id]; ok {
		c.mu.RUnlock()
		return clip, true
	}
	p, inFlight := c.pending[id]
	c.mu.RUnlock()

	if !inFlight {
		return Clip{}, false
	}

	select {
	case <-p.done:
		return p.clip, p.ok
	case <-ctx.Done():
		return Clip{}, false
	}
}
