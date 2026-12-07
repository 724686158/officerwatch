package source

import (
	"errors"
	"net/http"
	"testing"
	"time"
)

// TestRateLimitedErrorIsClassified 钉住"429 必须被识别为限流"。
//
// 2026-12 的事故把 429 当成普通网络错误：15 秒重试、告警写"查 DNS"。
func TestRateLimitedErrorIsClassified(t *testing.T) {
	rl := &RateLimitedError{Seq: 100898356, RetryAfter: 90 * time.Second}
	if !IsRateLimited(rl) {
		t.Fatal("IsRateLimited 没认出 *RateLimitedError")
	}
	if got := RetryAfterOf(rl); got != 90*time.Second {
		t.Fatalf("RetryAfterOf = %v，期望 90s", got)
	}
	if IsRateLimited(errors.New("connection reset")) {
		t.Fatal("普通网络错误不该被当成限流")
	}
	if got := RetryAfterOf(errors.New("x")); got != 0 {
		t.Fatalf("非限流错误的 RetryAfterOf 应为 0，得到 %v", got)
	}
	// 错误文案要能让人一眼看出是限流
	if got := rl.Error(); got != "sequence 100898356 HTTP 429（上游限流）" {
		t.Fatalf("Error() = %q", got)
	}
}

// TestParseRetryAfter 覆盖秒数与 HTTP 日期两种写法。
func TestParseRetryAfter(t *testing.T) {
	if got := parseRetryAfter("120"); got != 2*time.Minute {
		t.Fatalf("秒数解析 = %v，期望 2m", got)
	}
	if got := parseRetryAfter(""); got != 0 {
		t.Fatalf("空值应为 0，得到 %v", got)
	}
	if got := parseRetryAfter("垃圾"); got != 0 {
		t.Fatalf("非法值应为 0，得到 %v", got)
	}
	future := time.Now().Add(90 * time.Second).UTC().Format(http.TimeFormat)
	if got := parseRetryAfter(future); got < 60*time.Second || got > 100*time.Second {
		t.Fatalf("HTTP 日期解析 = %v，期望约 90s", got)
	}
	// 过去的日期 → 0（不要负数等待）
	past := time.Now().Add(-time.Hour).UTC().Format(http.TimeFormat)
	if got := parseRetryAfter(past); got != 0 {
		t.Fatalf("过去的日期应为 0，得到 %v", got)
	}
}
