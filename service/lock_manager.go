package service

import "sync"

// DisbursementLockManager provides in-memory per-disbursement locking
// to prevent goroutine-level races before the DB transaction is even started.
// This is a complement to the DB-level SELECT FOR UPDATE — it reduces
// unnecessary DB contention under high concurrency.
type DisbursementLockManager struct {
	mu    sync.Mutex
	locks map[uint]*sync.Mutex
}

func NewDisbursementLockManager() *DisbursementLockManager {
	return &DisbursementLockManager{
		locks: make(map[uint]*sync.Mutex),
	}
}

func (lm *DisbursementLockManager) Lock(id uint) {
	lm.mu.Lock()
	lock, exists := lm.locks[id]
	if !exists {
		lock = &sync.Mutex{}
		lm.locks[id] = lock
	}
	lm.mu.Unlock()

	lock.Lock()
}

func (lm *DisbursementLockManager) Unlock(id uint) {
	lm.mu.Lock()
	lock, exists := lm.locks[id]
	lm.mu.Unlock()

	if exists {
		lock.Unlock()
	}
}

// TryLock attempts to acquire the lock without blocking.
// Returns true if the lock was acquired, false if already held.
func (lm *DisbursementLockManager) TryLock(id uint) bool {
	lm.mu.Lock()
	lock, exists := lm.locks[id]
	if !exists {
		lock = &sync.Mutex{}
		lm.locks[id] = lock
	}
	lm.mu.Unlock()

	return lock.TryLock()
}
