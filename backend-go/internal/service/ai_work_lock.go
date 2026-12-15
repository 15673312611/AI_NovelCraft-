package service

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
)

// Limit dedicated MySQL connections so model workers leave room for writes and requests.
var aiWorkLockSlots = make(chan struct{}, 6)

// WithAIWorkLock keeps one execution per resource across backend instances.
// The non-blocking claim lets queued work retry without holding the request open.
func WithAIWorkLock(ctx context.Context, db *gorm.DB, key string, work func() error) (bool, error) {
	select {
	case aiWorkLockSlots <- struct{}{}:
	default:
		return false, nil
	}
	defer func() { <-aiWorkLockSlots }()
	acquired := false
	err := db.WithContext(ctx).Connection(func(conn *gorm.DB) (err error) {
		const lockName = "CONCAT(LEFT(SHA2(DATABASE(), 256), 24), ':', ?)"
		var locked int
		if err := conn.Raw("SELECT COALESCE(GET_LOCK("+lockName+", 0), 0)", key).Scan(&locked).Error; err != nil {
			return err
		}
		if locked != 1 {
			return nil
		}
		acquired = true
		defer func() {
			releaseCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			err = errors.Join(err, conn.WithContext(releaseCtx).Exec("DO RELEASE_LOCK("+lockName+")", key).Error)
		}()
		return work()
	})
	return acquired, err
}
