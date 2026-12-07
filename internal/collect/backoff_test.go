package collect

import (
	"errors"
	"testing"
	"time"

	"officerwatch/internal/source"
)

// TestBackoffGrowsAndCaps 钉住"429 时不能 15 秒重试一次"这条铁律。
//
// 2026-12 的事故：限流后每 15 秒重试，连续 200+ 次，告警刷屏且限流更难解除。
// 现在必须是 30s → 1m → 2m → … → 30m 封顶。
func TestBackoffGrowsAndCaps(t *testing.T) {
	b := newBackoff(30*time.Second, 30*time.Minute)
	b.rnd = func() float64 { return 0.5 } // 抖动系数 = 1.0，便于断言

	want := []time.Duration{
		30 * time.Second, time.Minute, 2 * time.Minute, 4 * time.Minute,
		8 * time.Minute, 16 * time.Minute, 30 * time.Minute, 30 * time.Minute,
	}
	for i, w := range want {
		if got := b.next(); got != w {
			t.Fatalf("第 %d 次退避 = %v，期望 %v", i+1, got, w)
		}
	}
	// 复位后回到最小值
	b.reset()
	if got := b.next(); got != 30*time.Second {
		t.Fatalf("reset 后应回到 30s，得到 %v", got)
	}
}

// TestBackoffJitterBounds 抖动必须在 ±20% 以内（不能把退避抖没了）。
func TestBackoffJitterBounds(t *testing.T) {
	b := newBackoff(30*time.Second, 30*time.Minute)
	for i := 0; i < 50; i++ {
		d := b.next()
		if d < 24*time.Second || d > 36*time.Second {
			t.Fatalf("第一次退避带抖动后 = %v，超出 [24s, 36s]", d)
		}
		b.reset()
	}
}

// TestNextWaitClassifiesRateLimit 钉住"429 走长退避、尊重 Retry-After"。
//
// 变异：若把 429 当成普通错误（返回 15s 短曲线），这里必红。
func TestNextWaitClassifiesRateLimit(t *testing.T) {
	rate := newBackoff(30*time.Second, 30*time.Minute)
	netw := newBackoff(15*time.Second, 5*time.Minute)
	rate.rnd = func() float64 { return 0.5 }
	netw.rnd = func() float64 { return 0.5 }

	// 普通网络错误：15s → 30s（短曲线）
	if got := nextWait(errors.New("connection reset"), rate, netw); got != 15*time.Second {
		t.Fatalf("网络错误首次退避 = %v，期望 15s", got)
	}
	if got := nextWait(errors.New("connection reset"), rate, netw); got != 30*time.Second {
		t.Fatalf("网络错误第二次退避 = %v，期望 30s", got)
	}

	// 429 无 Retry-After：走 30s 起点
	rl := &source.RateLimitedError{Seq: 100898356}
	if got := nextWait(rl, rate, netw); got != 30*time.Second {
		t.Fatalf("429 首次退避 = %v，期望 30s", got)
	}
	// 429 带 Retry-After=90s：必须至少等 90s（不能只等退避曲线）
	rl2 := &source.RateLimitedError{Seq: 1, RetryAfter: 90 * time.Second}
	if got := nextWait(rl2, rate, netw); got < 90*time.Second {
		t.Fatalf("429 带 Retry-After 的等待 = %v，期望 ≥90s", got)
	}
}
