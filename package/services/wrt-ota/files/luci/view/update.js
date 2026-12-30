'use strict';
'require view';
'require fs';
'require ui';

function parseKV(text) {
	var out = {};
	(text || '').split('\n').forEach(function(line) {
		var i = line.indexOf('=');
		if (i > 0) out[line.slice(0, i)] = line.slice(i + 1);
	});
	return out;
}

return view.extend({
	load: function() {
		return fs.exec('/usr/bin/wrt-update', ['info']).then(function(res) {
			return parseKV(res.stdout);
		}).catch(function() { return {}; });
	},

	render: function(info) {
		var status = E('p', {}, _('当前型号: %s　构建日期: %s').format(info.model || '?', info.build_date || '?'));
		var result = E('pre', { 'style': 'white-space:pre-wrap' }, '');
		var logBox = E('pre', { 'style': 'white-space:pre-wrap;max-height:300px;overflow:auto' }, '');
		var pollTimer = null;

		function pollLog() {
			fs.read('/tmp/wrt-ota.log').then(function(text) {
				logBox.textContent = text || '';
				logBox.scrollTop = logBox.scrollHeight;
			}).catch(function() {});
		}

		var checkBtn = E('button', {
			'class': 'btn cbi-button-action',
			'click': ui.createHandlerFn(this, function() {
				result.textContent = _('检查中…');
				return fs.exec('/usr/bin/wrt-update', ['check']).then(function(res) {
					var kv = parseKV(res.stdout);
					if (kv.update_available === '1')
						result.textContent = _('有新版: %s\n资产: %s (%s 字节)').format(kv.latest_tag, kv.asset, kv.asset_size);
					else if (kv.latest_tag)
						result.textContent = _('已是最新版: %s').format(kv.latest_tag);
					else
						result.textContent = (res.stdout || '') + (res.stderr || '');
				}).catch(function(e) { result.textContent = String(e); });
			})
		}, _('检查更新'));

		var updateBtn = E('button', {
			'class': 'btn cbi-button-negative',
			'click': ui.createHandlerFn(this, function() {
				if (!confirm(_('将下载最新固件、校验 sha256 后刷机并重启，保留配置。继续？')))
					return;
				logBox.textContent = _('启动更新…');
				/* 异步执行, 页面轮询日志, 不卡死 */
				return fs.exec('/bin/sh', ['-c', 'nohup /usr/bin/wrt-update update >/dev/null 2>&1 &']).then(function() {
					if (pollTimer) clearInterval(pollTimer);
					pollTimer = setInterval(pollLog, 2000);
					pollLog();
				});
			})
		}, _('下载并更新'));

		return E('div', { 'class': 'cbi-map' }, [
			E('h2', {}, _('在线更新')),
			E('div', { 'class': 'cbi-section' }, [
				status,
				E('p', {}, _('从 GitHub Release 检查同型号新固件，经 GitHub 代理下载，sha256 校验通过才刷机。')),
				E('div', {}, [checkBtn, ' ', updateBtn]),
				result,
				E('h3', {}, _('更新日志')),
				logBox
			])
		]);
	}
});
