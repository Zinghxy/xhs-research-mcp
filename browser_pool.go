package main

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
	"github.com/xpzouying/headless_browser"
)

type BrowserManager struct {
	gate     chan struct{}
	mu       sync.Mutex
	browser  *headless_browser.Browser
	health   *rod.Browser
	idle     *time.Timer
	lastUsed time.Time
	closed   bool
}

func newBrowserManager() *BrowserManager {
	return &BrowserManager{gate: make(chan struct{}, 1)}
}

type browserLeaseKey struct{}

func (m *BrowserManager) withLease(ctx context.Context, fn func(context.Context) error) error {
	if ctx.Value(browserLeaseKey{}) == m {
		return fn(ctx)
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case m.gate <- struct{}{}:
	}
	defer func() { <-m.gate }()
	return fn(context.WithValue(ctx, browserLeaseKey{}, m))
}

func (m *BrowserManager) WithSession(ctx context.Context, fn func(*headless_browser.Browser) error) error {
	return m.withLease(ctx, func(ctx context.Context) error { return m.useBrowser(ctx, fn) })
}

func (m *BrowserManager) useBrowser(ctx context.Context, fn func(*headless_browser.Browser) error) (err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return fmt.Errorf("浏览器管理器已关闭")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if m.idle != nil {
		m.idle.Stop()
	}
	defer func() {
		if failure := recover(); failure != nil {
			m.resetLocked()
			err = fmt.Errorf("浏览器操作异常: %v", failure)
		}
		m.lastUsed = time.Now()
		used := m.lastUsed
		m.idle = time.AfterFunc(10*time.Minute, func() {
			m.mu.Lock()
			defer m.mu.Unlock()
			if m.lastUsed == used {
				m.resetLocked()
			}
		})
	}()
	if m.health != nil {
		probe, cancel := context.WithTimeout(ctx, 2*time.Second)
		_, probeErr := (proto.BrowserGetVersion{}).Call(m.health.Context(probe))
		cancel()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if probeErr != nil {
			m.resetLocked()
		}
	}
	if m.browser == nil {
		m.browser = newBrowser()
	}
	return fn(m.browser)
}

func (m *BrowserManager) WithPage(ctx context.Context, fn func(*rod.Page) error) error {
	return m.WithSession(ctx, func(b *headless_browser.Browser) error {
		if err := waitRequestInterval(ctx, m.lastUsed); err != nil {
			return err
		}
		page := b.NewPage()
		m.health = page.Browser()
		defer func() {
			if err := page.Close(); err != nil {
				m.resetLocked()
			}
		}()
		return fn(page.Context(ctx))
	})
}

func waitRequestInterval(ctx context.Context, lastUsed time.Time) error {
	lower, upper := delayMillis("XHS_MIN_DELAY_MS", 800), delayMillis("XHS_MAX_DELAY_MS", 1500)
	upper = max(lower, upper)
	target := lastUsed.Add(time.Duration(lower+rand.IntN(upper-lower+1)) * time.Millisecond)
	timer := time.NewTimer(time.Until(target))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return ctx.Err()
	}
}

func delayMillis(key string, fallback int) int {
	n, err := strconv.Atoi(os.Getenv(key))
	if err != nil || n < 0 || n > 60000 {
		return fallback
	}
	return n
}

func (m *BrowserManager) resetLocked() {
	if m.idle != nil {
		m.idle.Stop()
		m.idle = nil
	}
	if m.browser != nil {
		b := m.browser
		m.browser = nil
		m.health = nil
		func() {
			defer func() { _ = recover() }()
			b.Close()
		}()
	}
}

func (m *BrowserManager) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.resetLocked()
}

func (m *BrowserManager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed = true
	m.resetLocked()
}
