package service

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"

	"github.com/bytedance/gopkg/util/gopool"
)

const (
	pointPoolExpiryTickInterval = 1 * time.Minute
	pointPoolExpiryBatchSize    = 200
)

var (
	pointPoolExpiryOnce    sync.Once
	pointPoolExpiryRunning atomic.Bool
)

// StartPointPoolExpiryTask periodically closes point pools whose end time has
// passed and that opted into auto-close, refunding unclaimed budget to teachers.
func StartPointPoolExpiryTask() {
	pointPoolExpiryOnce.Do(func() {
		if !common.IsMasterNode {
			return
		}
		gopool.Go(func() {
			logger.LogInfo(context.Background(), common.LogText("point pool expiry task started: tick=%s", pointPoolExpiryTickInterval))
			ticker := time.NewTicker(pointPoolExpiryTickInterval)
			defer ticker.Stop()

			runPointPoolExpiryOnce()
			for range ticker.C {
				runPointPoolExpiryOnce()
			}
		})
	})
}

func runPointPoolExpiryOnce() {
	if !pointPoolExpiryRunning.CompareAndSwap(false, true) {
		return
	}
	defer pointPoolExpiryRunning.Store(false)

	ctx := context.Background()
	closed, err := model.AutoCloseExpiredPointPools(pointPoolExpiryBatchSize)
	if err != nil {
		logger.LogWarn(ctx, common.LogText("point pool expiry task failed: %v", err))
		return
	}
	if common.DebugEnabled && closed > 0 {
		logger.LogDebug(ctx, "point pool auto-close: closed_count=%d", closed)
	}
}
