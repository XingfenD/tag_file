package eventbus_test

import (
	"testing"

	"github.com/XingfenD/tag_file/internal/eventbus"
)

func TestBusDeliversOneSignal(t *testing.T) {
	var b eventbus.Bus
	ch, cancel := b.Subscribe()
	defer cancel()

	b.Publish()
	select {
	case <-ch:
	default:
		t.Fatal("Publish 后订阅者没收到信号")
	}
}

func TestBusCoalescesBurst(t *testing.T) {
	var b eventbus.Bus
	ch, cancel := b.Subscribe()
	defer cancel()

	b.Publish()
	b.Publish()
	b.Publish()
	select {
	case <-ch:
	default:
		t.Fatal("连发 3 次后信号丢失")
	}
	select {
	case <-ch:
		t.Fatal("连发 3 次应合并为 1 个信号, 却收到第二个")
	default:
	}
}

func TestBusFansOut(t *testing.T) {
	var b eventbus.Bus
	ch1, cancel1 := b.Subscribe()
	ch2, cancel2 := b.Subscribe()
	ch3, cancel3 := b.Subscribe()
	defer cancel2()
	defer cancel3()

	b.Publish()
	for i, ch := range []<-chan struct{}{ch1, ch2, ch3} {
		select {
		case <-ch:
		default:
			t.Fatalf("订阅者 %d 没收到广播", i+1)
		}
	}

	// 退订一个不影响其余。
	cancel1()
	b.Publish()
	select {
	case <-ch1:
		t.Fatal("已退订的订阅者仍收到广播")
	default:
	}
	for i, ch := range []<-chan struct{}{ch2, ch3} {
		select {
		case <-ch:
		default:
			t.Fatalf("订阅者 %d 被误伤", i+2)
		}
	}
}

func TestBusPublishNeverBlocksAfterCancel(t *testing.T) {
	var b eventbus.Bus
	ch, cancel := b.Subscribe()
	cancel()
	cancel() // 幂等

	b.Publish() // 无订阅者也必须立刻返回
	select {
	case <-ch:
		t.Fatal("cancel 之后仍在收信号")
	default:
	}
}

func TestBusSubscribeAfterPublish(t *testing.T) {
	// Publish 时没有订阅者不积压信号：之后的 Subscribe 收不到历史事件。
	var b eventbus.Bus
	b.Publish()
	ch, cancel := b.Subscribe()
	defer cancel()
	select {
	case <-ch:
		t.Fatal("订阅不应收到之前的 Publish")
	default:
	}
}
