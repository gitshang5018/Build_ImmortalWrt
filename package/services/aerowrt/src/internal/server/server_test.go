package server

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"aerowrt/internal/core"
	"aerowrt/internal/model"
)

func TestStatusAPI(t *testing.T) {
	srv := NewServer(model.SystemSettings{HttpPort: 9099, MosDNSPort: 5335, RoutingMode: "bypass_cn"})
	req := httptest.NewRequest("GET", "/api/status", nil)
	w := httptest.NewRecorder()

	srv.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	var resp map[string]interface{}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode failed: %v", err)
	}

	if resp["mosdns_port"] != float64(5335) || resp["status"] != "running" {
		t.Errorf("unexpected status response: %+v", resp)
	}
}

func TestNodesAndPingAPI(t *testing.T) {
	srv := NewServer(model.SystemSettings{HttpPort: 9099, MosDNSPort: 5335})
	srv.AddNode(model.Node{ID: "n1", Tag: "测试节点", Server: "127.0.0.1", Port: 80})

	// 1. GET /api/nodes
	reqNodes := httptest.NewRequest("GET", "/api/nodes", nil)
	wNodes := httptest.NewRecorder()
	srv.Handler().ServeHTTP(wNodes, reqNodes)

	if wNodes.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", wNodes.Code)
	}

	var nodes []model.Node
	if err := json.NewDecoder(wNodes.Body).Decode(&nodes); err != nil {
		t.Fatalf("decode nodes failed: %v", err)
	}
	if len(nodes) != 1 {
		t.Errorf("expected 1 node, got %d", len(nodes))
	}

	// 2. POST /api/nodes/ping
	reqPing := httptest.NewRequest("POST", "/api/nodes/ping", nil)
	wPing := httptest.NewRecorder()
	srv.Handler().ServeHTTP(wPing, reqPing)

	if wPing.Code != http.StatusOK {
		t.Fatalf("expected 200 on ping, got %d", wPing.Code)
	}
}

func TestAuthLoginAndPassword(t *testing.T) {
	srv := NewServer(model.SystemSettings{HttpPort: 9099})
	doReq := func(method, path string, body []byte, cookie string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		if cookie != "" {
			req.Header.Set("Cookie", cookie)
		}
		w := httptest.NewRecorder()
		srv.Handler().ServeHTTP(w, req)
		return w
	}
	decode := func(w *httptest.ResponseRecorder) map[string]interface{} {
		var m map[string]interface{}
		if err := json.NewDecoder(w.Body).Decode(&m); err != nil {
			t.Fatalf("decode failed: %v (body: %s)", err, w.Body.String())
		}
		return m
	}

	// 1. 未设密码: 状态为 password_set=false, 接口直接放行
	st := decode(doReq("GET", "/api/auth/status", nil, ""))
	if st["password_set"] != false || st["authenticated"] != true {
		t.Errorf("expected open access before password set, got %+v", st)
	}
	if w := doReq("GET", "/api/nodes", nil, ""); w.Code != http.StatusOK {
		t.Errorf("expected 200 on /api/nodes before password set, got %d", w.Code)
	}

	// 2. 首次设置密码 (无需旧密码), 新密码太短应被拒绝
	w := doReq("POST", "/api/auth/password", []byte(`{"new_password":"abc"}`), "")
	if w.Code == http.StatusOK {
		t.Errorf("short password should be rejected")
	}
	w = doReq("POST", "/api/auth/password", []byte(`{"new_password":"secret123"}`), "")
	if w.Code != http.StatusOK || decode(w)["success"] != true {
		t.Errorf("first password set failed: %d %s", w.Code, w.Body.String())
	}

	// 3. 已设密码: 未登录时接口返回 401, 设置接口不泄露哈希
	st = decode(doReq("GET", "/api/auth/status", nil, ""))
	if st["password_set"] != true || st["authenticated"] != false {
		t.Errorf("expected password_set=true authenticated=false, got %+v", st)
	}
	if w := doReq("GET", "/api/nodes", nil, ""); w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 on /api/nodes without session, got %d", w.Code)
	}

	// 4. 错误密码登录失败, 正确密码登录成功并拿到会话 Cookie
	w = doReq("POST", "/api/auth/login", []byte(`{"password":"wrong"}`), "")
	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 on wrong password, got %d", w.Code)
	}
	w = doReq("POST", "/api/auth/login", []byte(`{"password":"secret123"}`), "")
	if w.Code != http.StatusOK {
		t.Fatalf("login failed: %d %s", w.Code, w.Body.String())
	}
	cookie := ""
	for _, c := range w.Result().Cookies() {
		if c.Name == "aerowrt_session" {
			cookie = c.Name + "=" + c.Value
		}
	}
	if cookie == "" {
		t.Fatalf("no session cookie after login")
	}
	if w := doReq("GET", "/api/nodes", nil, cookie); w.Code != http.StatusOK {
		t.Errorf("expected 200 on /api/nodes with session, got %d", w.Code)
	}
	// 设置接口返回 console_password_set=true, 但不含哈希
	settingsResp := decode(doReq("GET", "/api/settings", nil, cookie))
	if settingsResp["console_password_set"] != true {
		t.Errorf("expected console_password_set=true, got %+v", settingsResp)
	}
	if _, leaked := settingsResp["console_password_hash"]; leaked {
		t.Errorf("password hash leaked in /api/settings response")
	}

	// 5. 改密码: 旧密码错误被拒绝; 正确旧密码改完后旧会话失效
	w = doReq("POST", "/api/auth/password", []byte(`{"current_password":"wrong","new_password":"newpass456"}`), cookie)
	if w.Code == http.StatusOK {
		t.Errorf("password change with wrong current password should fail")
	}
	w = doReq("POST", "/api/auth/password", []byte(`{"current_password":"secret123","new_password":"newpass456"}`), cookie)
	if w.Code != http.StatusOK {
		t.Errorf("password change failed: %d %s", w.Code, w.Body.String())
	}
	if w := doReq("GET", "/api/nodes", nil, cookie); w.Code != http.StatusUnauthorized {
		t.Errorf("expected old session invalidated after password change, got %d", w.Code)
	}
	// 新密码可登录, 旧密码不行
	w = doReq("POST", "/api/auth/login", []byte(`{"password":"secret123"}`), "")
	if w.Code == http.StatusOK {
		t.Errorf("old password should no longer work")
	}
	w = doReq("POST", "/api/auth/login", []byte(`{"password":"newpass456"}`), "")
	if w.Code != http.StatusOK {
		t.Errorf("login with new password failed: %d", w.Code)
	}
	cookie2 := ""
	for _, c := range w.Result().Cookies() {
		if c.Name == "aerowrt_session" {
			cookie2 = c.Name + "=" + c.Value
		}
	}
	// 6. 退出登录后会话失效
	if w := doReq("POST", "/api/auth/logout", nil, cookie2); w.Code != http.StatusOK {
		t.Errorf("logout failed: %d", w.Code)
	}
	if w := doReq("GET", "/api/nodes", nil, cookie2); w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 after logout, got %d", w.Code)
	}
}

func TestCoreCheckAndUpgradeAPI(t *testing.T) {
	// 假的旧内核 (shell 脚本, 冒充 sing-box version 输出) 与假的新内核包
	tmpDir := t.TempDir()
	oldBin := filepath.Join(tmpDir, "sing-box")
	oldScript := "#!/bin/sh\nif [ \"$1\" = \"version\" ]; then echo \"sing-box version 1.9.3\"; fi\n"
	if err := os.WriteFile(oldBin, []byte(oldScript), 0755); err != nil {
		t.Fatalf("write fake old binary: %v", err)
	}
	newScript := "#!/bin/sh\nif [ \"$1\" = \"version\" ]; then echo \"sing-box version 1.9.4\"; fi\n"
	var tarBuf bytes.Buffer
	gz := gzip.NewWriter(&tarBuf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "sing-box-1.9.4-linux-amd64/sing-box", Mode: 0755, Size: int64(len(newScript))}); err != nil {
		t.Fatalf("tar header: %v", err)
	}
	if _, err := tw.Write([]byte(newScript)); err != nil {
		t.Fatalf("tar write: %v", err)
	}
	tw.Close()
	gz.Close()
	tarBytes := tarBuf.Bytes()

	var ts *httptest.Server
	ts = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/download/sing-box-1.9.4-linux-amd64.tar.gz" {
			w.Header().Set("Content-Type", "application/gzip")
			w.Write(tarBytes)
			return
		}
		json.NewEncoder(w).Encode(map[string]interface{}{
			"tag_name": "v1.9.4",
			"assets": []map[string]interface{}{
				{
					"name":                 "sing-box-1.9.4-linux-amd64.tar.gz",
					"browser_download_url": ts.URL + "/download/sing-box-1.9.4-linux-amd64.tar.gz",
				},
			},
		})
	}))
	defer ts.Close()

	srv := NewServer(model.SystemSettings{HttpPort: 9099})
	srv.updater.BaseURL = ts.URL + "/releases/latest"
	srv.SetSupervisor(core.NewSupervisor(oldBin, filepath.Join(tmpDir, "config.json")))

	// 1. GET /api/core/check: 应报出本机实测的当前版本 v1.9.3 与最新版 v1.9.4
	reqCheck := httptest.NewRequest("GET", "/api/core/check?core=sing-box&proxy=https://ghproxy.net/", nil)
	wCheck := httptest.NewRecorder()
	srv.Handler().ServeHTTP(wCheck, reqCheck)

	if wCheck.Code != http.StatusOK {
		t.Fatalf("expected 200 on check, got %d", wCheck.Code)
	}

	var checkResp map[string]interface{}
	if err := json.NewDecoder(wCheck.Body).Decode(&checkResp); err != nil {
		t.Fatalf("decode check failed: %v", err)
	}
	if checkResp["latest_version"] != "v1.9.4" {
		t.Errorf("expected latest version v1.9.4, got %v", checkResp["latest_version"])
	}
	if checkResp["current_version"] != "v1.9.3" {
		t.Errorf("expected current version v1.9.3, got %v", checkResp["current_version"])
	}
	if checkResp["has_update"] != true {
		t.Errorf("expected has_update true, got %v", checkResp["has_update"])
	}

	// 2. POST /api/core/upgrade (直连 mock 服务器, 不走 ghproxy): 应真的换掉二进制
	body, _ := json.Marshal(map[string]string{
		"core":  "sing-box",
		"proxy": "",
	})
	reqUpgrade := httptest.NewRequest("POST", "/api/core/upgrade", bytes.NewReader(body))
	wUpgrade := httptest.NewRecorder()
	srv.Handler().ServeHTTP(wUpgrade, reqUpgrade)

	if wUpgrade.Code != http.StatusOK {
		t.Fatalf("expected 200 on upgrade, got %d: %s", wUpgrade.Code, wUpgrade.Body.String())
	}
	var upgradeResp map[string]interface{}
	if err := json.NewDecoder(wUpgrade.Body).Decode(&upgradeResp); err != nil {
		t.Fatalf("decode upgrade failed: %v", err)
	}
	if upgradeResp["success"] != true || upgradeResp["current_version"] != "v1.9.4" {
		t.Errorf("unexpected upgrade response: %+v", upgradeResp)
	}
	// 二进制文件本身已被替换为新版脚本
	replaced, err := os.ReadFile(oldBin)
	if err != nil {
		t.Fatalf("read replaced binary: %v", err)
	}
	if !bytes.Contains(replaced, []byte("1.9.4")) {
		t.Errorf("binary was not replaced with new version, content: %s", replaced)
	}

	// 3. 再升一次: 已是最新, 应直接返回 up_to_date 且不再下载
	wUpgrade2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(wUpgrade2, httptest.NewRequest("POST", "/api/core/upgrade", bytes.NewReader(body)))
	var upgradeResp2 map[string]interface{}
	if err := json.NewDecoder(wUpgrade2.Body).Decode(&upgradeResp2); err != nil {
		t.Fatalf("decode second upgrade failed: %v", err)
	}
	if upgradeResp2["status"] != "up_to_date" {
		t.Errorf("expected up_to_date on second upgrade, got %+v", upgradeResp2)
	}
}

func TestImportAndManageNodesAPI(t *testing.T) {
	srv := NewServer(model.SystemSettings{HttpPort: 9099})

	// 1. POST /api/nodes/import with direct link content
	rawVless := "vless://uuid-123@hk.server.com:443?security=reality&sni=yahoo.com&pbk=pubkey#HK-Reality"
	importBody, _ := json.Marshal(map[string]string{
		"content": rawVless,
	})
	reqImport := httptest.NewRequest("POST", "/api/nodes/import", bytes.NewReader(importBody))
	wImport := httptest.NewRecorder()
	srv.Handler().ServeHTTP(wImport, reqImport)

	if wImport.Code != http.StatusOK {
		t.Fatalf("expected 200 on import, got %d: %s", wImport.Code, wImport.Body.String())
	}

	var importResp map[string]interface{}
	if err := json.NewDecoder(wImport.Body).Decode(&importResp); err != nil {
		t.Fatalf("decode import failed: %v", err)
	}
	if importResp["imported"] != float64(1) {
		t.Errorf("expected 1 imported node, got %v", importResp["imported"])
	}

	// 2. GET /api/nodes
	reqNodes := httptest.NewRequest("GET", "/api/nodes", nil)
	wNodes := httptest.NewRecorder()
	srv.Handler().ServeHTTP(wNodes, reqNodes)

	var nodes []model.Node
	_ = json.NewDecoder(wNodes.Body).Decode(&nodes)
	if len(nodes) != 1 || nodes[0].Server != "hk.server.com" {
		t.Errorf("expected imported node in list, got %+v", nodes)
	}

	// 3. DELETE /api/nodes/delete
	delBody, _ := json.Marshal(map[string]string{
		"id": nodes[0].ID,
	})
	reqDel := httptest.NewRequest("POST", "/api/nodes/delete", bytes.NewReader(delBody))
	wDel := httptest.NewRecorder()
	srv.Handler().ServeHTTP(wDel, reqDel)

	if wDel.Code != http.StatusOK {
		t.Fatalf("expected 200 on delete, got %d", wDel.Code)
	}

	// 4. GET /api/logs
	reqLogs := httptest.NewRequest("GET", "/api/logs", nil)
	wLogs := httptest.NewRecorder()
	srv.Handler().ServeHTTP(wLogs, reqLogs)

	if wLogs.Code != http.StatusOK {
		t.Fatalf("expected 200 on logs, got %d", wLogs.Code)
	}
	var logsResp map[string][]string
	_ = json.NewDecoder(wLogs.Body).Decode(&logsResp)
	if len(logsResp["logs"]) == 0 {
		t.Errorf("expected logs to be non-empty")
	}
}

func TestSettingsAPI(t *testing.T) {
	srv := NewServer(model.SystemSettings{HttpPort: 9099, MosDNSPort: 5335, RoutingMode: "bypass_cn"})

	// 1. GET /api/settings
	reqGet := httptest.NewRequest("GET", "/api/settings", nil)
	wGet := httptest.NewRecorder()
	srv.Handler().ServeHTTP(wGet, reqGet)
	if wGet.Code != http.StatusOK {
		t.Fatalf("expected 200 on GET /api/settings, got %d", wGet.Code)
	}

	var settings model.SystemSettings
	if err := json.NewDecoder(wGet.Body).Decode(&settings); err != nil {
		t.Fatalf("decode settings failed: %v", err)
	}
	if settings.MosDNSPort != 5335 || settings.RoutingMode != "bypass_cn" {
		t.Errorf("unexpected settings: %+v", settings)
	}

	// 2. POST /api/settings
	updatePayload := model.SystemSettings{
		RoutingMode:         "global",
		MosDNSPort:          5353,
		TestURL:             "https://cp.cloudflare.com/generate_204",
		StrategyMode:        "urltest",
		UrlTestIntervalMins: 5,
		AutoUpdateSubHours:  12,
		DirectDomains:       []string{"baidu.com", "qq.com"},
		ProxyDomains:        []string{"google.com"},
		DirectIPs:           []string{"119.29.29.29/32"},
		ProxyIPs:            []string{"1.1.1.1/32"},
	}
	body, _ := json.Marshal(updatePayload)
	reqPost := httptest.NewRequest("POST", "/api/settings", bytes.NewReader(body))
	wPost := httptest.NewRecorder()
	srv.Handler().ServeHTTP(wPost, reqPost)
	if wPost.Code != http.StatusOK {
		t.Fatalf("expected 200 on POST /api/settings, got %d", wPost.Code)
	}

	saved := srv.GetSettings()
	if saved.RoutingMode != "global" || saved.MosDNSPort != 5353 || saved.StrategyMode != "urltest" || len(saved.DirectDomains) != 2 {
		t.Errorf("settings not updated correctly: %+v", saved)
	}
}

func TestChainProxyAPI(t *testing.T) {
	srv := NewServer(model.SystemSettings{HttpPort: 9099})
	srv.AddNode(model.Node{ID: "node-transit", Tag: "中转跳板", Server: "transit.com", Port: 443, Protocol: model.ProtocolSS})
	srv.AddNode(model.Node{ID: "node-exit", Tag: "落地出口", Server: "exit.com", Port: 443, Protocol: model.ProtocolVLESS})
	srv.AddNode(model.Node{ID: "node-3", Tag: "三级节点", Server: "node3.com", Port: 443, Protocol: model.ProtocolTrojan})

	// 1. 设置正常链式代理: node-exit -> node-transit
	chainBody, _ := json.Marshal(map[string]string{
		"node_id":       "node-exit",
		"chain_node_id": "node-transit",
	})
	reqChain := httptest.NewRequest("POST", "/api/nodes/chain", bytes.NewReader(chainBody))
	wChain := httptest.NewRecorder()
	srv.Handler().ServeHTTP(wChain, reqChain)
	if wChain.Code != http.StatusOK {
		t.Fatalf("expected 200 on chain set, got %d: %s", wChain.Code, wChain.Body.String())
	}

	// 验证链式代理已保存
	nodes := srv.GetNodes()
	var exitNode *model.Node
	for _, n := range nodes {
		if n.ID == "node-exit" {
			exitNode = &n
			break
		}
	}
	if exitNode == nil || exitNode.ChainNode != "node-transit" {
		t.Fatalf("expected node-exit to have ChainNode node-transit, got %+v", exitNode)
	}

	// 2. 自身引用拒绝测试: node-exit -> node-exit
	selfBody, _ := json.Marshal(map[string]string{
		"node_id":       "node-exit",
		"chain_node_id": "node-exit",
	})
	reqSelf := httptest.NewRequest("POST", "/api/nodes/chain", bytes.NewReader(selfBody))
	wSelf := httptest.NewRecorder()
	srv.Handler().ServeHTTP(wSelf, reqSelf)
	if wSelf.Code != http.StatusBadRequest {
		t.Errorf("expected 400 on self chain, got %d", wSelf.Code)
	}

	// 3. 循环依赖检测测试:
	// 当前 node-exit -> node-transit
	// 尝试设置 node-transit -> node-exit，应该被循环检测拦截并返回 400
	loopBody, _ := json.Marshal(map[string]string{
		"node_id":       "node-transit",
		"chain_node_id": "node-exit",
	})
	reqLoop := httptest.NewRequest("POST", "/api/nodes/chain", bytes.NewReader(loopBody))
	wLoop := httptest.NewRecorder()
	srv.Handler().ServeHTTP(wLoop, reqLoop)
	if wLoop.Code != http.StatusBadRequest {
		t.Errorf("expected 400 on loop chain dependency, got %d: %s", wLoop.Code, wLoop.Body.String())
	}

	// 4. 清除链式代理: chain_node_id = ""
	clearBody, _ := json.Marshal(map[string]string{
		"node_id":       "node-exit",
		"chain_node_id": "",
	})
	reqClear := httptest.NewRequest("POST", "/api/nodes/chain", bytes.NewReader(clearBody))
	wClear := httptest.NewRecorder()
	srv.Handler().ServeHTTP(wClear, reqClear)
	if wClear.Code != http.StatusOK {
		t.Fatalf("expected 200 on clear chain, got %d", wClear.Code)
	}
	for _, n := range srv.GetNodes() {
		if n.ID == "node-exit" && n.ChainNode != "" {
			t.Errorf("expected chain node to be cleared, got %s", n.ChainNode)
		}
	}
}

func TestManualNodeAddEditAPI(t *testing.T) {
	srv := NewServer(model.SystemSettings{HttpPort: 9099})

	// 1. POST /api/nodes/add
	newNode := model.Node{
		Tag:       "手动 Reality",
		Protocol:  model.ProtocolVLESS,
		Server:    "vless.custom.com",
		Port:      443,
		UUID:      "test-uuid-456",
		Security:  "reality",
		PublicKey: "pubkey-123",
		ShortID:   "short-123",
	}
	addBody, _ := json.Marshal(newNode)
	reqAdd := httptest.NewRequest("POST", "/api/nodes/add", bytes.NewReader(addBody))
	wAdd := httptest.NewRecorder()
	srv.Handler().ServeHTTP(wAdd, reqAdd)
	if wAdd.Code != http.StatusOK {
		t.Fatalf("expected 200 on add node, got %d: %s", wAdd.Code, wAdd.Body.String())
	}

	var addResp struct {
		Success bool       `json:"success"`
		Node    model.Node `json:"node"`
	}
	_ = json.NewDecoder(wAdd.Body).Decode(&addResp)
	if !addResp.Success || addResp.Node.ID == "" {
		t.Fatalf("invalid add response: %+v", addResp)
	}

	// 2. POST /api/nodes/edit
	addResp.Node.Tag = "手动 Reality (已改名)"
	addResp.Node.Port = 8443
	editBody, _ := json.Marshal(addResp.Node)
	reqEdit := httptest.NewRequest("POST", "/api/nodes/edit", bytes.NewReader(editBody))
	wEdit := httptest.NewRecorder()
	srv.Handler().ServeHTTP(wEdit, reqEdit)
	if wEdit.Code != http.StatusOK {
		t.Fatalf("expected 200 on edit node, got %d: %s", wEdit.Code, wEdit.Body.String())
	}

	nodes := srv.GetNodes()
	if len(nodes) != 1 || nodes[0].Tag != "手动 Reality (已改名)" || nodes[0].Port != 8443 {
		t.Errorf("unexpected nodes after edit: %+v", nodes)
	}
}



// 原生单核模式 (sidecar_fallback 关) 保存设置时 xray_core 必须清掉,
// 且 sidecar_fallback 本身要能存能读 (v139 漏了加载/保存, 开关无效)
func TestSettingsSidecarFallbackAndXrayCore(t *testing.T) {
	srv := NewServer(model.SystemSettings{HttpPort: 9099, MosDNSPort: 5335})

	post := func(body string) {
		req := httptest.NewRequest("POST", "/api/settings", bytes.NewBufferString(body))
		w := httptest.NewRecorder()
		srv.Handler().ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("POST /api/settings %s: got %d %s", body, w.Code, w.Body.String())
		}
	}

	// 回退关 + xray_core 残留 true -> 清掉
	post(`{"sidecar_fallback":false,"xray_core":true,"test_url":"http://cp.cloudflare.com/generate_204"}`)
	got := srv.GetSettings()
	if got.SidecarFallback || got.XrayCore {
		t.Errorf("native mode should clear xray_core, got fallback=%v xray=%v", got.SidecarFallback, got.XrayCore)
	}
	if got.TestURL != "https://cp.cloudflare.com/generate_204" {
		t.Errorf("http test_url should normalize to https, got %q", got.TestURL)
	}

	// 回退开 + xray_core true -> 保留
	post(`{"sidecar_fallback":true,"xray_core":true}`)
	got = srv.GetSettings()
	if !got.SidecarFallback || !got.XrayCore {
		t.Errorf("fallback mode should keep both, got fallback=%v xray=%v", got.SidecarFallback, got.XrayCore)
	}
}
