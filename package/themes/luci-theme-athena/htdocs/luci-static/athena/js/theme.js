/**
 * luci-theme-athena - Interactive Engine
 * (Dark Mode Toggle, Realtime Traffic Waveform, Tri-band Temperature & Memory Drop Caches)
 */

(function () {
  'use strict';

  // 通用 UBUS 调用助手
  function callUbus(object, method, params) {
    const token = (window.L && L.env && L.env.ubus_token) || '00000000000000000000000000000000';
    return fetch('/ubus', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        jsonrpc: '2.0',
        id: Math.floor(Math.random() * 10000),
        method: 'call',
        params: [token, object, method, params || {}]
      })
    }).then(r => r.json()).then(data => {
      if (data && data.result && data.result[1]) {
        return data.result[1];
      }
      return null;
    }).catch(() => null);
  }

  // ========== 1. 主题与明暗模式控制器 ==========
  const ThemeManager = {
    KEY: 'athena-theme-preference',

    init() {
      // 自适应为默认：无已存偏好跟随系统（auto），已存 light/dark 优先
      const saved = localStorage.getItem(this.KEY) || 'auto';
      this.apply(saved);

      window.matchMedia('(prefers-color-scheme: dark)').addEventListener('change', () => {
        const pref = localStorage.getItem(this.KEY);
        if (!pref || pref === 'auto') {
          this.apply('auto');
        }
      });

      document.addEventListener('DOMContentLoaded', () => {
        const toggleBtn = document.getElementById('athena-theme-btn');
        if (toggleBtn) {
          toggleBtn.addEventListener('click', () => this.toggle());
        }
      });
    },

    apply(mode) {
      let isDark = mode === 'dark';
      if (mode === 'auto') {
        isDark = window.matchMedia('(prefers-color-scheme: dark)').matches;
      }
      document.documentElement.setAttribute('data-theme', isDark ? 'dark' : 'light');

      var meta = document.getElementById('athena-theme-color');
      if (meta) meta.setAttribute('content', isDark ? '#06080D' : '#EEF1F8');

      // 内联 SVG 图标（离线可用，不用 emoji / 图标字体）
      var sunSvg = '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="4"/><path d="M12 2v2"/><path d="M12 20v2"/><path d="m4.93 4.93 1.41 1.41"/><path d="m17.66 17.66 1.41 1.41"/><path d="M2 12h2"/><path d="M20 12h2"/><path d="m6.34 17.66-1.41 1.41"/><path d="m19.07 4.93-1.41 1.41"/></svg>';
      var moonSvg = '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z"/></svg>';
      var autoSvg = '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M12 3a9 9 0 0 1 0 18Z" fill="currentColor" stroke="none"/></svg>';
      const icon = document.getElementById('athena-theme-icon');
      if (icon) {
        icon.innerHTML = mode === 'auto' ? autoSvg : (isDark ? sunSvg : moonSvg);
        icon.setAttribute('title',
          mode === 'auto' ? '自适应（跟随系统），点击切换至明亮模式'
          : isDark ? '暗黑模式，点击切换至自适应'
          : '明亮模式，点击切换至暗黑模式');
      }
    },

    toggle() {
      // 三档循环：自适应 → 明亮 → 暗黑 → 自适应
      const pref = localStorage.getItem(this.KEY) || 'auto';
      const next = pref === 'auto' ? 'light' : pref === 'light' ? 'dark' : 'auto';
      localStorage.setItem(this.KEY, next);
      this.apply(next);
    }
  };

  ThemeManager.init();

// ========== 1.5 可访问性修复：矫正不匹配的 label for 属性 ==========
  function fixLabelFor() {
    document.querySelectorAll('label[for]').forEach(function (label) {
      var forId = label.getAttribute('for');
      if (!forId) return;
      var el = document.getElementById(forId);
      if (el) return;

      // 尝试按 name 属性查找（CBI 有时 for 指向 name 而非 id）
      var byName = document.querySelector('input[name="' + forId + '"], select[name="' + forId + '"], textarea[name="' + forId + '"]');
      if (byName && byName.id) {
        label.setAttribute('for', byName.id);
        return;
      }

      // 在 label 所在容器内找最近的可聚焦表单元素并补齐 id
      var container = label.closest('.cbi-value, .cbi-tabcontainer, .cbi-section, form, fieldset');
      if (container) {
        var field = container.querySelector('input[id], select[id], textarea[id]');
        if (field && field.id) {
          label.setAttribute('for', field.id);
        }
      }
    });
  }

  document.addEventListener('DOMContentLoaded', fixLabelFor);
  window.addEventListener('load', fixLabelFor);

  // ========== 1.6 选项卡自适应同步器 (兼顾经典 CBI 与现代 LuCI JS) ==========
  function syncTabs() {
    document.querySelectorAll('.cbi-tabmenu').forEach(function (menu) {
      if (menu.dataset.athenaBound) return;
      menu.dataset.athenaBound = 'true';

      menu.addEventListener('click', function (ev) {
        var targetLi = ev.target.closest('li');
        if (!targetLi) return;
        var tabKey = targetLi.getAttribute('data-tab');
        if (!tabKey) {
          var a = targetLi.querySelector('a');
          if (a && a.getAttribute('href')) {
            var m = a.getAttribute('href').match(/#tab\.([^.]+)\.([^.]+)/) || a.getAttribute('href').match(/#([^.]+)/);
            if (m) tabKey = m[m.length - 1];
          }
        }
        if (!tabKey) return;

        var scope = menu.closest('.cbi-map, .cbi-section, .panel') || menu.parentElement;
        if (!scope) return;

        scope.querySelectorAll('.cbi-tabcontainer, .cbi-section-node[data-tab]').forEach(function (pane) {
          var paneKey = pane.getAttribute('data-tab');
          if (!paneKey && pane.id) {
            var m = pane.id.match(/\.([^.]+)$/);
            if (m) paneKey = m[1];
          }
          if (paneKey) {
            if (paneKey === tabKey) {
              pane.classList.add('cbi-tab-active');
              if (pane.style.display === 'none') pane.style.display = '';
            } else {
              pane.classList.remove('cbi-tab-active');
              pane.style.display = 'none';
            }
          }
        });
      });
    });
  }

  document.addEventListener('DOMContentLoaded', syncTabs);
  window.addEventListener('load', syncTabs);

  // ========== 1.7 移动端侧边栏遮罩点击快速收起 ==========
  function initSidebarBackdrop() {
    var closeSidebar = function () {
      var sidebar = document.querySelector('.main-left');
      var toggle = document.querySelector('a.showSide');
      var mask = document.querySelector('.darkMask, .athena-mobile-backdrop');
      if (sidebar) {
        sidebar.classList.remove('active');
        sidebar.classList.remove('open');
      }
      if (toggle) toggle.classList.remove('active');
      if (mask) mask.classList.remove('active');
    };

    document.addEventListener('click', function (ev) {
      if (ev.target.matches('.darkMask, .athena-mobile-backdrop')) {
        closeSidebar();
      }
    });

    document.addEventListener('keydown', function (ev) {
      if (ev.key === 'Escape') {
        closeSidebar();
      }
    });
  }

  document.addEventListener('DOMContentLoaded', initSidebarBackdrop);
  window.addEventListener('load', initSidebarBackdrop);

  // ========== 2. 状态概览页仪表盘增强 (波形图/三频温控/释放缓存) ==========
  const DashboardEnhancer = {
    // 不预填假数据：从 0 起，真实 ubus 轮询逐步填充波形
    historyRx: new Array(30).fill(0),
    historyTx: new Array(30).fill(0),
    lastRxBytes: 0,
    lastTxBytes: 0,
    lastTime: Date.now(),

    init() {
      const run = () => {
        this.injectDashboardCards();
        this.startPoll();
      };
      if (document.readyState === 'loading') {
        document.addEventListener('DOMContentLoaded', run);
      } else {
        run();
      }
      window.addEventListener('load', run);
    },

    injectDashboardCards() {
      // 登录页严禁注入
      if (document.querySelector('.athena-login-card') ||
          document.querySelector('#focus_user') ||
          document.querySelector('#focus_password')) {
        return;
      }

      const container = document.querySelector('#maincontent .container') || document.querySelector('.main-right .container') || document.querySelector('.container');
      if (!container) return;

      const isOverview = location.pathname.includes('/admin/status/overview') || 
                         location.pathname.endsWith('/admin/status') || 
                         document.querySelector('#view-overview') || 
                         document.querySelector('.cbi-map[data-tab="overview"]') ||
                         document.querySelector('#cbi-table-1');
      if (!isOverview) return;

      if (document.getElementById('athena-enhanced-dashboard')) return;

      const dashboardHtml = `
        <div id="athena-enhanced-dashboard" class="athena-bento">
          <!-- 实时网速波形看板 -->
          <div class="athena-stat-card athena-span-12">
            <div class="athena-stat-header">
              <span class="athena-stat-title">实时流量监测 (实时双向波形)</span>
              <div style="display: flex; gap: 16px; font-size: 12px; font-weight: 600;">
                <span style="color: var(--accent-cyan); font-family: var(--font-mono);">▼ 下载: <span id="athena-rx-speed">0.0 KB/s</span></span>
                <span style="color: var(--accent-violet-light); font-family: var(--font-mono);">▲ 上传: <span id="athena-tx-speed">0.0 KB/s</span></span>
              </div>
            </div>
            <div class="traffic-chart-box" style="position: relative; width: 100%; height: 110px;">
              <canvas id="athena-traffic-canvas" width="900" height="110" style="width: 100%; height: 110px; display: block;"></canvas>
            </div>
          </div>

          <!-- CPU 温控卡片 -->
          <div class="athena-stat-card athena-span-3">
            <div class="athena-stat-header">
              <span class="athena-stat-title">CPU 处理器核心</span>
              <span id="athena-cpu-badge" class="temp-pill cool">正常</span>
            </div>
            <div class="athena-stat-value" id="athena-cpu-temp">-- °C</div>
            <div class="athena-stat-subtitle">SoC 实时传感器温度</div>
          </div>

          <!-- 雅典娜 2.4G 频段 -->
          <div class="athena-stat-card athena-span-3">
            <div class="athena-stat-header">
              <span class="athena-stat-title">2.4GHz 基础覆盖</span>
              <span class="temp-pill cool" id="athena-w24-badge">Radio1</span>
            </div>
            <div class="athena-stat-value" id="athena-w24-temp">-- °C</div>
            <div class="athena-stat-subtitle">2.4GHz 射频温度</div>
          </div>

          <!-- 雅典娜 5.8G 频段 -->
          <div class="athena-stat-card athena-span-3">
            <div class="athena-stat-header">
              <span class="athena-stat-title">5.8GHz 日常影音</span>
              <span class="temp-pill cool" id="athena-w58-badge">Radio0</span>
            </div>
            <div class="athena-stat-value" id="athena-w58-temp">-- °C</div>
            <div class="athena-stat-subtitle">5.8GHz 射频温度</div>
          </div>

          <!-- 雅典娜 5.2G 电竞频段 -->
          <div class="athena-stat-card athena-span-3">
            <div class="athena-stat-header">
              <span class="athena-stat-title">5.2GHz 电竞高频宽</span>
              <span class="temp-pill cool" id="athena-w52-badge">Radio2</span>
            </div>
            <div class="athena-stat-value" id="athena-w52-temp">-- °C</div>
            <div class="athena-stat-subtitle">5.2GHz 射频温度</div>
          </div>

          <!-- 内存与一键清理 -->
          <div class="athena-stat-card athena-span-12" style="display: flex; flex-direction: row; align-items: center; justify-content: space-between; gap: 16px; flex-wrap: wrap;">
            <div>
              <div style="font-weight: 700; font-size: 14px; margin-bottom: 4px;">Linux 内核缓存智能管理</div>
              <div style="font-size: 12px; color: var(--text-secondary);">释放系统 PageCache / Slab 临时占用，提升高负载可用空间</div>
            </div>
            <button id="athena-drop-cache-btn" class="cbi-button" style="border-radius: 8px;">
              立即释放缓存
            </button>
          </div>
        </div>
      `;

      const firstChild = container.firstChild;
      const wrap = document.createElement('div');
      wrap.innerHTML = dashboardHtml;
      container.insertBefore(wrap.firstElementChild, firstChild);

      const dropBtn = document.getElementById('athena-drop-cache-btn');
      if (dropBtn) {
        dropBtn.addEventListener('click', () => this.dropCaches(dropBtn));
      }

      this.drawWaveform();
    },

    dropCaches(btn) {
      btn.disabled = true;
      btn.innerHTML = '正在释放...';
      callUbus('file', 'exec', { command: '/bin/sh', params: ['-c', 'sync && echo 3 > /proc/sys/vm/drop_caches'] })
        .finally(() => {
          setTimeout(() => {
            btn.disabled = false;
            btn.innerHTML = '释放完成';
            setTimeout(() => { btn.innerHTML = '立即释放缓存'; }, 2000);
          }, 600);
        });
    },

    startPoll() {
      this.fetchTemperatures();
      this.fetchTraffic();
      this.drawWaveform();

      if (!this._pollInterval) {
        this._pollInterval = setInterval(() => {
          this.fetchTemperatures();
          this.fetchTraffic();
        }, 1500);
      }
    },

    fetchTemperatures() {
      const handleTempStr = (str) => {
        if (!str) return;
        const cpuM = str.match(/CPU[:\s]+([0-9.]+)/i) || str.match(/([0-9.]+)\s*°?C/i);
        if (cpuM) {
          const c = parseFloat(cpuM[1]);
          const el = document.getElementById('athena-cpu-temp');
          if (el) el.innerText = `${c.toFixed(1)} °C`;
          const badge = document.getElementById('athena-cpu-badge');
          if (badge) {
            badge.className = `temp-pill ${c > 80 ? 'hot' : c > 65 ? 'warm' : 'cool'}`;
            badge.innerText = c > 80 ? '过热' : c > 65 ? '温热' : '正常';
          }
        }

        const wifiSection = str.toLowerCase().includes('wifi:') ? str.substring(str.toLowerCase().indexOf('wifi:')) : str;
        const wNums = wifiSection.match(/([0-9.]+)/g) || [];
        if (wNums.length >= 3) {
          const el58 = document.getElementById('athena-w58-temp');
          if (el58) el58.innerText = `${parseFloat(wNums[0]).toFixed(1)} °C`;
          const el24 = document.getElementById('athena-w24-temp');
          if (el24) el24.innerText = `${parseFloat(wNums[1]).toFixed(1)} °C`;
          const el52 = document.getElementById('athena-w52-temp');
          if (el52) el52.innerText = `${parseFloat(wNums[2]).toFixed(1)} °C`;
        } else if (wNums.length >= 1) {
          const el24 = document.getElementById('athena-w24-temp');
          if (el24) el24.innerText = `${parseFloat(wNums[0]).toFixed(1)} °C`;
        }
      };

      // 从页面已有表格读取
      const rows = document.querySelectorAll('.tr, tr');
      for (let i = 0; i < rows.length; i++) {
        const text = rows[i].innerText;
        if (text.includes('温度') || text.includes('Temperature')) {
          handleTempStr(text);
          break;
        }
      }

      callUbus('luci', 'getTempInfo').then(res => {
        if (res && (res.tempinfo || res.result || res.temp)) {
          handleTempStr(res.tempinfo || res.result || res.temp);
        }
      });
    },

    fetchTraffic() {
      callUbus('network.interface', 'dump').then(res => {
        let rxTotal = 0;
        let txTotal = 0;
        if (res && res.interface) {
          res.interface.forEach((iface) => {
            if (iface.interface !== 'loopback' && iface.statistics) {
              rxTotal += iface.statistics.rx_bytes || 0;
              txTotal += iface.statistics.tx_bytes || 0;
            }
          });
        }

        const now = Date.now();
        const dt = Math.max((now - this.lastTime) / 1000, 1);
        if (this.lastRxBytes > 0 && rxTotal >= this.lastRxBytes) {
          const rxRate = (rxTotal - this.lastRxBytes) / dt;
          const txRate = (txTotal - this.lastTxBytes) / dt;

          this.historyRx.shift();
          this.historyRx.push(rxRate);
          this.historyTx.shift();
          this.historyTx.push(txRate);

          const rxLabel = document.getElementById('athena-rx-speed');
          if (rxLabel) rxLabel.innerText = this.formatSpeed(rxRate);
          const txLabel = document.getElementById('athena-tx-speed');
          if (txLabel) txLabel.innerText = this.formatSpeed(txRate);
        }

        this.lastRxBytes = rxTotal;
        this.lastTxBytes = txTotal;
        this.lastTime = now;
        this.drawWaveform();
      }).catch(() => {
        this.drawWaveform();
      });
    },

    formatSpeed(bps) {
      if (bps >= 1024 * 1024 * 1024) return (bps / (1024 * 1024 * 1024)).toFixed(2) + ' GB/s';
      if (bps >= 1024 * 1024) return (bps / (1024 * 1024)).toFixed(2) + ' MB/s';
      if (bps >= 1024) return (bps / 1024).toFixed(1) + ' KB/s';
      return Math.round(bps) + ' B/s';
    },

    drawWaveform() {
      const canvas = document.getElementById('athena-traffic-canvas');
      if (!canvas) return;
      const ctx = canvas.getContext('2d');
      const box = canvas.parentElement;
      const w = box ? box.clientWidth || 800 : 800;
      const h = 110;

      if (canvas.width !== w || canvas.height !== h) {
        canvas.width = w;
        canvas.height = h;
      }

      ctx.clearRect(0, 0, w, h);

      const maxVal = Math.max(...this.historyRx, ...this.historyTx, 2048);

      // 下载青 / 上传紫（与 preview 双线图一致）
      this.drawBezierPath(ctx, this.historyRx, w, h, maxVal, '#00E5FF', 'rgba(0, 229, 255, 0.16)');
      this.drawBezierPath(ctx, this.historyTx, w, h, maxVal, '#818CF8', 'rgba(99, 102, 241, 0.18)');
    },

    drawBezierPath(ctx, points, w, h, maxVal, strokeColor, fillColor) {
      if (points.length < 2) return;
      const step = w / (points.length - 1);

      ctx.beginPath();
      ctx.moveTo(0, h - (points[0] / maxVal) * (h - 14));

      for (let i = 0; i < points.length - 1; i++) {
        const x0 = i * step;
        const y0 = h - (points[i] / maxVal) * (h - 14);
        const x1 = (i + 1) * step;
        const y1 = h - (points[i + 1] / maxVal) * (h - 14);

        const cx = (x0 + x1) / 2;
        ctx.bezierCurveTo(cx, y0, cx, y1, x1, y1);
      }

      ctx.strokeStyle = strokeColor;
      ctx.lineWidth = 2.5;
      ctx.shadowColor = strokeColor;
      ctx.shadowBlur = 8;
      ctx.stroke();
      ctx.shadowBlur = 0;

      ctx.lineTo(w, h);
      ctx.lineTo(0, h);
      ctx.closePath();
      ctx.fillStyle = fillColor;
      ctx.fill();
    }
  };

  DashboardEnhancer.init();
})();
