// 本文件通过真实 TCP 连接验证长度帧边界并测量连续帧的收发成本
// This file verifies framing boundaries and measures successive frames over real TCP
package util

import (
	"bytes"
	"fmt"
	"testing"
)

func TestTCPFrameBoundaries(t *testing.T) {
	sender, receiver := benchmarkTCPPair(t)
	frames := [][]byte{nil, []byte("example"), bytes.Repeat([]byte{0xab}, MaxFrameSize), []byte("end")}
	done := make(chan error, 1)
	go func() {
		defer sender.Close()
		for _, p := range frames {
			if err := WriteFrame(sender, p); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	for _, want := range frames {
		got, err := ReadFrame(receiver, 0)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("frame %d: got %d, err %v", len(want), len(got), err)
		}
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func BenchmarkTCPFrame(b *testing.B) {
	for _, size := range []int{128, 1024, 16384} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			sender, receiver := benchmarkTCPPair(b)
			data := bytes.Repeat([]byte{0xab}, size)
			b.ReportAllocs()
			b.SetBytes(int64(size))
			for b.Loop() {
				if err := WriteFrame(sender, data); err != nil {
					b.Fatal(err)
				}
				got, err := ReadFrame(receiver, 0)
				if err != nil || !bytes.Equal(got, data) {
					b.Fatal(err)
				}
			}
		})
	}
}
