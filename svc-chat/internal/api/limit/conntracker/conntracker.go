package conntracker

import (
	"hash/fnv"
	"sync"

	"uuid"
)

const shardCount = 64

// ConnTracker limits the number of concurrent WebSocket connections per user.
type ConnTracker struct {
	shards     []*shard
	maxPerUser int
}

type shard struct {
	conns map[uuid.UUID]int
	mu    sync.Mutex
}

func New(maxPerUser int) *ConnTracker {
	ct := &ConnTracker{
		shards:     make([]*shard, shardCount),
		maxPerUser: maxPerUser,
	}
	for i := range ct.shards {
		ct.shards[i] = &shard{conns: make(map[uuid.UUID]int)}
	}
	return ct
}

func (t *ConnTracker) getShard(userID uuid.UUID) *shard {
	h := fnv.New32a()
	h.Write(userID[:])
	return t.shards[h.Sum32()%shardCount]
}

func (t *ConnTracker) Acquire(userID uuid.UUID) bool {
	shard := t.getShard(userID)
	shard.mu.Lock()
	defer shard.mu.Unlock()

	if shard.conns[userID] >= t.maxPerUser {
		return false
	}

	shard.conns[userID]++
	return true
}

func (t *ConnTracker) Release(userID uuid.UUID) {
	shard := t.getShard(userID)
	shard.mu.Lock()
	defer shard.mu.Unlock()

	shard.conns[userID]--
	if shard.conns[userID] <= 0 {
		delete(shard.conns, userID)
	}
}
