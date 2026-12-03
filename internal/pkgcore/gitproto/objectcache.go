package gitproto

import (
	"container/list"
	"sync"
)

// ObjectCache keeps what a git remote client read of immutable objects: the
// file lists of commits and the contents of blobs, by repository and object
// id. An object id names its content, which the client checks as it reads a
// pack, so what is kept is what the remote would send again. It is bounded
// by an estimate of the memory it takes; the entries used least recently are
// dropped first. The tags and branches of a repository are not objects and
// are not kept: each operation reads them again.
//
// An ObjectCache is safe for concurrent use; the zero value is not usable.
type ObjectCache struct {
	maxBytes int64

	mu      sync.Mutex
	entries map[string]*list.Element
	order   *list.List // front: used most recently
	bytes   int64
}

// DefaultObjectCacheBytes bounds SharedObjects.
const DefaultObjectCacheBytes = 64 << 20

// MaxCachedBlobBytes is the largest blob kept, so that one large file does
// not push out everything else.
const MaxCachedBlobBytes = 4 << 20

// SharedObjects keeps what the package operations of this process read, so
// that the launcher reads each object once while it runs (until the entry is
// dropped).
var SharedObjects = NewObjectCache(DefaultObjectCacheBytes)

type cacheEntry struct {
	key   string
	value any
	size  int64
}

// NewObjectCache returns an empty cache of at most maxBytes (estimated).
func NewObjectCache(maxBytes int64) *ObjectCache {
	return &ObjectCache{maxBytes: maxBytes, entries: map[string]*list.Element{}, order: list.New()}
}

// Tree is the file list of a commit read earlier; the slice is shared and
// must not be modified.
func (c *ObjectCache) Tree(repoKey, objectID string) ([]TreeEntry, bool) {
	v, ok := c.get("tree " + repoKey + "@" + objectID)
	if !ok {
		return nil, false
	}
	return v.([]TreeEntry), true
}

// AddTree keeps the file list of a commit.
func (c *ObjectCache) AddTree(repoKey, objectID string, tree []TreeEntry) {
	size := int64(64)
	for _, e := range tree {
		size += 96 + int64(len(e.Path)) + int64(len(e.ObjectID))
	}
	c.add("tree "+repoKey+"@"+objectID, tree, size)
}

// Blob is the content of a blob read earlier; it must not be modified.
func (c *ObjectCache) Blob(repoKey, objectID string) ([]byte, bool) {
	v, ok := c.get("blob " + repoKey + "@" + objectID)
	if !ok {
		return nil, false
	}
	return v.([]byte), true
}

// AddBlob keeps the content of a blob, unless it is larger than
// MaxCachedBlobBytes.
func (c *ObjectCache) AddBlob(repoKey, objectID string, content []byte) {
	if len(content) <= MaxCachedBlobBytes {
		c.add("blob "+repoKey+"@"+objectID, content, 64+int64(len(content)))
	}
}

func (c *ObjectCache) get(key string) (any, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.entries[key]; ok {
		c.order.MoveToFront(el)
		return el.Value.(*cacheEntry).value, true
	}
	return nil, false
}

func (c *ObjectCache) add(key string, value any, size int64) {
	if size > c.maxBytes {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.entries[key]; ok {
		return
	}
	c.entries[key] = c.order.PushFront(&cacheEntry{key: key, value: value, size: size})
	c.bytes += size
	for c.bytes > c.maxBytes {
		last := c.order.Back()
		if last == nil {
			break
		}
		e := c.order.Remove(last).(*cacheEntry)
		delete(c.entries, e.key)
		c.bytes -= e.size
	}
}
