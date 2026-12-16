import { useEffect, useState } from 'react';
import type { ReactNode } from 'react';
import type { SystemSettings } from '../../api/types';
import { apiGet } from '../../api/client';
import { useApp } from '../../state/appStore';
import { Button, TextAreaInput, Toggle } from '../../components/ui';

// 设置子页共享逻辑 (原 SettingsPage 拆分: 分流 / DNS / 直连与拦截 / Tailscale / DoT / 登录密码)。
//
// 保存方式 (重要): 后端 POST /api/settings 对多数字段是无条件覆盖, 不是局部合并,
// 所以绝不能只发本页字段 (会把其他页的开关/列表冲成零值)。每页声明自己拥有的字段
// (ownedKeys), 保存时先 GET /api/settings 拉最新全量, 只把本页字段覆盖上去再整包
// POST。这样编辑一页不会用过期值冲掉另一页刚保存的内容, API 与后端均不变。
// ts_auth_key / acme_dns_token 不回显 (GET 里为空/缺失), 后端约定空=不修改, 安全。

export interface SettingsForm {
  readonly form: SystemSettings | null;
  readonly set: <K extends keyof SystemSettings>(key: K, value: SystemSettings[K]) => void;
  readonly saving: boolean;
  readonly saveMsg: string;
  readonly saveOk: boolean;
  readonly handleSave: () => Promise<void>;
}

export function useSettingsForm(ownedKeys: readonly (keyof SystemSettings)[]): SettingsForm {
  const { settings, saveSettings } = useApp();
  const [form, setForm] = useState<SystemSettings | null>(null);
  const [saveMsg, setSaveMsg] = useState('');
  const [saveOk, setSaveOk] = useState(true);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (settings) setForm(settings);
  }, [settings]);

  const set = <K extends keyof SystemSettings>(key: K, value: SystemSettings[K]): void => {
    setForm((prev) => (prev ? { ...prev, [key]: value } : prev));
  };

  const handleSave = async (): Promise<void> => {
    if (!form) return;
    setSaving(true);
    setSaveMsg('');
    let ok = false;
    try {
      // 保存前拉最新全量再只覆盖本页字段, 避免过期表单冲掉其他页的设置
      const fresh = await apiGet<SystemSettings>('/api/settings');
      if (fresh && typeof fresh.routing_mode === 'string' && typeof fresh.dns_mode === 'string') {
        const merged: SystemSettings = { ...fresh };
        for (const key of ownedKeys) {
          (merged as Record<keyof SystemSettings, unknown>)[key] = form[key];
        }
        ok = await saveSettings(merged);
      }
    } catch {
      ok = false;
    }
    setSaving(false);
    setSaveOk(ok);
    setSaveMsg(ok ? '设置保存成功！' : '保存失败，请重试');
    window.setTimeout(() => setSaveMsg(''), 4000);
  };

  return { form, set, saving, saveMsg, saveOk, handleSave };
}

// 每行一条的列表文本框: 必须保留原始文本状态, 否则受控 value=join(split(text))
// 会把刚敲的换行/空行立刻吃掉, 表现为"不能换行"。解析后的数组仍实时回写 form。
export function LinesTextArea(props: {
  value: readonly string[] | undefined;
  onChange: (lines: string[]) => void;
  rows?: number;
  placeholder?: string;
}): JSX.Element {
  const parse = (v: string): string[] =>
    v
      .split('\n')
      .map((s) => s.trim())
      .filter((s) => s !== '');
  const [text, setText] = useState<string>(() => (props.value ?? []).join('\n'));
  const external = (props.value ?? []).join('\n');
  useEffect(() => {
    // 外部值变化 (如设置重新加载) 且与当前文本解析结果不一致时才同步, 不打断输入
    if (external !== parse(text).join('\n')) setText(external);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [external]);
  return (
    <TextAreaInput
      rows={props.rows}
      value={text}
      placeholder={props.placeholder}
      onChange={(e) => {
        setText(e.target.value);
        props.onChange(parse(e.target.value));
      }}
    />
  );
}

// 开关行 (标题 + 说明 + Toggle), 与原设置页的开关区样式一致; children 用于开关展开的附加字段
export function ToggleRow(props: {
  title: string;
  description: string;
  checked: boolean;
  disabled?: boolean;
  label: string;
  onChange: (checked: boolean) => void;
  children?: ReactNode;
}): JSX.Element {
  return (
    <>
      <div className="flex items-center justify-between gap-3">
        <div>
          <p className="text-body-md text-ink">{props.title}</p>
          <p className="text-body-sm text-secondary">{props.description}</p>
        </div>
        <Toggle checked={props.checked} disabled={props.disabled} onChange={props.onChange} label={props.label} />
      </div>
      {props.children}
    </>
  );
}

// 开关区外框 (原设置页的 bordered box)
export function ToggleBox(props: { children: ReactNode }): JSX.Element {
  return <div className="flex flex-col gap-3 rounded-inner border border-hairline bg-surface p-4">{props.children}</div>;
}

// 每页底部的保存行: 保存按钮 + 结果提示 (只保存本页字段, 见 useSettingsForm)
export function SettingsSaveBar(props: {
  label: string;
  saving: boolean;
  saveMsg: string;
  saveOk: boolean;
  onSave: () => Promise<void>;
}): JSX.Element {
  return (
    <div className="flex items-center gap-3">
      <Button variant="primary" disabled={props.saving} onClick={() => void props.onSave()}>
        {props.saving ? '保存中...' : props.label}
      </Button>
      {props.saveMsg ? (
        <p className={`text-body-md ${props.saveOk ? 'text-on-success' : 'text-on-error'}`}>{props.saveMsg}</p>
      ) : null}
    </div>
  );
}

export function SettingsLoading(): JSX.Element {
  return <p className="text-body-md text-secondary">正在加载设置...</p>;
}
