//go:build remarkable

package main

import (
	"context"
	"log"
	"os"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Sleep and stalled operations.
//
// When the tablet sleeps, every process freezes and Wi-Fi goes off. On waking, a download in progress may carry on, fail, or wait for
// data that never comes; a command that waits forever would leave the plan "Applying" for good. So the backend watches its operations:
// one that reports nothing (no output, progress or hook, and no question waiting for an answer) for stallLimit is cancelled and reported
// as stalled (op:stalled, then its op:done; a plan fails with stallMessage). Time is measured with Go's monotonic clock, which on Linux
// does not advance while the system is suspended, so the time asleep never counts: only time awake with nothing happening does.
//
// And the backend keeps the tablet awake only while something runs. reManager's connect starts keep-awake for as long as it is
// connected (Settings › Prevent sleep, on by default), which on the tablet would be as long as the backend lives, idle minutes included.
// keepAwakeWhileBusy turns it on while an operation or plan runs and off otherwise, if the setting is on. The power button still sleeps
// the tablet; the watchdog is for that.

const eventOperationStalled = "op:stalled"

// defaultStallLimit is far above the longest silence a working operation has: the hashtable rebuild reports nothing for about a minute.
const defaultStallLimit = 10 * time.Minute

const stallMessage = "Nothing happened for a long time, so reManager stopped waiting. A download may have been cut off, for example when the tablet went to sleep. Check Wi-Fi and apply the changes again."

// networkHint follows a download error, which on its own reads like "failed to download jq: context canceled".
const networkHint = " The network went away during a download, for example when the tablet went to sleep. Check Wi-Fi and apply the changes again."

// explainNetworkError adds networkHint to an error from a download cut off: stalled (the 60 s guard cancels it), dropped or refused.
func explainNetworkError(message string) string {
	lower := strings.ToLower(message)
	if !strings.Contains(lower, "download") {
		return message
	}
	for _, sign := range []string{"context canceled", "deadline exceeded", "unexpected eof", "connection reset", "connection refused",
		"i/o timeout", "no such host", "network is unreachable", "broken pipe", "tls handshake timeout"} {
		if strings.Contains(lower, sign) {
			return message + "." + networkHint
		}
	}
	return message
}

type stalledEvent struct {
	ID      string `json:"id"`
	Message string `json:"message"`
}

// stallLimit is defaultStallLimit, or REMANAGER_STALL_LIMIT (a Go duration) for tests.
func stallLimit() time.Duration {
	if d, err := time.ParseDuration(os.Getenv("REMANAGER_STALL_LIMIT")); err == nil && d > 0 {
		return d
	}
	return defaultStallLimit
}

// checkStalls cancels every operation that has reported nothing for limit, and is not waiting for an answer.
func (b *appLoadBridge) checkStalls(limit time.Duration) {
	b.mu.Lock()
	var stalled []string
	for id, op := range b.running {
		if op.Prompt == nil && !op.Stalled && !op.lastActivity.IsZero() && time.Since(op.lastActivity) >= limit {
			op.Stalled = true
			stalled = append(stalled, id)
		}
	}
	b.mu.Unlock()
	for _, id := range stalled {
		log.Printf("operation %s reported nothing for %v: cancelling it", id, limit)
		b.broadcast(msgEvent, &application.CustomEvent{Name: eventOperationStalled, Data: stalledEvent{ID: id, Message: stallMessage}})
		if b.services != nil {
			b.services.operations.CancelOperation(id)
		}
	}
}

func (b *appLoadBridge) watchStalls(ctx context.Context, limit time.Duration) {
	tick := time.NewTicker(min(limit/4, 15*time.Second))
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			b.checkStalls(limit)
		}
	}
}

// sleepPreventer is OSService's keep-awake.
type sleepPreventer interface {
	preventingSleep() bool
	startPreventSleep() error
	stopPreventSleep() error
}

func (s *OSService) preventingSleep() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.preventSleepStop != nil
}

// syncKeepAwake turns keep-awake on when wanted and off when not, whoever turned it on (reManager's connect does too).
func syncKeepAwake(p sleepPreventer, want bool) {
	switch on := p.preventingSleep(); {
	case want && !on:
		if err := p.startPreventSleep(); err != nil {
			log.Printf("keep-awake: %v", err)
		}
	case !want && on:
		p.stopPreventSleep()
	}
}

func keepAwakeWhileBusy(ctx context.Context, p sleepPreventer, busy, enabled func() bool, every time.Duration) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		syncKeepAwake(p, busy() && enabled())
		select {
		case <-ctx.Done():
			syncKeepAwake(p, false)
			return
		case <-tick.C:
		}
	}
}
