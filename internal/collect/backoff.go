package collect

import (
	"math/rand"
	"time"

	"officerwatch/internal/source"
)

// backoff 是"指数退避 + 抖动"。
//
// 2026-12 的事故：R2Z2 返回 429 后，采集器每 15 秒重试一次，连续 200+ 次。
// 对限流接口持续重试只会让封禁更难解除，而且日志/告警被刷满。
// 现在用指数退避：30s → 1m → 2m → 4m → 8m → 16m → 30m（封顶），带 ±20% 抖动
// 避免多实例同时重试（我们只有一个实例，但抖动也能错开上游的窗口）。
type backoff struct {
	base time.Duration
	max  time.Duration
	cur  time.Duration
	// rnd 允许测试注入确定性随机源。
	rnd func() float64
}

func newBackoff(base, max time.Duration) *backoff {
	return &backoff{base: base, max: max, rnd: rand.Float64}
}

// next 返回本次应等待的时长，并把内部状态推进一档。
func (b *backoff) next() time.Duration {
	if b.cur <= 0 {
		b.cur = b.base
	} else {
		b.cur *= 2
		if b.cur > b.max {
			b.cur = b.max
		}
	}
	d := b.cur
	if b.rnd != nil {
		// ±20% 抖动
		jitter := 0.8 + 0.4*b.rnd()
		d = time.Duration(float64(d) * jitter)
	}
	if d > b.max {
		d = b.max
	}
	if d < b.base/2 {
		d = b.base / 2
	}
	return d
}

// reset 在成功后复位（下次再从 base 开始）。
func (b *backoff) reset() { b.cur = 0 }

// current 返回当前档位（不推进），用于日志与状态页展示。
func (b *backoff) current() time.Duration {
	if b.cur <= 0 {
		return b.base
	}
	return b.cur
}

// nextWait 根据错误类型给出本次应等待的时长。
//
// 抽成纯函数是为了**能测**：限流（429）走长曲线并尊重上游 Retry-After，
// 其它网络错误走短曲线。2026-12 的 bug 就是这里没有区分，
// 429 也按 15 秒重试，越试越封。
func nextWait(err error, rate, net *backoff) time.Duration {
	if source.IsRateLimited(err) {
		w := rate.next()
		if ra := source.RetryAfterOf(err); ra > w {
			w = ra
		}
		return w
	}
	return net.next()
}
