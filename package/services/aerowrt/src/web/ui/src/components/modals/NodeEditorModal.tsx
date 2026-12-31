import { useEffect, useState } from 'react';
import type { Node, ProtocolType } from '../../api/types';
import { NODE_METHOD_OPTIONS, PROTOCOL_LABELS, UTLS_FP_OPTIONS } from '../../data/labels';
import { useApp } from '../../state/appStore';
import { Button, Field, Modal, SelectInput, TextInput } from '../ui';

interface NodeEditorModalProps {
  readonly open: boolean;
  readonly onClose: () => void;
  readonly node: Node | null;
}

// 节点编辑器（与旧版 #modal-node-editor 一致）。
// 协议联动规则（handleProtocolChange）与后端 normalizeEditedNode 是两套规则，
// 前端只控制显隐，后端归一化不动；编辑时表单没有 cipher / plugin / plugin_opts 字段，
// 靠编辑接口的“原值合并”保留它们——所以保存时必须把原节点完整带上。
export function NodeEditorModal({ open, onClose, node }: NodeEditorModalProps): JSX.Element {
  const { nodes, saveNode } = useApp();
  const [tag, setTag] = useState('');
  const [proto, setProto] = useState<ProtocolType>('vless');
  const [server, setServer] = useState('');
  const [port, setPort] = useState(443);
  const [uuid, setUuid] = useState('');
  const [username, setUsername] = useState('');
  const [socksUdp, setSocksUdp] = useState(true);
  const [password, setPassword] = useState('');
  const [method, setMethod] = useState('aes-128-gcm');
  const [network, setNetwork] = useState('');
  const [path, setPath] = useState('');
  const [host, setHost] = useState('');
  const [flow, setFlow] = useState('');
  const [mode, setMode] = useState('');
  const [security, setSecurity] = useState('');
  const [sni, setSni] = useState('');
  const [alpn, setAlpn] = useState('');
  const [fingerprint, setFingerprint] = useState('');
  const [insecure, setInsecure] = useState(false);
  const [obfs, setObfs] = useState('');
  const [obfsPassword, setObfsPassword] = useState('');
  const [pinSHA256, setPinSHA256] = useState('');
  const [congestion, setCongestion] = useState('');
  const [udpRelayMode, setUdpRelayMode] = useState('');
  const [zeroRtt, setZeroRtt] = useState(false);
  const [serverPorts, setServerPorts] = useState('');
  const [hopInterval, setHopInterval] = useState('');
  const [upMbps, setUpMbps] = useState(0);
  const [downMbps, setDownMbps] = useState(0);
  const [privateKey, setPrivateKey] = useState('');
  const [peerPublicKey, setPeerPublicKey] = useState('');
  const [preSharedKey, setPreSharedKey] = useState('');
  const [localAddress, setLocalAddress] = useState('');
  const [mtu, setMtu] = useState(0);
  const [publicKey, setPublicKey] = useState('');
  const [shortId, setShortId] = useState('');
  const [tsTransport, setTsTransport] = useState('');
  const [tsObfs, setTsObfs] = useState('');
  const [tsLook, setTsLook] = useState('');
  const [tsIP, setTsIP] = useState('');
  const [chainNode, setChainNode] = useState('');
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState('');

  const isEdit = node !== null;

  useEffect(() => {
    if (!open) return;
    setTag(node?.tag ?? '');
    setProto(node?.protocol ?? 'vless');
    setServer(node?.server ?? '');
    setPort(node?.port ?? 443);
    setUuid(node?.uuid ?? '');
    setUsername(node?.username ?? '');
    setSocksUdp(!node?.disable_udp);
    setPassword(node?.password ?? '');
    setMethod(node?.method ?? 'aes-128-gcm');
    setNetwork(node?.network ?? '');
    setPath(node?.path ?? '');
    setHost(node?.host ?? '');
    setFlow(node?.flow ?? '');
    setMode(node?.mode ?? '');
    setSecurity(node?.security ?? '');
    setSni(node?.sni ?? '');
    setAlpn((node?.alpn ?? []).join(','));
    setFingerprint(node?.fingerprint ?? '');
    // 新建节点时 insecure 默认不勾选；用户切到 HY2 时由 handleProtoChange 默认勾选；编辑已有节点时不改原值
    setInsecure(node ? Boolean(node.insecure) : false);
    setObfs(node?.obfs ?? '');
    setObfsPassword(node?.obfs_password ?? '');
    setPinSHA256(node?.pin_sha256 ?? '');
    setCongestion(node?.congestion_control ?? '');
    setUdpRelayMode(node?.udp_relay_mode ?? '');
    setZeroRtt(Boolean(node?.zero_rtt));
    setServerPorts(node?.server_ports ?? '');
    setHopInterval(node?.hop_interval ?? '');
    setUpMbps(node?.up_mbps ?? 0);
    setDownMbps(node?.down_mbps ?? 0);
    setPrivateKey(node?.private_key ?? '');
    setPeerPublicKey(node?.peer_public_key ?? '');
    setPreSharedKey(node?.pre_shared_key ?? '');
    setLocalAddress(node?.local_address ?? '');
    setMtu(node?.mtu ?? 0);
    setPublicKey(node?.public_key ?? '');
    setShortId(node?.short_id ?? '');
    setTsTransport(node?.tsubasa_transport ?? '');
    setTsObfs(node?.tsubasa_obfs ?? '');
    setTsLook(node?.tsubasa_look ?? '');
    setTsIP(node?.tsubasa_ip ?? '');
    setChainNode(node?.chain_node ?? '');
    setMsg('');
  }, [open, node]);

  // 切换协议为 HY2 且为新建时，默认勾选跳过证书校验
  const handleProtoChange = (p: ProtocolType): void => {
    setProto(p);
    if (!isEdit && p === 'hysteria2') setInsecure(true);
  };

  const isSS = proto === 'shadowsocks';
  const isHy2 = proto === 'hysteria2';
  const isTuic = proto === 'tuic';
  const isAnyTls = proto === 'anytls';
  const isWg = proto === 'wireguard';
  const isSocks = proto === 'socks';
  const isTsubasa = proto === 'tsubasa';
  const isFixedTls = isHy2 || isTuic || isAnyTls || isWg || isSocks || isTsubasa;
  const isUuidProto = proto === 'vless' || proto === 'vmess' || isTuic;
  const showReality = security === 'reality' && !isFixedTls && !isSS && !isSocks;
  const title = isEdit ? `编辑节点 ${node?.tag ?? ''}` : '手动添加代理节点';

  const handleSave = async (): Promise<void> => {
    if (server.trim() === '' || port < 1 || port > 65535) {
      setMsg('请填写合法的服务器地址与端口！');
      return;
    }
    setBusy(true);
    setMsg('');
    // 编辑时保留原节点全部字段（cipher / plugin / sub_id / delay_ms 等表单没有的字段靠后端合并保留）
    const payload: Node = {
      ...(node ?? {
        id: '',
        tag: '',
        protocol: 'vless' as ProtocolType,
        server: '',
        port: 443,
        delay_ms: 0,
      }),
      tag: tag.trim(),
      protocol: proto,
      server: server.trim(),
      port,
      uuid: isUuidProto ? uuid : node?.uuid ?? '',
      username: isSocks ? username : node?.username ?? '',
      disable_udp: isSocks ? !socksUdp : Boolean(node?.disable_udp),
      password: !isUuidProto || isTuic ? password : node?.password ?? '',
      method: isSS ? method : node?.method ?? '',
      network,
      path,
      host,
      flow: proto === 'vless' ? flow : node?.flow ?? '',
      mode: network === 'xhttp' ? mode : node?.mode ?? '',
      security,
      sni,
      alpn: alpn
        .split(',')
        .map((s) => s.trim())
        .filter((s) => s !== ''),
      fingerprint,
      insecure,
      obfs: isHy2 ? obfs : node?.obfs ?? '',
      congestion_control: isTuic ? congestion : node?.congestion_control ?? '',
      udp_relay_mode: isTuic ? udpRelayMode : node?.udp_relay_mode ?? '',
      zero_rtt: isTuic ? zeroRtt : Boolean(node?.zero_rtt),
      server_ports: isHy2 ? serverPorts : node?.server_ports ?? '',
      hop_interval: isHy2 ? hopInterval : node?.hop_interval ?? '',
      up_mbps: isHy2 ? upMbps : node?.up_mbps ?? 0,
      down_mbps: isHy2 ? downMbps : node?.down_mbps ?? 0,
      private_key: isWg ? privateKey : node?.private_key ?? '',
      peer_public_key: isWg ? peerPublicKey : node?.peer_public_key ?? '',
      pre_shared_key: isWg ? preSharedKey : node?.pre_shared_key ?? '',
      local_address: isWg ? localAddress : node?.local_address ?? '',
      reserved: node?.reserved ?? [],
      mtu: isWg ? mtu : node?.mtu ?? 0,
      obfs_password: isHy2 ? obfsPassword : node?.obfs_password ?? '',
      pin_sha256: isHy2 ? pinSHA256 : node?.pin_sha256 ?? '',
      public_key: showReality ? publicKey : node?.public_key ?? '',
      short_id: showReality ? shortId : node?.short_id ?? '',
      tsubasa_transport: isTsubasa ? tsTransport : node?.tsubasa_transport ?? '',
      tsubasa_obfs: isTsubasa ? tsObfs : node?.tsubasa_obfs ?? '',
      tsubasa_look: isTsubasa ? tsLook : node?.tsubasa_look ?? '',
      tsubasa_hello: node?.tsubasa_hello ?? '',
      tsubasa_ip: isTsubasa ? tsIP : node?.tsubasa_ip ?? '',
      tsubasa_also: node?.tsubasa_also ?? '',
      tsubasa_ports: node?.tsubasa_ports ?? '',
      tsubasa_via: node?.tsubasa_via ?? '',
      chain_node: chainNode,
    };
    const ok = await saveNode(payload);
    setBusy(false);
    if (ok) {
      window.setTimeout(onClose, 500);
    } else {
      setMsg('保存失败');
    }
  };

  return (
    <Modal open={open} onClose={onClose} title={title} wide>
      {node?.sub_id ? (
        <p className="mb-4 rounded-inner border border-warning-bg bg-warning-bg px-3 py-2 text-body-sm text-on-warning">
          该节点来自订阅，订阅更新时会被订阅内容覆盖。
        </p>
      ) : null}
      <div className="flex flex-col gap-4">
        <Field label="节点名称 / 备注">
          <TextInput value={tag} onChange={(e) => setTag(e.target.value)} placeholder="香港 01" />
        </Field>
        <Field label="代理协议">
          <SelectInput value={proto} onChange={(e) => handleProtoChange(e.target.value as ProtocolType)}>
            {(Object.keys(PROTOCOL_LABELS) as ProtocolType[]).map((p) => (
              <option key={p} value={p}>
                {PROTOCOL_LABELS[p]}
              </option>
            ))}
          </SelectInput>
        </Field>
        <div className="grid grid-cols-[1fr_140px] gap-4">
          <Field label="服务器地址 (域名 / IP)">
            <TextInput value={server} onChange={(e) => setServer(e.target.value)} placeholder="hk.example.com" />
          </Field>
          <Field label="服务器端口">
            <TextInput type="number" min={1} max={65535} value={port} onChange={(e) => setPort(parseInt(e.target.value, 10) || 0)} />
          </Field>
        </div>
        {isUuidProto ? (
          <Field label="用户 UUID">
            <TextInput value={uuid} onChange={(e) => setUuid(e.target.value)} placeholder="xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx" />
          </Field>
        ) : null}
        {(!isUuidProto || isTuic) && !isWg ? (
          <Field label="连接密码 (Password)">
            <TextInput value={password} onChange={(e) => setPassword(e.target.value)} type="password" autoComplete="new-password" />
          </Field>
        ) : null}
        {isSocks ? (
          <div className="grid grid-cols-2 gap-4">
            <Field label="用户名 (Username)" hint="无认证留空">
              <TextInput value={username} onChange={(e) => setUsername(e.target.value)} autoComplete="off" />
            </Field>
            <label className="flex cursor-pointer items-center gap-2 self-end pb-2 text-body-md text-ink">
              <input type="checkbox" checked={socksUdp} onChange={(e) => setSocksUdp(e.target.checked)} className="h-4 w-4" />
              启用 UDP 中继
            </label>
          </div>
        ) : null}
        {isSS ? (
          <Field label="加密算法 (Method)">
            <SelectInput value={method} onChange={(e) => setMethod(e.target.value)}>
              {NODE_METHOD_OPTIONS.map((m) => (
                <option key={m} value={m}>
                  {m}
                </option>
              ))}
            </SelectInput>
          </Field>
        ) : null}
        {!isFixedTls && !isSS ? (
          <div className="grid grid-cols-2 gap-4">
            <Field label="传输协议 (Network)">
              <SelectInput value={network} onChange={(e) => setNetwork(e.target.value)}>
                <option value="">tcp (默认)</option>
                <option value="ws">ws</option>
                <option value="grpc">grpc</option>
                <option value="httpupgrade">httpupgrade</option>
                <option value="http">http</option>
                <option value="xhttp">xhttp（走 xray 核心）</option>
              </SelectInput>
            </Field>
            <Field label="路径 (Path) / gRPC 服务名">
              <TextInput value={path} onChange={(e) => setPath(e.target.value)} placeholder="/path" />
            </Field>
          </div>
        ) : null}
        {!isFixedTls && !isSS ? (
          <Field label="伪装 Host (ws/h2/httpupgrade)" hint="留空则使用 SNI">
            <TextInput value={host} onChange={(e) => setHost(e.target.value)} placeholder="留空则使用 SNI" />
          </Field>
        ) : null}
        {network === 'xhttp' ? (
          <Field label="xhttp 模式 (Mode)" hint="原样透传，CDN 节点常用 auto，改动可能导致连不上">
            <SelectInput value={mode} onChange={(e) => setMode(e.target.value)}>
              <option value="">默认 (auto)</option>
              <option value="auto">auto</option>
              <option value="stream-one">stream-one</option>
              <option value="stream-up">stream-up</option>
              <option value="packet-up">packet-up</option>
            </SelectInput>
          </Field>
        ) : null}
        {proto === 'vless' ? (
          <Field label="流控 (Flow, 仅 VLESS)">
            <SelectInput value={flow} onChange={(e) => setFlow(e.target.value)}>
              <option value="">无</option>
              <option value="xtls-rprx-vision">xtls-rprx-vision</option>
            </SelectInput>
          </Field>
        ) : null}
        {!isSS && !isWg && !isSocks && !isTsubasa ? (
          <div className="grid grid-cols-2 gap-4">
            {!isFixedTls ? (
              <Field label="安全类型 (Security / TLS)">
                <SelectInput value={security} onChange={(e) => setSecurity(e.target.value)}>
                  <option value="">none 不加密</option>
                  <option value="tls">tls 标准加密</option>
                  <option value="reality">reality</option>
                </SelectInput>
              </Field>
            ) : (
              <Field label="安全类型 (Security / TLS)">
                <TextInput value="tls (协议固定)" disabled />
              </Field>
            )}
            <Field label="SNI / 伪装域名">
              <TextInput value={sni} onChange={(e) => setSni(e.target.value)} placeholder="example.com" />
            </Field>
          </div>
        ) : null}
        {!isSS && !isWg && !isSocks && !isTsubasa ? (
          <div className="grid grid-cols-2 gap-4">
            <Field label="ALPN (逗号分隔)">
              <TextInput value={alpn} onChange={(e) => setAlpn(e.target.value)} placeholder="h2,http/1.1" />
            </Field>
            {!isHy2 && !isTuic ? (
              <Field label="uTLS 指纹">
                <SelectInput value={fingerprint} onChange={(e) => setFingerprint(e.target.value)}>
                  {UTLS_FP_OPTIONS.map((f) => (
                    <option key={f} value={f}>
                      {f === '' ? '不使用' : f}
                    </option>
                  ))}
                </SelectInput>
              </Field>
            ) : null}
          </div>
        ) : null}
        {!isSS && !isWg && !isSocks && !isTsubasa ? (
          <label className="flex cursor-pointer items-center gap-2 text-body-md text-ink">
            <input
              type="checkbox"
              checked={insecure}
              onChange={(e) => setInsecure(e.target.checked)}
              className="h-4 w-4"
            />
            跳过证书校验 (自签证书节点需勾选)
          </label>
        ) : null}
        {isHy2 ? (
          <div className="grid grid-cols-2 gap-4">
            <Field label="混淆类型 (Obfs)">
              <SelectInput value={obfs} onChange={(e) => setObfs(e.target.value)}>
                <option value="">不混淆</option>
                <option value="salamander">salamander</option>
              </SelectInput>
            </Field>
            <Field label="混淆密码">
              <TextInput value={obfsPassword} onChange={(e) => setObfsPassword(e.target.value)} type="password" autoComplete="new-password" />
            </Field>
            <Field label="证书 Pin (pinSHA256)" hint="订阅链接带 pinSHA256 时必填，部分机场不带连不上">
              <TextInput value={pinSHA256} onChange={(e) => setPinSHA256(e.target.value)} placeholder="64 位十六进制" />
            </Field>
            <Field label="端口跳跃范围" hint="如 20000-30000，留空不跳跃">
              <TextInput value={serverPorts} onChange={(e) => setServerPorts(e.target.value)} placeholder="20000-30000" />
            </Field>
            <Field label="跳跃间隔" hint="如 30s，留空用默认">
              <TextInput value={hopInterval} onChange={(e) => setHopInterval(e.target.value)} placeholder="30s" />
            </Field>
            <Field label="上行带宽 Mbps" hint="填了启用 Brutal，速度差很多；按宽带实际填，如 50">
              <TextInput type="number" min={0} max={10000} value={upMbps} onChange={(e) => setUpMbps(parseInt(e.target.value, 10) || 0)} />
            </Field>
            <Field label="下行带宽 Mbps" hint="按宽带实际填，如 500；0 为 BBR">
              <TextInput type="number" min={0} max={10000} value={downMbps} onChange={(e) => setDownMbps(parseInt(e.target.value, 10) || 0)} />
            </Field>
          </div>
        ) : null}
        {isWg ? (
          <div className="grid grid-cols-2 gap-4">
            <Field label="本机私钥 (Private Key)">
              <TextInput value={privateKey} onChange={(e) => setPrivateKey(e.target.value)} type="password" autoComplete="new-password" />
            </Field>
            <Field label="对端公钥 (Peer Public Key)">
              <TextInput value={peerPublicKey} onChange={(e) => setPeerPublicKey(e.target.value)} />
            </Field>
            <Field label="预共享密钥 (可选)">
              <TextInput value={preSharedKey} onChange={(e) => setPreSharedKey(e.target.value)} type="password" autoComplete="new-password" />
            </Field>
            <Field label="本机隧道地址" hint="如 172.16.0.2/32，留空默认">
              <TextInput value={localAddress} onChange={(e) => setLocalAddress(e.target.value)} placeholder="172.16.0.2/32" />
            </Field>
            <Field label="MTU" hint="0 为默认">
              <TextInput type="number" min={0} max={9000} value={mtu} onChange={(e) => setMtu(parseInt(e.target.value, 10) || 0)} />
            </Field>
          </div>
        ) : null}
        {isTuic ? (
          <div className="grid grid-cols-2 gap-4">
            <Field label="拥塞控制 (Congestion)">
              <SelectInput value={congestion} onChange={(e) => setCongestion(e.target.value)}>
                <option value="">默认 (cubic)</option>
                <option value="bbr">bbr</option>
                <option value="cubic">cubic</option>
                <option value="new_reno">new_reno</option>
              </SelectInput>
            </Field>
            <Field label="UDP 中继模式">
              <SelectInput value={udpRelayMode} onChange={(e) => setUdpRelayMode(e.target.value)}>
                <option value="">默认 (native)</option>
                <option value="native">native</option>
                <option value="quic">quic</option>
              </SelectInput>
            </Field>
            <label className="flex cursor-pointer items-center gap-2 text-body-md text-ink">
              <input type="checkbox" checked={zeroRtt} onChange={(e) => setZeroRtt(e.target.checked)} className="h-4 w-4" />
              0-RTT 握手
            </label>
          </div>
        ) : null}
        {showReality ? (
          <div className="grid grid-cols-2 gap-4">
            <Field label="Reality 公钥 (Public Key)">
              <TextInput value={publicKey} onChange={(e) => setPublicKey(e.target.value)} />
            </Field>
            <Field label="Reality Short ID">
              <TextInput value={shortId} onChange={(e) => setShortId(e.target.value)} />
            </Field>
          </div>
        ) : null}
        {isTsubasa ? (
          <div className="grid grid-cols-2 gap-4">
            <Field label="传输 (Transport)">
              <SelectInput value={tsTransport} onChange={(e) => setTsTransport(e.target.value)}>
                <option value="">udp (默认)</option>
                <option value="udp">udp</option>
                <option value="faketcp">faketcp</option>
                <option value="faketcp-auto">faketcp-auto</option>
              </SelectInput>
            </Field>
            <Field label="混淆 (Obfs)">
              <SelectInput value={tsObfs} onChange={(e) => setTsObfs(e.target.value)}>
                <option value="">无</option>
                <option value="tls">tls</option>
                <option value="none">none</option>
              </SelectInput>
            </Field>
            <Field label="外观 (Look)">
              <SelectInput value={tsLook} onChange={(e) => setTsLook(e.target.value)}>
                <option value="">无</option>
                <option value="quic">quic</option>
                <option value="tls">tls</option>
              </SelectInput>
            </Field>
            <Field label="Look 站点名 (SNI)">
              <TextInput value={sni} onChange={(e) => setSni(e.target.value)} placeholder="example.com" />
            </Field>
            <Field label="隧道地址 (IP)" hint="如 10.9.0.0/24，留空默认">
              <TextInput value={tsIP} onChange={(e) => setTsIP(e.target.value)} placeholder="10.9.0.0/24" />
            </Field>
          </div>
        ) : null}
        <Field label="前置链式代理 (Detour 跳板)">
          <SelectInput value={chainNode} onChange={(e) => setChainNode(e.target.value)}>
            <option value="">(直连 - 无前置跳板)</option>
            {nodes
              .filter((n) => n.id !== node?.id)
              .map((n) => (
                <option key={n.id} value={n.id}>
                  {n.tag} ({PROTOCOL_LABELS[n.protocol] ?? n.protocol} · {n.server}:{n.port})
                </option>
              ))}
          </SelectInput>
        </Field>
      </div>
      {msg ? <p className="mt-4 text-body-md text-on-error">{msg}</p> : null}
      <div className="mt-5 flex justify-end gap-2">
        <Button variant="secondary" onClick={onClose}>
          取消
        </Button>
        <Button variant="primary" disabled={busy} onClick={() => void handleSave()}>
          {busy ? '保存中...' : '保存节点'}
        </Button>
      </div>
    </Modal>
  );
}
