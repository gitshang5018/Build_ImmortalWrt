package storage

import (
	"aerowrt/internal/model"
	"os"
	"path/filepath"
	"testing"
)

func TestStorageLoadDefaultAndSave(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "aerowrt_test_*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	testFile := filepath.Join(tmpDir, "store.json")
	store := NewStorage(testFile)

	// Test loading when file does not exist
	data, err := store.Load()
	if err != nil {
		t.Fatalf("Failed to load default: %v", err)
	}
	if len(data.Nodes) != 3 {
		t.Errorf("Expected 3 default nodes, got %d", len(data.Nodes))
	}

	// Add a node and save
	data.Nodes = append(data.Nodes, model.Node{
		ID:       "node-custom",
		Tag:      "Custom Node",
		Protocol: model.ProtocolVLESS,
		Server:   "1.2.3.4",
		Port:     443,
	})

	if err := store.Save(data); err != nil {
		t.Fatalf("Failed to save data: %v", err)
	}

	// Reload and verify
	loaded, err := store.Load()
	if err != nil {
		t.Fatalf("Failed to reload data: %v", err)
	}
	if len(loaded.Nodes) != 4 {
		t.Errorf("Expected 4 nodes after reload, got %d", len(loaded.Nodes))
	}
	if loaded.Nodes[3].ID != "node-custom" {
		t.Errorf("Expected last node to be 'node-custom', got %s", loaded.Nodes[3].ID)
	}
}

// 合同: 损坏 JSON 时 Load 返回错误、不返回默认数据, 原文件保留并备份 corrupt-*;
// 之后 Save 必须拒绝, 不得用默认数据覆盖原文件。
func TestLoadCorruptRefusesSaveAndBacksUp(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "store.json")
	if err := os.WriteFile(file, []byte("{not json"), 0644); err != nil {
		t.Fatal(err)
	}
	store := NewStorage(file)
	data, err := store.Load()
	if err == nil {
		t.Fatal("expected error on corrupt JSON")
	}
	if data != nil {
		t.Fatal("corrupt load must not return default data")
	}
	if err := store.Save(store.DefaultData()); err == nil {
		t.Fatal("save after corrupt load must be refused")
	}
	raw, _ := os.ReadFile(file)
	if string(raw) != "{not json" {
		t.Fatalf("original file overwritten: %s", raw)
	}
	matches, _ := filepath.Glob(file + ".corrupt-*")
	if len(matches) != 1 {
		t.Fatalf("expected 1 corrupt backup, got %v", matches)
	}
}

// 合同: 空文件视为损坏, 同样拒绝覆盖。
func TestLoadEmptyFileIsCorrupt(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "store.json")
	os.WriteFile(file, []byte{}, 0644)
	store := NewStorage(file)
	if _, err := store.Load(); err == nil {
		t.Fatal("empty file must be treated as corrupt")
	}
	if err := store.Save(store.DefaultData()); err == nil {
		t.Fatal("save after empty-file load must be refused")
	}
}

// 合同: Save 前轮转上一版到 store.json.bak。
func TestSaveRotatesBackup(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "store.json")
	store := NewStorage(file)
	data, err := store.Load() // 不存在 -> 默认(新建)
	if err != nil {
		t.Fatal(err)
	}
	data.Settings.ActiveNodeID = "first"
	if err := store.Save(data); err != nil {
		t.Fatal(err)
	}
	data.Settings.ActiveNodeID = "second"
	if err := store.Save(data); err != nil {
		t.Fatal(err)
	}
	bak, err := os.ReadFile(file + ".bak")
	if err != nil {
		t.Fatalf("bak missing: %v", err)
	}
	if !contains(string(bak), "first") {
		t.Fatalf("bak should hold previous version, got %s", bak)
	}
	cur, _ := os.ReadFile(file)
	if !contains(string(cur), "second") {
		t.Fatalf("current should hold second, got %s", cur)
	}
}

// 合同: Load 时文件不存在(新建标记), Save 前文件出现(恢复延迟/竞态):
// 不得覆盖出现的文件, Save 返回错误; 重新 Load 后可正常保存。
func TestSaveRefusesWhenFileAppearsAfterFreshLoad(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "store.json")
	store := NewStorage(file)
	data, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	// 模拟 sysupgrade 恢复延迟: 真实配置随后出现
	real := `{"settings":{"active_node_id":"real-node"},"nodes":[],"subscriptions":[],"groups":[]}`
	if err := os.WriteFile(file, []byte(real), 0644); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(data); err == nil {
		t.Fatal("save must refuse when file appeared after fresh load")
	}
	raw, _ := os.ReadFile(file)
	if string(raw) != real {
		t.Fatalf("appeared file overwritten: %s", raw)
	}
	// 重新 Load 拿到真实配置后, 保存恢复正常
	loaded, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Settings.ActiveNodeID != "real-node" {
		t.Fatalf("expected real-node, got %q", loaded.Settings.ActiveNodeID)
	}
	if err := store.Save(loaded); err != nil {
		t.Fatalf("save after reload should work: %v", err)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// 存量 store 里已删除设置项的残留字段加载时忽略, 不得冲掉其他设置与节点
func TestLoadIgnoresUnknownSettingsFields(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "store.json")
	raw := `{"settings":{"active_node_id":"n1","routing_mode":"global","removed_option_a":true,"removed_option_b":true,"http_port":9099},"nodes":[{"id":"n1","tag":"N1","protocol":"vless","server":"203.0.113.1","port":443}],"subscriptions":[],"groups":[]}`
	if err := os.WriteFile(testFile, []byte(raw), 0644); err != nil {
		t.Fatal(err)
	}
	data, err := NewStorage(testFile).Load()
	if err != nil {
		t.Fatalf("含残留字段的 store 应正常加载: %v", err)
	}
	if data.Settings.ActiveNodeID != "n1" || data.Settings.RoutingMode != "global" || data.Settings.HttpPort != 9099 {
		t.Errorf("其他设置被冲掉: %+v", data.Settings)
	}
	if len(data.Nodes) != 1 || data.Nodes[0].ID != "n1" {
		t.Errorf("节点被冲掉: %+v", data.Nodes)
	}
}
