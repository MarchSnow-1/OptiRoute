// 本文件用真实 TCP 回环对比直连和单层转发，隔离引导与认证成本
// This file compares direct and relayed loopback TCP without bootstrap or authentication costs

package util

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"testing"
	"time"
)

// 两组都复用已建立的连接，按请求方向的有效载荷计算吞吐量，计时包含完整回显和校验
// Both cases reuse established connections and count request bytes while timing the full echo and validation
func BenchmarkTCPRelay(b *testing.B) {
	for _, size := range []int{64, 64 * 1024} {
		for _, path := range []string{"direct", "relay"} {
			b.Run(fmt.Sprintf("%s/%d", path, size), func(b *testing.B) {
				client, upstream := benchmarkTCPPair(b)
				if path == "relay" {
					downstream := upstream
					var outbound net.Conn
					outbound, upstream = benchmarkTCPPair(b)
					go Relay(downstream, outbound, nil)
				}
				done := make(chan error, 1)
				go func() {
					_, err := io.Copy(upstream, upstream)
					upstream.Close()
					done <- err
				}()
				payload := bytes.Repeat([]byte{0x57}, size)
				reply := make([]byte, size)
				b.SetBytes(int64(size))
				b.ReportAllocs()
				for b.Loop() {
					if _, err := client.Write(payload); err != nil {
						b.Fatal(err)
					}
					if _, err := io.ReadFull(client, reply); err != nil {
						b.Fatal(err)
					}
					if !bytes.Equal(reply, payload) {
						b.Fatal("回显不匹配 / echo mismatch")
					}
				}
				client.Close()
				if err := <-done; err != nil {
					b.Fatal(err)
				}
			})
		}
	}
}

func benchmarkTCPPair(b *testing.B) (net.Conn, net.Conn) {
	b.Helper()
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		b.Fatal(err)
	}
	defer listener.Close()
	if err := listener.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		b.Fatal(err)
	}
	client, err := net.DialTimeout("tcp4", listener.Addr().String(), 5*time.Second)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { client.Close() })
	peer, err := listener.Accept()
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { peer.Close() })
	for _, conn := range []net.Conn{client, peer} {
		if err := conn.SetDeadline(time.Now().Add(2 * time.Minute)); err != nil {
			b.Fatal(err)
		}
	}
	return client, peer
}
