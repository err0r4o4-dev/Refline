package repository

import (
	"sync"
	"time"
)

const (
	authorCacheTTL  = time.Hour // names and avatars can change even though commits do not
	maxAuthorsCache = 4096
)

// authorKey includes the repository, so an author is only reused for a repository that the caller was allowed to read.
type authorKey struct {
	repository int64
	sha        string
}

type cachedAuthor struct {
	author *CommitAuthor
	until  time.Time
}

// authorCache remembers successful commit author lookups in this process. The zero value is ready to use.
type authorCache struct {
	mutex  sync.Mutex
	values map[authorKey]cachedAuthor
}

func (c *authorCache) get(key authorKey) (*CommitAuthor, bool) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	entry, ok := c.values[key]
	if !ok || !time.Now().Before(entry.until) {
		return nil, false
	}
	return entry.author, true
}

func (c *authorCache) put(key authorKey, author *CommitAuthor) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	if c.values == nil || len(c.values) >= maxAuthorsCache {
		c.values = map[authorKey]cachedAuthor{}
	}
	c.values[key] = cachedAuthor{author, time.Now().Add(authorCacheTTL)}
}
