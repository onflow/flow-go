package herocache

import (
	"fmt"
	"math/rand"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onflow/flow-go/model/flow"
	"github.com/onflow/flow-go/module/mempool/herocache/backdata/heropool"
	"github.com/onflow/flow-go/module/metrics"
	"github.com/onflow/flow-go/utils/unittest"
)

// TestArrayBackData_SingleBucket evaluates health of state transition for storing 10 entities in a Cache with only
// a single bucket (of 16). It also evaluates all stored items are retrievable.
func TestArrayBackData_SingleBucket(t *testing.T) {
	limit := 16

	bd := NewCache[*unittest.MockEntity](uint32(limit),
		1,
		heropool.LRUEjection,
		unittest.Logger(),
		metrics.NewNoopCollector())

	entities := unittest.EntityListFixture(uint(limit))

	// adds all entities to backdata
	testAddEntities(t, bd, entities, heropool.LRUEjection)

	// sanity checks
	for i := heropool.EIndex(0); i < heropool.EIndex(len(entities)); i++ {
		// since we are below limit, elements should be added sequentially at bucket 0.
		// the ith added element has a key index of i+1,
		// since 0 means unused key index in implementation.
		require.Equal(t, bd.buckets[0].slots[i].slotAge, uint64(i+1))
		// also, since we have not yet over-limited,
		// entities are assigned their entityIndex in the same order they are added.
		require.Equal(t, bd.buckets[0].slots[i].valueIndex, i)
		_, _, owner := bd.entities.Get(i)
		require.Equal(t, owner, uint64(i))
	}

	// all stored items must be retrievable
	testRetrievableFrom(t, bd, entities, 0)
}

// TestArrayBackData_Adjust evaluates that Adjust method correctly updates the value of
// the desired entity while preserving the integrity of BackData.
func TestArrayBackData_Adjust(t *testing.T) {
	limit := 100_000

	bd := NewCache[*unittest.MockEntity](
		uint32(limit),
		8,
		heropool.LRUEjection,
		unittest.Logger(),
		metrics.NewNoopCollector())

	entities := unittest.EntityListFixture(uint(limit))

	// adds all entities to backdata
	testAddEntities(t, bd, entities, heropool.LRUEjection)

	// picks a random entity from BackData and adjusts its identifier to a new one.
	entityIndex := rand.Int() % limit
	// checking integrity of retrieving entity
	oldEntity, ok := bd.Get(entities[entityIndex].Identifier)
	require.True(t, ok)
	oldEntityID := oldEntity.Identifier
	require.Equal(t, entities[entityIndex].Identifier, oldEntityID)
	require.Equal(t, entities[entityIndex], oldEntity)

	// picks a new identifier for the entity and makes sure it is different from its current one.
	newEntityID := unittest.IdentifierFixture()
	require.NotEqual(t, oldEntityID, newEntityID)

	// adjusts old entity to a new entity
	newEntity, ok := bd.Adjust(oldEntity.Identifier, func(entity *unittest.MockEntity) *unittest.MockEntity {
		require.True(t, ok)
		// oldEntity must be passed to func parameter of adjust.
		require.Equal(t, oldEntityID, entity.Identifier)
		require.Equal(t, oldEntity, entity)

		return &unittest.MockEntity{Identifier: oldEntityID, Nonce: entity.Nonce + 1}
	})

	// adjustment must be successful, and identifier must be same.
	require.True(t, ok)
	require.Equal(t, oldEntityID, newEntity.Identifier)

	// replaces new entity in the original reference list and
	// retrieves all.
	entities[entityIndex] = newEntity
	testRetrievableFrom(t, bd, entities, 0)

	// re-adjusting the entity should succeed because the adjusted entity remains under the original id.
	entity, ok := bd.Adjust(oldEntityID, func(entity *unittest.MockEntity) *unittest.MockEntity {
		return &unittest.MockEntity{
			Identifier: entity.Identifier, // preserve the old id
			Nonce:      entity.Nonce + 1,
		}
	})
	require.True(t, ok)
	require.NotNil(t, entity)

	// similarly, retrieving old entity must not fail
	entity, ok = bd.Get(oldEntityID)
	require.True(t, ok)
	require.NotNil(t, entity)

	ok = bd.Has(oldEntityID)
	require.True(t, ok)

	// adjusting any random non-existing identifier must fail
	entity, ok = bd.Adjust(unittest.IdentifierFixture(), func(entity *unittest.MockEntity) *unittest.MockEntity {
		require.Fail(t, "function must not be invoked on a non-existing entity")
		return entity
	})
	require.False(t, ok)
	require.Nil(t, entity)

	// adjustment must be idempotent for size
	require.Equal(t, bd.Size(), uint(limit))
}

// TestRemoveAfterAdjustRandom ensures that when you Adjust a random entry in a full cache,
// Remove returns the updated entity, the cache size drops by one, and all other entries remain.
func TestArrayBackData_RemoveAfterAdjustRandom(t *testing.T) {
	limit := 100_000

	bd := NewCache[*unittest.MockEntity](
		uint32(limit),
		8,
		heropool.LRUEjection,
		unittest.Logger(),
		metrics.NewNoopCollector(),
	)

	entities := unittest.EntityListFixture(uint(limit))

	// adds all entities to backdata
	testAddEntities(t, bd, entities, heropool.LRUEjection)

	// pick one at random and Adjust it
	entityIndex := rand.Int() % limit
	original, ok := bd.Get(entities[entityIndex].Identifier)
	require.True(t, ok)

	// adjusts old entity to a new entity
	updatedEntity, ok := bd.Adjust(original.Identifier, func(ent *unittest.MockEntity) *unittest.MockEntity {
		require.True(t, ok)

		require.Equal(t, original.Identifier, ent.Identifier)
		return &unittest.MockEntity{
			Identifier: ent.Identifier,
			Nonce:      ent.Nonce + 7,
		}
	})
	require.True(t, ok)
	require.Equal(t, original.Identifier, updatedEntity.Identifier)
	require.Equal(t, original.Nonce+7, updatedEntity.Nonce)

	// remove that same key
	removed, ok := bd.Remove(original.Identifier)
	require.True(t, ok)
	require.Equal(t, updatedEntity, removed)

	// cache size must have dropped by one
	require.Equal(t, uint(limit-1), bd.Size())

	// the removed key is gone:
	_, exists := bd.Get(original.Identifier)
	require.False(t, exists)
	require.False(t, bd.Has(original.Identifier))

	// all other entities should still be retrievable, with their original nonces
	for i, e := range entities {
		if i == entityIndex {
			continue
		}
		got, ok := bd.Get(e.Identifier)
		require.True(t, ok, "entity at index %d must still be present", i)
		require.Equal(t, e, got, "entity %d must be unchanged", i)
	}
}

// TestAdjustRefreshesLRU makes sure Adjust bumps the “recently used” order.
// We add limit+1 entities, adjust the very first one, then add one more to force LRU eviction.
// The first entity should survive, and the one that was second should get evicted.
func TestArrayBackData_AdjustAffectsLRU(t *testing.T) {
	limit := 100_000

	bd := NewCache[*unittest.MockEntity](
		uint32(limit),
		8,
		heropool.LRUEjection,
		unittest.Logger(),
		metrics.NewNoopCollector(),
	)

	entities := unittest.EntityListFixture(uint(limit))

	// adds all entities to backdata
	testAddEntities(t, bd, entities, heropool.LRUEjection)

	// Adjust the very first one (index 0) to bump its LRU age
	firstID := entities[0].Identifier
	_, ok := bd.Adjust(firstID, func(ent *unittest.MockEntity) *unittest.MockEntity {
		// no payload change just marking as used
		return ent
	})
	require.True(t, ok)

	// add one more to force an LRU eviction
	extra := &unittest.MockEntity{Identifier: unittest.IdentifierFixture(), Nonce: 999}
	require.True(t, bd.Add(extra.Identifier, extra))

	// verify that first entity is still there
	got, gotOK := bd.Get(firstID)
	require.True(t, gotOK)
	require.Equal(t, firstID, got.Identifier)

	// but the second entity (the old LRU) has been evicted
	secondID := entities[1].Identifier
	_, secondOk := bd.Get(secondID)
	require.False(t, secondOk)

	// and the new “extra” entity is present
	_, extraOK := bd.Get(extra.Identifier)
	require.True(t, extraOK)
}

// TestArrayBackData_AdjustWitInit evaluates that AdjustWithInit method. It should initialize and then adjust the value of
// non-existing entity while preserving the integrity of BackData on just adjusting the value of existing entity.
func TestArrayBackData_AdjustWitInit(t *testing.T) {
	limit := 100_000

	bd := NewCache[*unittest.MockEntity](uint32(limit),
		8,
		heropool.LRUEjection,
		unittest.Logger(),
		metrics.NewNoopCollector())

	entities := unittest.EntityListFixture(uint(limit))
	for _, e := range entities {
		adjustedEntity, adjusted := bd.AdjustWithInit(e.Identifier, func(entity *unittest.MockEntity) *unittest.MockEntity {
			// adjust logic, increments the nonce of the entity
			entity.Nonce++
			return entity
		}, func() *unittest.MockEntity {
			return e // initialize with the entity
		})
		require.True(t, adjusted)
		require.Equal(t, e.Identifier, adjustedEntity.Identifier)
		require.Equal(t, uint64(1), adjustedEntity.Nonce)
	}

	// picks a random entity from BackData and adjusts its identifier to a new one.
	entityIndex := rand.Int() % limit
	// checking integrity of retrieving entity
	oldEntity, ok := bd.Get(entities[entityIndex].Identifier)
	require.True(t, ok)
	oldEntityID := oldEntity.Identifier
	require.Equal(t, entities[entityIndex].Identifier, oldEntityID)
	require.Equal(t, entities[entityIndex], oldEntity)

	// picks a new identifier for the entity and makes sure it is different than its current one.
	newEntityID := unittest.IdentifierFixture()
	require.NotEqual(t, oldEntityID, newEntityID)

	// adjusts old entity to a new entity with a new identifier
	newEntity, ok := bd.Adjust(oldEntity.Identifier, func(entity *unittest.MockEntity) *unittest.MockEntity {
		// oldEntity must be passed to func parameter of adjust.
		require.Equal(t, oldEntityID, entity.Identifier)
		require.Equal(t, oldEntity, entity)

		// adjust logic, adjsuts the nonce of the entity
		return &unittest.MockEntity{Identifier: oldEntityID, Nonce: 2}
	})

	// adjustment must be successful, and identifier must  be updated.
	require.True(t, ok)
	require.Equal(t, oldEntityID, newEntity.Identifier)
	require.Equal(t, uint64(2), newEntity.Nonce)

	// replaces new entity in the original reference list and
	// retrieves all.
	entities[entityIndex] = newEntity
	testRetrievableFrom(t, bd, entities, 0)

	// Now, re-adjusting the entity (using its original ID) should succeed.
	entity, ok := bd.Adjust(oldEntityID, func(entity *unittest.MockEntity) *unittest.MockEntity {
		// Further adjust: increment the nonce.
		return &unittest.MockEntity{Identifier: oldEntityID, Nonce: entity.Nonce + 1}
	})
	require.True(t, ok)
	require.NotNil(t, entity)
	require.Equal(t, oldEntityID, entity.Identifier)
	// Check that the nonce was incremented from 2 to 3.
	require.Equal(t, uint64(3), entity.Nonce)

	// Retrieving the entity using the original identifier must succeed.
	entity, ok = bd.Get(oldEntityID)
	require.True(t, ok)
	require.Equal(t, oldEntityID, entity.Identifier)
	require.Equal(t, uint64(3), entity.Nonce)

	ok = bd.Has(oldEntityID)
	require.True(t, ok)
}

// TestArrayBackData_WriteHeavy evaluates correctness of Cache under the writing and retrieving
// a heavy load of entities up to its limit. All data must be written successfully and then retrievable.
func TestArrayBackData_WriteHeavy(t *testing.T) {
	limit := 100_000

	bd := NewCache[*unittest.MockEntity](uint32(limit),
		8,
		heropool.LRUEjection,
		unittest.Logger(),
		metrics.NewNoopCollector())

	entities := unittest.EntityListFixture(uint(limit))

	// adds all entities to backdata
	testAddEntities(t, bd, entities, heropool.LRUEjection)

	// retrieves all entities from backdata
	testRetrievableFrom(t, bd, entities, 0)
}

// TestArrayBackData_LRU_Ejection evaluates correctness of Cache under the writing and retrieving
// a heavy load of entities beyond its limit. With LRU ejection, only most recently written data must be maintained
// by mempool.
func TestArrayBackData_LRU_Ejection(t *testing.T) {
	// mempool has the limit of 100K, but we put 1M
	// (10 time more than its capacity)
	limit := 100_000
	items := uint(1_000_000)

	bd := NewCache[*unittest.MockEntity](uint32(limit),
		8,
		heropool.LRUEjection,
		unittest.Logger(),
		metrics.NewNoopCollector())

	entities := unittest.EntityListFixture(items)

	// adds all entities to backdata
	testAddEntities(t, bd, entities, heropool.LRUEjection)

	// only last 100K (i.e., 900Kth forward) items must be retrievable, and
	// the rest must be ejected.
	testRetrievableFrom(t, bd, entities, 900_000)
}

// TestArrayBackData_StalePrefixCollisionOnEjectedSlot is a regression test for a bug where Get
// would miss an existing entity: when a slot's value is ejected from the underlying pool, the
// slot retains the ejected value's 32-bit id prefix. If a later slot in the same bucket holds an
// entity whose id prefix collides with the stale slot's prefix, Get would stop scanning at the
// stale slot and erroneously report the entity as missing.
func TestArrayBackData_StalePrefixCollisionOnEjectedSlot(t *testing.T) {
	limit := uint32(8)
	bd := NewCache[*unittest.MockEntity](limit,
		8,
		heropool.LRUEjection,
		unittest.Logger(),
		metrics.NewNoopCollector())

	// two distinct identifiers sharing the same bucket (selected by bytes [0:8]) and the same
	// 32-bit in-memory prefix (bytes [8:12]), differing only in the remaining bytes.
	var idA, idB flow.Identifier
	idA[8] = 0xaa
	idB[8] = 0xaa
	idA[12] = 0x01
	idB[12] = 0x02

	entityA := &unittest.MockEntity{Identifier: idA}
	entityB := &unittest.MockEntity{Identifier: idB}

	require.True(t, bd.Add(idA, entityA)) // occupies the first slot of the bucket
	require.True(t, bd.Add(idB, entityB)) // occupies a later slot of the same bucket

	// Fill the cache to capacity and one beyond, so that entityA (the least recently used
	// entity) is ejected from the pool. Its slot keeps the stale 32-bit prefix, which equals
	// entityB's prefix. All fillers use a different bucket and a different prefix, so they do
	// not interfere with the crafted bucket.
	for i := uint32(0); i < limit-1; i++ {
		var id flow.Identifier
		id[0] = byte(4*i + 1) // maps to a different bucket than idA/idB
		id[8] = 0x11          // different 32-bit prefix than idA/idB
		require.True(t, bd.Add(id, &unittest.MockEntity{Identifier: id}))
	}

	// entityA must have been ejected (the pool exceeded its limit by one)
	_, ok := bd.Get(idA)
	require.False(t, ok)

	// entityB must still be retrievable, even though the stale slot with the colliding prefix
	// precedes it in the bucket's scan order
	actual, ok := bd.Get(idB)
	require.True(t, ok)
	require.Equal(t, entityB, actual)
}

// TestArrayBackData_ConcurrentReadsOnEvictedSlots verifies that concurrent read-only lookups
// (Get and Has) are race-free even when querying evicted keys whose bucket slots still carry
// stale metadata. Higher-level wrappers (such as stdmap.Backend and follower/cache.Cache)
// invoke Get and Has concurrently under a shared read lock (RLock).
func TestArrayBackData_ConcurrentReadsOnEvictedSlots(t *testing.T) {
	const limit = uint32(64)
	bd := NewCache[*unittest.MockEntity](
		limit,
		DefaultOversizeFactor,
		heropool.LRUEjection,
		unittest.Logger(),
		metrics.NewNoopCollector(),
	)

	entities := unittest.EntityListFixture(uint(limit * 2))
	for _, e := range entities {
		require.True(t, bd.Add(e.Identifier, e))
	}

	// Partition live vs evicted via All() (which reads only the entities pool and does not
	// touch bucket slots), avoiding assumptions about bucket-overflow emergency ejections.
	liveMap := bd.All()
	require.Len(t, liveMap, int(limit))
	evicted := make([]*unittest.MockEntity, 0, limit)
	live := make([]*unittest.MockEntity, 0, limit)
	for _, e := range entities {
		if _, ok := liveMap[e.Identifier]; ok {
			live = append(live, e)
		} else {
			evicted = append(evicted, e)
		}
	}
	require.Len(t, evicted, int(limit))
	require.Len(t, live, int(limit))

	const readers = 8
	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(readers)
	for range readers {
		go func() {
			defer wg.Done()
			<-start
			for _, e := range evicted {
				val, ok := bd.Get(e.Identifier)
				assert.False(t, ok)
				assert.Nil(t, val)
				assert.False(t, bd.Has(e.Identifier))
			}
			for _, e := range live {
				val, ok := bd.Get(e.Identifier)
				assert.True(t, ok)
				assert.Equal(t, e, val)
				assert.True(t, bd.Has(e.Identifier))
			}
		}()
	}
	close(start)
	wg.Wait()
}

// TestArrayBackData_No_Ejection evaluates correctness of Cache under the writing and retrieving
// a heavy load of entities beyond its limit. With NoEjection mode, the cache should refuse to add extra entities beyond
// its limit.
func TestArrayBackData_No_Ejection(t *testing.T) {
	// mempool has the limit of 100K, but we put 1M
	// (10 time more than its capacity)
	limit := 100_000
	items := uint(1_000_000)

	bd := NewCache[*unittest.MockEntity](uint32(limit),
		8,
		heropool.NoEjection,
		unittest.Logger(),
		metrics.NewNoopCollector())

	entities := unittest.EntityListFixture(items)

	// adds all entities to backdata
	testAddEntities(t, bd, entities, heropool.NoEjection)

	// only last 100K (i.e., 900Kth forward) items must be retrievable, and
	// the rest must be ejected.
	testRetrievableInRange(t, bd, entities, 0, limit)
}

// TestArrayBackData_Random_Ejection evaluates correctness of Cache under the writing and retrieving
// a heavy load of entities beyond its limit. With random ejection, only as many entities as capacity of
// Cache must be retrievable.
func TestArrayBackData_Random_Ejection(t *testing.T) {
	// mempool has the limit of 100K, but we put 1M
	// (10 time more than its capacity)
	limit := 100_000
	items := uint(1_000_000)

	bd := NewCache[*unittest.MockEntity](uint32(limit),
		8,
		heropool.RandomEjection,
		unittest.Logger(),
		metrics.NewNoopCollector())

	entities := unittest.EntityListFixture(items)

	// adds all entities to backdata
	testAddEntities(t, bd, entities, heropool.RandomEjection)

	// only 100K (random) items must be retrievable, as the rest
	// are randomly ejected to make room.
	testRetrievableCount(t, bd, entities, 100_000)
}

// TestArrayBackData_AddDuplicate evaluates that adding duplicate entity to Cache will fail without
// altering the internal state of it.
func TestArrayBackData_AddDuplicate(t *testing.T) {
	limit := 100

	bd := NewCache[*unittest.MockEntity](uint32(limit),
		8,
		heropool.LRUEjection,
		unittest.Logger(),
		metrics.NewNoopCollector())

	entities := unittest.EntityListFixture(uint(limit))

	// adds all entities to backdata
	testAddEntities(t, bd, entities, heropool.LRUEjection)

	// adding duplicate entity should fail
	for _, entity := range entities {
		require.False(t, bd.Add(entity.Identifier, entity))
	}

	// still all entities must be retrievable from Cache.
	testRetrievableFrom(t, bd, entities, 0)
}

// TestArrayBackData_Clear evaluates that calling Clear method removes all entities stored in BackData.
func TestArrayBackData_Clear(t *testing.T) {
	limit := 100

	bd := NewCache[*unittest.MockEntity](uint32(limit),
		8,
		heropool.LRUEjection,
		unittest.Logger(),
		metrics.NewNoopCollector())

	entities := unittest.EntityListFixture(uint(limit))

	// adds all entities to backdata
	testAddEntities(t, bd, entities, heropool.LRUEjection)

	// still all must be retrievable from backdata
	testRetrievableFrom(t, bd, entities, 0)
	require.Equal(t, bd.Size(), uint(limit))
	require.Len(t, bd.All(), limit)

	// calling clear must shrink size of BackData to zero
	bd.Clear()
	require.Equal(t, bd.Size(), uint(0))
	require.Len(t, bd.All(), 0)

	// none of stored elements must be retrievable any longer
	testRetrievableCount(t, bd, entities, 0)
}

// TestArrayBackData_All checks correctness of All method in returning all stored entities in it.
func TestArrayBackData_All(t *testing.T) {
	tt := []struct {
		limit        uint32
		items        uint32
		ejectionMode heropool.EjectionMode
	}{
		{ // mempool has the limit of 1000, but we put 100.
			limit:        1000,
			items:        100,
			ejectionMode: heropool.LRUEjection,
		},
		{ // mempool has the limit of 1000, and we put exactly 1000 items.
			limit:        1000,
			items:        1000,
			ejectionMode: heropool.LRUEjection,
		},
		{ // mempool has the limit of 1000, and we put 10K items with LRU ejection.
			limit:        1000,
			items:        10_000,
			ejectionMode: heropool.LRUEjection,
		},
		{ // mempool has the limit of 1000, and we put 10K items with random ejection.
			limit:        1000,
			items:        10_000,
			ejectionMode: heropool.RandomEjection,
		},
	}

	for _, tc := range tt {
		t.Run(fmt.Sprintf("%d-limit-%d-items-%s-ejection", tc.limit, tc.items, tc.ejectionMode), func(t *testing.T) {
			bd := NewCache[*unittest.MockEntity](tc.limit,
				8,
				tc.ejectionMode,
				unittest.Logger(),
				metrics.NewNoopCollector())
			entities := unittest.EntityListFixture(uint(tc.items))

			testAddEntities(t, bd, entities, tc.ejectionMode)

			if tc.ejectionMode == heropool.RandomEjection {
				// in random ejection mode we count total number of matched entities
				// with All map.
				testMapMatchCount(t, bd.All(), entities, int(tc.limit))
				testEntitiesMatchCount(t, bd.Values(), entities, int(tc.limit))
				testIdentifiersMatchCount(t, bd.Keys(), entities, int(tc.limit))
			} else {
				// in LRU ejection mode we match All items based on a from index (i.e., last "from" items).
				from := max(int(tc.items)-int(tc.limit),
					// we are below limit, hence we start matching from index 0
					0)
				testMapMatchFrom(t, bd.All(), entities, from)
				testEntitiesMatchFrom(t, bd.Values(), entities, from)
				testIdentifiersMatchFrom(t, bd.Keys(), entities, from)
			}
		})
	}
}

// TestArrayBackData_Remove checks correctness of removing elements from Cache.
func TestArrayBackData_Remove(t *testing.T) {
	tt := []struct {
		limit uint32
		items uint32
		from  int // index start to be removed (set -1 to remove randomly)
		count int // total elements to be removed
	}{
		{ // removing range with total items below the limit
			limit: 100_000,
			items: 10_000,
			from:  188,
			count: 2012,
		},
		{ // removing range from full Cache
			limit: 100_000,
			items: 100_000,
			from:  50_333,
			count: 6667,
		},
		{ // removing random from Cache with total items below its limit
			limit: 100_000,
			items: 10_000,
			from:  -1,
			count: 6888,
		},
		{ // removing random from full Cache
			limit: 100_000,
			items: 10_000,
			from:  -1,
			count: 7328,
		},
	}

	for _, tc := range tt {
		t.Run(fmt.Sprintf("%d-limit-%d-items-%dfrom-%dcount", tc.limit, tc.items, tc.from, tc.count), func(t *testing.T) {
			bd := NewCache[*unittest.MockEntity](
				tc.limit,
				8,
				heropool.RandomEjection,
				unittest.Logger(),
				metrics.NewNoopCollector())
			entities := unittest.EntityListFixture(uint(tc.items))

			testAddEntities(t, bd, entities, heropool.RandomEjection)

			if tc.from == -1 {
				// random removal
				testRemoveAtRandom(t, bd, entities, tc.count)
				// except removed ones, the rest must be retrievable
				testRetrievableCount(t, bd, entities, uint64(int(tc.items)-tc.count))
			} else {
				// removing a range
				testRemoveRange(t, bd, entities, tc.from, tc.from+tc.count)
				testCheckRangeRemoved(t, bd, entities, tc.from, tc.from+tc.count)
			}
		})
	}
}

// testAddEntities is a test helper that checks entities are added successfully to the Cache.
// and each entity is retrievable right after it is written to backdata.
func testAddEntities(t *testing.T, bd *Cache[*unittest.MockEntity], entities []*unittest.MockEntity, ejection heropool.EjectionMode) {
	// initially, head should be undefined
	k, e, ok := bd.Head()
	require.False(t, ok)
	require.Equal(t, flow.ZeroID, k)
	require.Nil(t, e)

	// adding elements
	for i, e := range entities {
		if ejection == heropool.NoEjection && uint32(i) >= bd.sizeLimit {
			// with no ejection when it goes beyond limit, the writes should be unsuccessful.
			require.False(t, bd.Add(e.Identifier, e))

			// the head should retrieve the first added entity.
			headKey, headEntity, headExists := bd.Head()
			require.True(t, headExists)
			expectedID := entities[0].Identifier
			require.Equal(t, expectedID, headKey)
			require.Equal(t, expectedID, headEntity.Identifier)
		} else {
			// adding each element must be successful.
			require.True(t, bd.Add(e.Identifier, e))

			if uint32(i) < bd.sizeLimit {
				// when we are below limit the size of
				// Cache should be incremented by each addition.
				require.Equal(t, bd.Size(), uint(i+1))

				// in case cache is not full, the head should retrieve the first added entity.
				headKey, headEntity, headExists := bd.Head()
				require.True(t, headExists)
				expectedID := entities[0].Identifier
				require.Equal(t, expectedID, headKey)
				require.Equal(t, expectedID, headEntity.Identifier)
			} else {
				// when we cross the limit, the ejection kicks in, and
				// size must be steady at the limit.
				require.Equal(t, uint32(bd.Size()), bd.sizeLimit)
			}

			// entity should be immediately retrievable
			actual, ok := bd.Get(e.Identifier)
			require.True(t, ok)
			require.Equal(t, e, actual)
		}
	}
}

// testRetrievableInRange is a test helper that evaluates that all entities starting from given index are retrievable from Cache.
func testRetrievableFrom(t *testing.T, bd *Cache[*unittest.MockEntity], entities []*unittest.MockEntity, from int) {
	testRetrievableInRange(t, bd, entities, from, len(entities))
}

// testRetrievableInRange is a test helper that evaluates within given range [from, to) are retrievable from Cache.
func testRetrievableInRange(t *testing.T, bd *Cache[*unittest.MockEntity], entities []*unittest.MockEntity, from int, to int) {
	for i := range entities {
		expected := entities[i]
		actual, ok := bd.Get(expected.Identifier)
		if i < from || i >= to {
			require.False(t, ok, i)
			require.Nil(t, actual)
		} else {
			require.True(t, ok)
			require.Equal(t, expected, actual)
		}
	}
}

// testRemoveAtRandom is a test helper removes specified number of entities from Cache at random.
func testRemoveAtRandom(t *testing.T, bd *Cache[*unittest.MockEntity], entities []*unittest.MockEntity, count int) {
	for removedCount := 0; removedCount < count; {
		unittest.RequireReturnsBefore(t, func() {
			index := rand.Int() % len(entities)
			expected, removed := bd.Remove(entities[index].Identifier)
			if !removed {
				return
			}
			require.Equal(t, entities[index], expected)
			removedCount++
			// size sanity check after removal
			require.Equal(t, bd.Size(), uint(len(entities)-removedCount))
		}, 100*time.Millisecond, "could not find element to remove")
	}
}

// testRemoveRange is a test helper that removes specified range of entities from Cache.
func testRemoveRange(t *testing.T, bd *Cache[*unittest.MockEntity], entities []*unittest.MockEntity, from int, to int) {
	for i := from; i < to; i++ {
		expected, removed := bd.Remove(entities[i].Identifier)
		require.True(t, removed)
		require.Equal(t, entities[i], expected)
		// size sanity check after removal
		require.Equal(t, bd.Size(), uint(len(entities)-(i-from)-1))
	}
}

// testCheckRangeRemoved is a test helper that evaluates the specified range of entities have been removed from Cache.
func testCheckRangeRemoved(t *testing.T, bd *Cache[*unittest.MockEntity], entities []*unittest.MockEntity, from int, to int) {
	for i := from; i < to; i++ {
		// both removal and retrieval must fail
		expected, removed := bd.Remove(entities[i].Identifier)
		require.False(t, removed)
		require.Nil(t, expected)

		expected, exists := bd.Get(entities[i].Identifier)
		require.False(t, exists)
		require.Nil(t, expected)
	}
}

// testMapMatchFrom is a test helper that checks entities are retrievable from entitiesMap starting specified index.
func testMapMatchFrom(t *testing.T, entitiesMap map[flow.Identifier]*unittest.MockEntity, entities []*unittest.MockEntity, from int) {
	require.Len(t, entitiesMap, len(entities)-from)

	for i := range entities {
		expected := entities[i]
		actual, ok := entitiesMap[expected.Identifier]
		if i < from {
			require.False(t, ok, i)
			require.Nil(t, actual)
		} else {
			require.True(t, ok)
			require.Equal(t, expected, actual)
		}
	}
}

// testEntitiesMatchFrom is a test helper that checks entities are retrievable from given list starting specified index.
func testEntitiesMatchFrom(t *testing.T, expectedEntities []*unittest.MockEntity, actualEntities []*unittest.MockEntity, from int) {
	require.Len(t, expectedEntities, len(actualEntities)-from)

	for i, actual := range actualEntities {
		if i < from {
			require.NotContains(t, expectedEntities, actual)
		} else {
			require.Contains(t, expectedEntities, actual)
		}
	}
}

// testIdentifiersMatchFrom is a test helper that checks identifiers of entities are retrievable from given list starting specified index.
func testIdentifiersMatchFrom(t *testing.T, expectedIdentifiers flow.IdentifierList, actualEntities []*unittest.MockEntity, from int) {
	require.Len(t, expectedIdentifiers, len(actualEntities)-from)

	for i, actual := range actualEntities {
		if i < from {
			require.NotContains(t, expectedIdentifiers, actual.Identifier)
		} else {
			require.Contains(t, expectedIdentifiers, actual.Identifier)
		}
	}
}

// testMapMatchFrom is a test helper that checks specified number of entities are retrievable from entitiesMap.
func testMapMatchCount(t *testing.T, entitiesMap map[flow.Identifier]*unittest.MockEntity, entities []*unittest.MockEntity, count int) {
	require.Len(t, entitiesMap, count)
	actualCount := 0
	for i := range entities {
		expected := entities[i]
		actual, ok := entitiesMap[expected.Identifier]
		if !ok {
			continue
		}
		require.Equal(t, expected, actual)
		actualCount++
	}
	require.Equal(t, count, actualCount)
}

// testEntitiesMatchCount is a test helper that checks specified number of entities are retrievable from given list.
func testEntitiesMatchCount(t *testing.T, expectedEntities []*unittest.MockEntity, actualEntities []*unittest.MockEntity, count int) {
	entitiesMap := make(map[flow.Identifier]*unittest.MockEntity)

	// converts expected entities list to a map in order to utilize a test helper.
	for _, expected := range expectedEntities {
		entitiesMap[expected.Identifier] = expected
	}

	testMapMatchCount(t, entitiesMap, actualEntities, count)
}

// testIdentifiersMatchCount is a test helper that checks specified number of entities are retrievable from given list.
func testIdentifiersMatchCount(t *testing.T, expectedIdentifiers flow.IdentifierList, actualEntities []*unittest.MockEntity, count int) {
	idMap := make(map[flow.Identifier]struct{})

	// converts expected identifiers to a map.
	for _, expectedId := range expectedIdentifiers {
		idMap[expectedId] = struct{}{}
	}

	require.Len(t, idMap, count)
	actualCount := 0
	for _, e := range actualEntities {
		_, ok := idMap[e.Identifier]
		if !ok {
			continue
		}
		actualCount++
	}
	require.Equal(t, count, actualCount)
}

// testRetrievableCount is a test helper that checks the number of retrievable entities from backdata exactly matches
// the expectedCount.
func testRetrievableCount(t *testing.T, bd *Cache[*unittest.MockEntity], entities []*unittest.MockEntity, expectedCount uint64) {
	actualCount := 0

	for i := range entities {
		expected := entities[i]
		actual, ok := bd.Get(expected.Identifier)
		if !ok {
			continue
		}
		require.Equal(t, expected, actual)
		actualCount++
	}

	require.Equal(t, int(expectedCount), actualCount)
}
