import { useEffect, useRef, useState } from 'react';
import { HashRouter, Navigate, Route, Routes, useLocation } from 'react-router-dom';
import { AppProvider, useApp } from './state/appStore';
import { TopBar } from './components/TopBar';
import { AmbientBackground } from './components/glass';
import { ConnectionsDrawer } from './components/ConnectionsDrawer';
import { Sidebar } from './components/Sidebar';
import { UpgradeModal } from './components/modals/UpgradeModal';
import { LoginPage } from './pages/LoginPage';
import { DashboardPage } from './pages/DashboardPage';
import { NodesPage } from './pages/NodesPage';
import { SubscriptionsPage } from './pages/SubscriptionsPage';
import { GroupsPage } from './pages/GroupsPage';
import { RoutingSettingsPage } from './pages/settings/RoutingSettingsPage';
import { DnsSettingsPage } from './pages/settings/DnsSettingsPage';
import { DirectBlockSettingsPage } from './pages/settings/DirectBlockSettingsPage';
import { TailscaleSettingsPage } from './pages/settings/TailscaleSettingsPage';
import { DotSettingsPage } from './pages/settings/DotSettingsPage';
import { PasswordSettingsPage } from './pages/settings/PasswordSettingsPage';
import { ConnectionsPage } from './pages/ConnectionsPage';
import { LogsPage } from './pages/LogsPage';

function Shell(): JSX.Element {
  const { pingAllNodes, loadStatus, loadNodes, loadSubscriptions, loadGroups, loadSettings } = useApp();
  const [upgradeOpen, setUpgradeOpen] = useState(false);
  const [pinging, setPinging] = useState(false);
  const [sidebarOpen, setSidebarOpen] = useState(false);
  const [sidebarCollapsed, setSidebarCollapsed] = useState(false);
  const location = useLocation();

  useEffect(() => {
    document.title = 'AeroWrt 控制中心';
  }, [location.pathname]);

  // 切换页面时拉一次最新数据, 不用手动刷新浏览器 (首次挂载由 AppProvider 负责)
  const firstRoute = useRef(true);
  useEffect(() => {
    if (firstRoute.current) {
      firstRoute.current = false;
      return;
    }
    void loadStatus();
    void loadNodes();
    void loadSubscriptions();
    void loadGroups();
    void loadSettings();
  }, [location.pathname, loadStatus, loadNodes, loadSubscriptions, loadGroups, loadSettings]);

  // 移动端切页面后自动收起抽屉
  useEffect(() => {
    setSidebarOpen(false);
  }, [location.pathname]);

  const handlePingAll = (): void => {
    setPinging(true);
    pingAllNodes().finally(() => setPinging(false));
  };

  return (
    <div className="relative flex h-screen flex-col overflow-hidden text-ink">
      <AmbientBackground />
      <div className="relative z-10 flex min-h-0 flex-1 gap-3 p-3 sm:gap-4 sm:p-4">
        <Sidebar
          onOpenUpgrade={() => setUpgradeOpen(true)}
          open={sidebarOpen}
          onClose={() => setSidebarOpen(false)}
          collapsed={sidebarCollapsed}
          onToggleCollapse={() => setSidebarCollapsed((v) => !v)}
        />
        <div className="flex min-w-0 flex-1 flex-col gap-3 sm:gap-4">
          <TopBar onPingAll={handlePingAll} pinging={pinging} onOpenSidebar={() => setSidebarOpen(true)} />
          <main className="glass-panel min-h-0 flex-1 overflow-y-auto p-4 sm:p-6">
            <div className="mx-auto w-full max-w-[1240px]">
            <Routes>
              <Route path="/" element={<DashboardPage />} />
              <Route path="/nodes" element={<NodesPage />} />
              <Route path="/subscriptions" element={<SubscriptionsPage />} />
              <Route path="/groups" element={<GroupsPage />} />
              <Route path="/settings" element={<Navigate to="/settings/routing" replace />} />
              <Route path="/settings/routing" element={<RoutingSettingsPage />} />
              <Route path="/settings/dns" element={<DnsSettingsPage />} />
              <Route path="/settings/direct" element={<DirectBlockSettingsPage />} />
              <Route path="/settings/tailscale" element={<TailscaleSettingsPage />} />
              <Route path="/settings/dot" element={<DotSettingsPage />} />
              <Route path="/settings/password" element={<PasswordSettingsPage />} />
              <Route path="/connections" element={<ConnectionsPage />} />
              <Route path="/logs" element={<LogsPage />} />
              <Route path="*" element={<DashboardPage />} />
              </Routes>
            </div>
          </main>
          <ConnectionsDrawer />
        </div>
      </div>
      <UpgradeModal open={upgradeOpen} onClose={() => setUpgradeOpen(false)} />
    </div>
  );
}

export function App(): JSX.Element {
  return (
    <AppProvider>
      <HashRouter>
        <Routes>
          <Route path="/login" element={<LoginPage />} />
          <Route path="/*" element={<Shell />} />
        </Routes>
      </HashRouter>
    </AppProvider>
  );
}
