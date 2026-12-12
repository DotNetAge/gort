package gateway

import (
	"context"
	"testing"
	"time"
)

// TestNotifySurvivesStaleWriteDeadline 复现并锁定真机缺陷：
// writeLoop 每次心跳/写帧前都会 SetWriteDeadline(now+10s)，写完后不清除。
// 若 Notify 绕过 writeLoop 直接写连接，就会在心跳之后的窗口里稳定拿到
// "i/o timeout"（TUI 回答 AskUser 多题时超时提交、会话卡在 ask_user_pending 即此因）。
// 修复后出站帧统一进 send 通道，由 writeLoop 重设截止时间，故哪怕连接上留着
// 一个已过期的写截止时间，Notify 仍必须成功。
func TestNotifySurvivesStaleWriteDeadline(t *testing.T) {
	env := setupTestEnv(t)

	c := NewClient("ws://" + env.addr + "/ws")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := c.Connect(ctx); err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer c.Close()

	// 模拟心跳写过之后遗留在连接上的过期截止时间。
	if err := c.conn.SetWriteDeadline(time.Now().Add(-time.Second)); err != nil {
		t.Fatalf("set stale deadline: %v", err)
	}

	if err := c.Notify("user.message", map[string]string{"text": "hello"}); err != nil {
		t.Fatalf("notify after stale deadline must succeed, got: %v", err)
	}

	// 连续多条也不应受影响（队列帧由 writeLoop 逐帧写出）。
	for i := 0; i < 5; i++ {
		if err := c.Notify("user.message", map[string]string{"text": "again"}); err != nil {
			t.Fatalf("notify #%d failed: %v", i, err)
		}
	}
}

// TestNotifyAfterClose 返回错误而不是 panic 或永久阻塞。
func TestNotifyAfterClose(t *testing.T) {
	env := setupTestEnv(t)

	c := NewClient("ws://" + env.addr + "/ws")
	if err := c.Connect(context.Background()); err != nil {
		t.Fatalf("connect: %v", err)
	}
	c.Close()

	if err := c.Notify("user.message", map[string]string{"text": "x"}); err == nil {
		t.Fatal("notify after close must fail")
	}
}
