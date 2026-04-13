package service

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLockManager_BasicLockUnlock(t *testing.T) {
	lm := NewDisbursementLockManager()

	lm.Lock(1)
	lm.Unlock(1)

	lm.Lock(1)
	lm.Unlock(1)
}

func TestLockManager_DifferentIDs_NoContention(t *testing.T) {
	lm := NewDisbursementLockManager()

	var wg sync.WaitGroup
	var counter int32

	wg.Add(100)
	for i := 0; i < 100; i++ {
		go func(idx int) {
			defer wg.Done()
			id := uint(idx%26 + 1)
			lm.Lock(id)
			atomic.AddInt32(&counter, 1)
			lm.Unlock(id)
		}(i)
	}
	wg.Wait()

	assert.Equal(t, int32(100), counter, "all goroutines should complete")
}

func TestLockManager_SameID_Serialized(t *testing.T) {
	lm := NewDisbursementLockManager()

	const goroutines = 50
	var wg sync.WaitGroup
	var maxConcurrent int32
	var currentConcurrent int32

	wg.Add(goroutines)
	for i := 0; i < goroutines; i++ {
		go func() {
			defer wg.Done()
			lm.Lock(999)
			defer lm.Unlock(999)

			cur := atomic.AddInt32(&currentConcurrent, 1)
			if cur > atomic.LoadInt32(&maxConcurrent) {
				atomic.StoreInt32(&maxConcurrent, cur)
			}
			atomic.AddInt32(&currentConcurrent, -1)
		}()
	}
	wg.Wait()

	assert.Equal(t, int32(1), maxConcurrent,
		"only one goroutine should hold the lock at a time")
}

func TestLockManager_TryLock_Success(t *testing.T) {
	lm := NewDisbursementLockManager()

	acquired := lm.TryLock(100)
	assert.True(t, acquired, "should acquire lock on first try")

	lm.Unlock(100)
}

func TestLockManager_TryLock_AlreadyHeld(t *testing.T) {
	lm := NewDisbursementLockManager()

	acquired := lm.TryLock(200)
	assert.True(t, acquired)

	acquiredAgain := lm.TryLock(200)
	assert.False(t, acquiredAgain, "should not acquire lock when already held")

	lm.Unlock(200)

	acquiredAfterUnlock := lm.TryLock(200)
	assert.True(t, acquiredAfterUnlock, "should acquire lock after unlock")
	lm.Unlock(200)
}

func TestLockManager_TryLock_ConcurrentOnSameID(t *testing.T) {
	lm := NewDisbursementLockManager()

	const goroutines = 100
	var wg sync.WaitGroup
	var acquired int32

	wg.Add(goroutines)
	for i := 0; i < goroutines; i++ {
		go func() {
			defer wg.Done()
			if lm.TryLock(300) {
				atomic.AddInt32(&acquired, 1)
				lm.Unlock(300)
			}
		}()
	}
	wg.Wait()

	assert.GreaterOrEqual(t, acquired, int32(1), "at least one goroutine should acquire the lock")
}

func TestLockManager_MixedIDs_Isolation(t *testing.T) {
	lm := NewDisbursementLockManager()

	lm.Lock(400)

	acquired := lm.TryLock(500)
	assert.True(t, acquired, "different IDs should be independently lockable")

	lm.Unlock(400)
	lm.Unlock(500)
}
