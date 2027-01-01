package storage

import (
	"aerowrt/internal/model"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// ErrStoreAppeared: Load 时文件不存在(新建), Save 前文件却出现了
// (sysupgrade 恢复延迟/竞态)。此时拒绝保存, 调用方应重新 Load。
var ErrStoreAppeared = errors.New("store file appeared after fresh load; reload before saving")

// ErrStoreBlocked: 上次 Load 失败(损坏/读失败), 拒绝保存以免默认数据覆盖原文件。
var ErrStoreBlocked = errors.New("store load failed earlier; refusing to save over existing file")

type StoreData struct {
	Settings      model.SystemSettings  `json:"settings"`
	Nodes         []model.Node          `json:"nodes"`
	Subscriptions []model.Subscription  `json:"subscriptions"`
	Groups        []model.OutboundGroup `json:"groups"`
}

type Storage struct {
	mu       sync.RWMutex
	filePath string
	// fresh: 最近一次 Load 时文件不存在, 返回的是默认数据(新建标记)。
	// fresh 状态下 Save 前若文件已出现, 拒绝覆盖(见 ErrStoreAppeared)。
	fresh bool
	// blocked: 最近一次 Load 失败(损坏/读失败)。blocked 时 Save 一律拒绝,
	// 直到一次成功的 Load 解除, 防止默认数据冲掉原配置。
	blocked bool
}

func NewStorage(filePath string) *Storage {
	return &Storage{
		filePath: filePath,
	}
}

func (s *Storage) DefaultData() *StoreData {
	return &StoreData{
		Settings: model.SystemSettings{
			ActiveNodeID:        "node-hk",
			ActiveGroup:         "auto",
			RoutingMode:         "bypass_cn",
			DNSMode:             model.DNSModeMosDNS,
			MosDNSPort:          5335,
			HttpPort:            9099,
			TestURL:             "https://cp.cloudflare.com/generate_204",
			StrategyMode:        "manual",
			UrlTestIntervalMins: 10,
			AutoUpdateSubHours:  0,
			DirectDomains:       []string{},
			ProxyDomains:        []string{},
			DirectIPs:           []string{},
			ProxyIPs:            []string{},
		},
		Nodes: []model.Node{
			{
				ID:       "node-hk",
				Tag:      "🇭🇰 香港 01 [BGP专线]",
				Protocol: model.ProtocolVLESS,
				Server:   "hk.node.com",
				Port:     443,
				Security: "reality",
				DelayMs:  28,
			},
			{
				ID:       "node-jp",
				Tag:      "🇯🇵 日本 02 [原生流媒体]",
				Protocol: model.ProtocolSS,
				Server:   "jp.node.com",
				Port:     8388,
				DelayMs:  52,
			},
			{
				ID:       "node-sg",
				Tag:      "🇸🇬 新加坡 01 [优质线路]",
				Protocol: model.ProtocolTrojan,
				Server:   "sg.node.com",
				Port:     443,
				DelayMs:  64,
			},
		},
		Subscriptions: []model.Subscription{},
		Groups:        []model.OutboundGroup{},
	}
}

// Load 合同:
//   - 文件不存在: 返回默认数据并标记 fresh(新建), 不写文件。
//   - 文件存在但读失败/JSON 损坏/为空: 返回 (nil, err), 原文件原样保留,
//     损坏内容另备份为 store.json.corrupt-<时间>; 同时置 blocked,
//     之后 Save 拒绝执行, 绝不用默认数据覆盖。
//   - 成功: 返回解析数据, 清除 fresh/blocked。
func (s *Storage) Load() (*StoreData, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadLocked()
}

func (s *Storage) loadLocked() (*StoreData, error) {
	raw, err := os.ReadFile(s.filePath)
	if err != nil {
		if os.IsNotExist(err) {
			s.fresh = true
			s.blocked = false
			return s.DefaultData(), nil
		}
		s.blocked = true
		return nil, fmt.Errorf("read store %s: %w", s.filePath, err)
	}
	if len(raw) == 0 {
		s.blocked = true
		s.backupCorruptLocked(raw)
		return nil, fmt.Errorf("store %s is empty (corrupt), original kept", s.filePath)
	}
	var data StoreData
	if err := json.Unmarshal(raw, &data); err != nil {
		s.blocked = true
		s.backupCorruptLocked(raw)
		return nil, fmt.Errorf("parse store %s: %w (original kept, corrupt backup written)", s.filePath, err)
	}
	s.fresh = false
	s.blocked = false
	return &data, nil
}

// backupCorruptLocked 把损坏内容复制一份留档, 不动原文件。失败不掩盖主错误。
func (s *Storage) backupCorruptLocked(raw []byte) {
	name := fmt.Sprintf("%s.corrupt-%s", s.filePath, time.Now().Format("20060102-150405"))
	_ = os.WriteFile(name, raw, 0644)
}

// Save 合同:
//   - blocked(上次 Load 失败): 拒绝, 返回 ErrStoreBlocked, 不动文件。
//   - fresh(新建)但文件已出现: 拒绝, 返回 ErrStoreAppeared, 不动文件,
//     并置 blocked 直到重新 Load 成功。
//   - 正常: 先把现有文件轮转备份为 store.json.bak(上一版),
//     再 tmp+rename 原子写; 成功后清除 fresh。
func (s *Storage) Save(data *StoreData) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.blocked {
		return ErrStoreBlocked
	}
	if s.fresh {
		if _, err := os.Stat(s.filePath); err == nil {
			s.blocked = true
			return ErrStoreAppeared
		} else if !os.IsNotExist(err) {
			s.blocked = true
			return fmt.Errorf("stat store %s: %w", s.filePath, err)
		}
	}

	dir := filepath.Dir(s.filePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	raw, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}

	// 轮转上一版备份: 复制现有文件到 .bak, 复制失败则中止保存,
	// 宁可不写也不丢上一版。
	if prev, err := os.ReadFile(s.filePath); err == nil {
		if err := os.WriteFile(s.filePath+".bak", prev, 0644); err != nil {
			return fmt.Errorf("rotate store backup: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("read store before save: %w", err)
	}

	tmpFile := s.filePath + ".tmp"
	if err := os.WriteFile(tmpFile, raw, 0644); err != nil {
		return err
	}
	if err := os.Rename(tmpFile, s.filePath); err != nil {
		os.Remove(tmpFile)
		return err
	}
	s.fresh = false
	return nil
}
