// 本文件验证业务监听期间的源站监控和空闲监听取消，避免退出依赖新的网络请求
// This file verifies live origin monitoring and cancellation of idle listeners without additional traffic
package edge

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/MarchSnow-1/OptiRoute/config"
)

func TestEdgeMonitorWhileAccepting(t *testing.T) {
	origin, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer origin.Close()
	if err := origin.SetDeadline(time.Now().Add(6 * time.Second)); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{}
	cfg.Remote.OriginAddr = "127.0.0.1"
	cfg.Remote.OriginPort = origin.Addr().(*net.TCPAddr).Port
	cfg.Self.RTTWindowS = 3
	cfg.Self.MonitorProbeTimeoutMs = 1000
	n := NewNode(cfg, "example")
	n.monitor = NewMonitor(n)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- n.serve(ctx) }()
	// 第二次探测证明第一次记录结果时没有重复获取监控锁
	// A second probe checks that recording the first result did not deadlock the monitor
	for range 2 {
		c, err := origin.Accept()
		if err != nil {
			t.Fatal(err)
		}
		c.Close()
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("空闲监听未退出 / idle listener did not stop")
	}
	if len(n.monitor.probeResults) < 1 || !n.monitor.probeResults[0] {
		t.Fatal("缺少成功的源站探测 / missing successful origin probe")
	}
}

func TestCanceledProbeListeners(t *testing.T) {
	n := NewNode(&config.Config{}, "example")
	for name, run := range map[string]func(context.Context){"udp": n.runProbeUDPServer, "tcp": n.runProbeTCPServer} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			done := make(chan struct{})
			go func() { defer close(done); run(ctx) }()
			select {
			case <-done:
			case <-time.After(2 * time.Second):
				t.Fatal("探测监听未退出 / probe listener did not stop")
			}
		})
	}
}
