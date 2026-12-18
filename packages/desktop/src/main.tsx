import React from 'react';
import ReactDOM from 'react-dom/client';
import 'katex/dist/katex.min.css';
import './styles/theme.css';
import './styles/app.css';
import './styles/markdown.css';
import { App } from './App';
import { fetchAuthStatus, initApiBase, pairBrowser } from './api';

// 浏览器开发页面不具备桌面桥接能力，配对成功后仅在当前页面内保存令牌。
function BrowserDesktop() {
  const [ready, setReady] = React.useState(false);
  const [busy, setBusy] = React.useState(true);
  const [code, setCode] = React.useState('');
  const [error, setError] = React.useState('');

  React.useEffect(() => {
    let active = true;
    void initApiBase().then(fetchAuthStatus).then((status) => {
      if (!active) return;
      setReady(Boolean(status?.authenticated));
      if (!status) setError('无法连接本机服务，请先启动 MemoDock 桌面应用。');
      setBusy(false);
    });
    return () => { active = false; };
  }, []);

  if (ready) return <App />;
  return (
    <main className="empty-state" style={{ height: '100vh' }}>
      <h1 className="empty-title">连接本机 MemoDock</h1>
      <p className="empty-desc">在桌面端「数据与设置」生成一次性配对码。刷新本页后需重新配对。</p>
      <form className="empty-actions" onSubmit={async (event) => {
        event.preventDefault();
        if (busy || code.length !== 6) return;
        setBusy(true);
        try {
          await pairBrowser(code);
          setReady(true);
        } catch (err) {
          setError(err instanceof Error ? err.message : '配对失败，请重试');
        } finally {
          setBusy(false);
        }
      }}>
        <input className="field-input" aria-label="一次性配对码" autoComplete="off" inputMode="numeric"
          value={code} onChange={(event) => setCode(event.target.value.replace(/\D/g, '').slice(0, 6))}
          placeholder="输入 6 位配对码" />
        <button type="submit" className="btn btn-primary" disabled={busy || code.length !== 6}>配对</button>
      </form>
      {error && <p className="empty-desc" role="alert">{error}</p>}
    </main>
  );
}

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    {window.memodockDesktop ? <App /> : <BrowserDesktop />}
  </React.StrictMode>
);
