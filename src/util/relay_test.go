// 本文件覆盖 Relay 的双向透传与字节计数，以及 RelayWithIdle 在空闲超时后关闭两侧连接的行为
// This file covers the bidirectional passthrough and byte counting of Relay, and the behaviour of RelayWithIdle closing both sides after the idle timeout

package util

import (
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

func TestRelayBidirectionalWithCounter(t *testing.T) {
	a1, a2 := net.Pipe()
	b1, b2 := net.Pipe()
	defer a1.Close()
	defer a2.Close()
	defer b1.Close()
	defer b2.Close()

	var counter atomic.Int64
	done := make(chan struct{})
	go func() {
		Relay(a1, b1, &counter)
		close(done)
	}()

	aToB := []byte("ping")
	bToA := []byte("pong")

	type result struct {
		got []byte
		err error
	}
	ch := make(chan result, 2)

	go func() {
		a2.Write(aToB)
		buf := make([]byte, 4)
		_, err := io.ReadFull(b2, buf)
		ch <- result{got: buf, err: err}
	}()
	go func() {
		b2.Write(bToA)
		buf := make([]byte, 4)
		_, err := io.ReadFull(a2, buf)
		ch <- result{got: buf, err: err}
	}()

	for i := 0; i < 2; i++ {
		r := <-ch
		if r.err != nil {
			t.Fatalf("relay read: %v", r.err)
		}
	}
	a1.Close()
	b1.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Relay did not exit after both sides closed")
	}
	if got := counter.Load(); got != int64(len(aToB)+len(bToA)) {
		t.Fatalf("counter = %d, want %d", got, len(aToB)+len(bToA))
	}
}

func TestRelayWithIdleClosesIdleConnections(t *testing.T) {
	a1, a2 := net.Pipe()
	b1, b2 := net.Pipe()
	defer a1.Close()
	defer a2.Close()
	defer b1.Close()
	defer b2.Close()

	done := make(chan struct{})
	go func() {
		RelayWithIdle(a1, b1, nil, 50*time.Millisecond)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("RelayWithIdle did not close idle connection")
	}

	if _, err := a2.Write([]byte("x")); err == nil {
		t.Fatal("expected write to closed relay side to fail")
	}
	if _, err := b2.Write([]byte("x")); err == nil {
		t.Fatal("expected write to closed relay side to fail")
	}
}

// 模拟最后一次读同时返回数据和 EOF，以及写入部分数据后出错
// Simulate data arriving with EOF and an error after a partial write
type relayEndpoint struct {
	net.Conn
	data    string
	got     string
	partial bool
}

func (c *relayEndpoint) Close() error { return nil }
func (c *relayEndpoint) Read(p []byte) (int, error) {
	n := copy(p, c.data)
	c.data = ""
	if c.partial && n > 0 {
		return n, nil
	}
	return n, io.EOF
}
func (c *relayEndpoint) Write(p []byte) (int, error) {
	if c.partial {
		c.got += string(p[:1])
		return 1, io.ErrClosedPipe
	}
	c.got += string(p)
	return len(p), nil
}

func TestRelayFinalReadAndPartialWrite(t *testing.T) {
	for _, partial := range []bool{false, true} {
		a, b := &relayEndpoint{data: "example", partial: partial}, &relayEndpoint{partial: partial}
		var count atomic.Int64
		Relay(a, b, &count)
		want := "example"
		if partial {
			want = "e"
		}
		if b.got != want || count.Load() != int64(len(want)) {
			t.Errorf("got %q (%d), want %q", b.got, count.Load(), want)
		}
	}
}

func BenchmarkRelayShort(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		Relay(&relayEndpoint{data: "example"}, &relayEndpoint{}, nil)
	}
}
