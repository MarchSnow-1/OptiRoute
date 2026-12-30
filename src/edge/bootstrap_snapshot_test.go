// 本文件校验引导探测分组的生命周期和满载回退策略
// This file checks bootstrap group lifetime and overloaded route fallback
package edge

import (
	"encoding/json"
	"net"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/MarchSnow-1/OptiRoute/config"
	"github.com/MarchSnow-1/OptiRoute/protocol"
	"github.com/MarchSnow-1/OptiRoute/util"
)

func TestProbeGroupsSnapshot(t *testing.T) {
	cache := NewTopoCache("")
	if len(cache.probeGroups()) != 0 {
		t.Fatal("初始拓扑非空 / nonempty initial topology")
	}
	nodes := []protocol.NodeInfo{
		{IP: "192.0.2.1", ProbePort: 12000},
		{IP: "192.0.2.2", ProbePort: 12001, Items: []protocol.ProbeItemInfo{}},
		{IP: "192.0.2.3", Items: []protocol.ProbeItemInfo{
			{IP: "192.0.2.1", Proto: "udp", Port: 12000, Weight: 2},
			{IP: "192.0.2.1", Proto: "tcp", Port: 12000},
			{IP: "192.0.2.1", Proto: "udp", Port: 12001},
		}},
	}
	cache.Update(nodes)
	nodes[2].Items[0].Weight = 3
	cache.GetAll()[2].Items[0].Weight = 4
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			groups := cache.probeGroups()
			if len(groups) != 3 || len(groups[0].candidates) != 2 || groups[0].candidates[1].item.Weight != 2 {
				t.Error("探测分组错误 / unexpected probe groups")
			}
		})
	}
	wg.Wait()
	path := filepath.Join(t.TempDir(), "example.json")
	saved := NewTopoCache(path)
	saved.Update(nodes[2:])
	saved.Close()
	previous := cache.probeGroups()
	if err := cache.LoadFromFile(path); err != nil {
		t.Fatal(err)
	}
	if len(cache.probeGroups()[0].candidates) != 1 || len(previous[0].candidates) != 2 {
		t.Fatal("缓存重载未隔离快照 / reload did not isolate snapshots")
	}
	cache.Update(nil)
	if len(cache.probeGroups()) != 0 {
		t.Fatal("空拓扑保留了旧分组 / stale groups after empty update")
	}
}

// 同一连接使用下发编码时的拓扑，新连接使用更新后的拓扑
// Each connection keeps the topology used to issue its codes, while a new one sees updates
func TestBootstrapSnapshotAndFallback(t *testing.T) {
	cfg := &config.Config{}
	cfg.Self.UUID = "example"
	n := NewNode(cfg, "example")
	n.cc = newDispatchableClient()
	n.auth.UpdateSecret(make([]byte, 32), 60, 1)
	nodes := []protocol.NodeInfo{
		{UUID: "example-1", IP: "192.0.2.1", BWStatus: "overloaded", RTTToOriginMs: 1, Items: []protocol.ProbeItemInfo{{IP: "192.0.2.3", Proto: "icmp", Weight: 1}}},
		{UUID: "example-2", IP: "192.0.2.2", RTTToOriginMs: 5, Items: []protocol.ProbeItemInfo{{IP: "192.0.2.3", Proto: "icmp", Weight: 1}}},
	}
	n.topo.Update(nodes)
	previous := ""
	for _, target := range []string{"192.0.2.2", "192.0.2.1"} {
		server, client := net.Pipe()
		defer client.Close()
		go n.handleBootstrap(server)
		list, err := util.ReadFrame(client, time.Second)
		if err != nil {
			t.Fatal(err)
		}
		var items []protocol.ProbeItem
		if err = json.Unmarshal(list, &items); err != nil || len(items) != 1 || items[0].Code == previous {
			t.Fatal("探测编码异常 / unexpected probe code")
		}
		previous = items[0].Code
		nodes[1].BWStatus = "overloaded"
		n.topo.Update(nodes)
		data, err := json.Marshal([]protocol.ProbeResult{{Code: previous, RTTMs: 0}})
		if err != nil {
			t.Fatal(err)
		}
		if err = util.WriteFrameWithDeadline(client, data, time.Second); err != nil {
			t.Fatal(err)
		}
		reply, err := util.ReadFrame(client, time.Second)
		if err != nil {
			t.Fatal(err)
		}
		var redirect protocol.RedirectCommand
		if err = json.Unmarshal(reply, &redirect); err != nil || redirect.TargetIP != target {
			t.Fatalf("目标错误 / unexpected target %s, want %s", redirect.TargetIP, target)
		}
	}
}
