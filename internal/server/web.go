package server

import (
	"net"
	"net/http"
	"os"
	"runtime"
	"time"

	"github.com/gin-gonic/gin"
	"icloud-hme/internal/account"
)

func (s *Server) webIndex(c *gin.Context) {
	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(adminHTML))
}

func (s *Server) serviceStatus(c *gin.Context) {
	ok(c, gin.H{
		"service":        "icloud-hme",
		"status":         "running",
		"time":           time.Now().Format(time.RFC3339),
		"go":             runtime.Version(),
		"addr":           os.Getenv("ICLOUD_HME_ADDR"),
		"data_dir":       os.Getenv("ICLOUD_HME_DATA_DIR"),
		"log_file":       os.Getenv("ICLOUD_HME_LOG_FILE"),
		"accounts":       s.mgr.ListAccounts(),
		"logs_command":   "./icloud-hme.sh logs",
		"reload_command": "./icloud-hme.sh reload",
	})
}

type syncCookiesReq struct {
	SourceRoot    string `json:"source_root"`
	CookiesPath   string `json:"cookies_path"`
	ConfigPath    string `json:"config_path"`
	AccountID     string `json:"account_id"`
	Name          string `json:"name"`
	NoAppPassword bool   `json:"no_app_password"`
}

func (s *Server) syncCookies(c *gin.Context) {
	ip := net.ParseIP(c.ClientIP())
	if ip == nil || !ip.IsLoopback() {
		fail(c, http.StatusForbidden, "仅允许本机访问")
		return
	}
	var req syncCookiesReq
	_ = c.ShouldBindJSON(&req)
	result, err := s.mgr.SyncFromChatGPTAutoRegister(account.SyncCookieOptions{
		SourceRoot:    req.SourceRoot,
		CookiesPath:   req.CookiesPath,
		ConfigPath:    req.ConfigPath,
		AccountID:     req.AccountID,
		Name:          req.Name,
		NoAppPassword: req.NoAppPassword,
	})
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	ok(c, result)
}

const adminHTML = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width,initial-scale=1" />
<title>iCloud HME 管理</title>
<style>
:root{color-scheme:light dark;--bg:#f5f5f3;--fg:#171717;--muted:#73736f;--line:#ddd8cd;--card:#fff;--accent:#14532d;--danger:#a32121;--mono:ui-monospace,SFMono-Regular,Menlo,Consolas,monospace} @media(prefers-color-scheme:dark){:root{--bg:#111;--fg:#eee;--muted:#aaa;--line:#333;--card:#181818;--accent:#7ddf9b;--danger:#ff7b7b}} *{box-sizing:border-box} body{margin:0;background:var(--bg);color:var(--fg);font:14px/1.5 -apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif} header{padding:24px 28px;border-bottom:1px solid var(--line);display:flex;gap:18px;justify-content:space-between;align-items:flex-start} h1{margin:0;font-size:28px;letter-spacing:-.03em} h2{margin:0 0 14px;font-size:17px}.sub{color:var(--muted);margin-top:6px}.wrap{padding:22px 28px;display:grid;grid-template-columns:360px 1fr;gap:18px}.card{background:var(--card);border:1px solid var(--line);border-radius:14px;padding:16px}.row{display:flex;gap:10px;flex-wrap:wrap;align-items:center}.stack{display:grid;gap:10px}button,input,select{font:inherit;border:1px solid var(--line);border-radius:10px;padding:9px 11px;background:var(--card);color:var(--fg)}input[type=checkbox]{width:auto}.note{min-width:180px}.flag{white-space:nowrap}button{cursor:pointer}button.primary{background:var(--accent);border-color:var(--accent);color:white}button.danger{border-color:var(--danger);color:var(--danger)}button:disabled{opacity:.55;cursor:wait}select,input{width:100%}.pill{display:inline-flex;padding:2px 8px;border:1px solid var(--line);border-radius:999px;color:var(--muted)}table{width:100%;border-collapse:collapse}td,th{border-bottom:1px solid var(--line);padding:9px 7px;text-align:left;vertical-align:top}th{font-size:12px;color:var(--muted);font-weight:600}.mono{font-family:var(--mono);font-size:12px}.muted{color:var(--muted)}pre{white-space:pre-wrap;word-break:break-word;background:rgba(127,127,127,.08);border:1px solid var(--line);border-radius:12px;padding:12px;max-height:260px;overflow:auto}.ok{color:var(--accent)}.bad{color:var(--danger)}@media(max-width:860px){.wrap{grid-template-columns:1fr}header{display:block}}
</style>
</head>
<body>
<header>
  <div><h1>iCloud Hide My Email 管理</h1><div class="sub">本地服务控制台 · 账号、Cookie、别名、收件箱、状态入口</div></div>
  <div class="row"><span id="svc" class="pill">加载中</span><button onclick="loadAll()">刷新全部</button></div>
</header>
<main class="wrap">
  <section class="stack">
    <div class="card">
      <h2>服务状态</h2>
      <div id="status" class="stack muted">加载中...</div>
      <div class="row" style="margin-top:12px"><button onclick="reloadConfig()">Reload 配置</button><button onclick="syncCookies()" class="primary">同步 Cookie</button></div>
      <p class="muted">日志入口：<code class="mono">./icloud-hme.sh logs</code></p>
    </div>
    <div class="card">
      <h2>账号</h2>
      <select id="account" onchange="loadAliases()"></select>
      <div id="accounts" style="margin-top:12px"></div>
    </div>
    <div class="card">
      <h2>创建别名</h2>
      <div class="stack"><input id="label" placeholder="标签，例如 GitHub 注册"/><button class="primary" onclick="createAlias()">创建 Hide My Email</button></div>
    </div>
    <div class="card">
      <h2>收件箱</h2>
      <div class="stack"><input id="inboxAlias" placeholder="可选：按别名过滤"/><button onclick="loadInbox()">读取最近邮件</button></div>
    </div>
  </section>
  <section class="stack">
    <div class="card"><h2>别名列表 · 状态/备注</h2><div class="muted" style="margin-bottom:10px">加载后可勾选已用/Plus，状态变更会把“已用: 日期, Plus: 日期”写入备注，也可手动编辑并保存到 accounts.json。</div><div id="aliases" class="muted">请选择账号</div></div>
    <div class="card"><h2>输出</h2><pre id="out">Ready.</pre></div>
  </section>
</main>
<script>
let currentAccounts=[];
let currentAliases=[];
const $=id=>document.getElementById(id);
function log(x){$('out').textContent=typeof x==='string'?x:JSON.stringify(x,null,2)}
async function api(path,opt={}){const r=await fetch(path,{headers:{'Content-Type':'application/json'},...opt}); const t=await r.text(); let j; try{j=JSON.parse(t)}catch{j={success:false,message:t}}; if(!r.ok||j.success===false) throw new Error(j.message||('HTTP '+r.status)); return j.data}
function selectedAccount(){return $('account').value || (currentAccounts[0]&&currentAccounts[0].id) || ''}
async function loadStatus(){try{const d=await api('/api/status'); $('svc').textContent=d.status+' · '+(d.addr||location.host); $('svc').className='pill ok'; $('status').innerHTML='<div>地址：<code class="mono">'+(d.addr||location.host)+'</code></div><div>数据：<code class="mono">'+(d.data_dir||'')+'</code></div><div>日志：<code class="mono">'+(d.log_file||'./runtime/icloud-hme.log')+'</code></div><div>时间：'+d.time+'</div>'}catch(e){$('svc').textContent='异常'; $('svc').className='pill bad'; log(e.message)}}
async function loadAccounts(){const data=await api('/api/accounts'); currentAccounts=data||[]; $('account').innerHTML=currentAccounts.map(a=>'<option value="'+a.id+'">'+a.name+' · '+a.id+'</option>').join(''); $('accounts').innerHTML=currentAccounts.map(a=>'<div class="mono">'+a.id+'</div><div>'+a.name+'</div><div class="muted">host='+a.host+' status='+a.status+' icloud='+(a.icloud_email||'-')+'</div>').join('<hr>'); if(currentAccounts.length) await loadAliases()}
async function loadAliases(){
  const id=selectedAccount(); if(!id){$('aliases').textContent='暂无账号';return}
  $('aliases').textContent='加载中...';
  try{
    const d=await api('/api/aliases?account_id='+encodeURIComponent(id));
    currentAliases=d.aliases||[];
    $('aliases').innerHTML='<div class="muted">共 '+d.count+' 个 · 勾选状态或修改备注后保存</div><table><thead><tr><th>邮箱</th><th>标签</th><th>已用</th><th>Plus</th><th>备注</th><th>状态</th><th>操作</th></tr></thead><tbody>'+currentAliases.map((a,i)=>'<tr><td class="mono">'+escapeHtml(a.email||'')+'</td><td>'+escapeHtml(a.label||'')+'</td><td class="flag"><label><input id="used_'+i+'" type="checkbox" '+(a.used?'checked':'')+' onchange="saveAliasMeta('+i+',1)"> <span id="usedText_'+i+'">'+(a.used?'已用':'未用')+'</span></label></td><td class="flag"><label><input id="plus_'+i+'" type="checkbox" '+(a.is_plus?'checked':'')+' onchange="saveAliasMeta('+i+',2)"> <span id="plusText_'+i+'">'+(a.is_plus?'Plus':'非Plus')+'</span></label></td><td><input class="note" id="note_'+i+'" value="'+escapeHtml(a.note||'')+'" placeholder="备注" onkeydown="if(event.keyCode===13)saveAliasMeta('+i+')"></td><td>'+(a.active?'active':'inactive')+'</td><td class="row"><button onclick="saveAliasMeta('+i+')">保存备注</button>'+(a.anonymousId?'<button class="danger" onclick="deleteAlias(currentAliases['+i+'].anonymousId)">删除</button>':'')+(a.anonymousId&&a.active?'<button onclick="deactivateAlias(currentAliases['+i+'].anonymousId)">停用</button>':'')+(a.anonymousId&&!a.active?'<button onclick="reactivateAlias(currentAliases['+i+'].anonymousId)">激活</button>':'')+'</td></tr>').join('')+'</tbody></table>';
    log(d)
  }catch(e){$('aliases').innerHTML='<span class="bad">'+escapeHtml(e.message)+'</span>'; log(e.message)}
}
function nowText(){const d=new Date(),p=n=>String(n).padStart(2,'0'); return d.getFullYear()+'-'+p(d.getMonth()+1)+'-'+p(d.getDate())}
function statusDate(note,key){const m=String(note||'').match(new RegExp(key+'\\s*[:：]\\s*(\\d{4}-\\d{2}-\\d{2})')); if(m)return m[1]; const raw=String(note||'').trim().match(/^\d{4}-\d{2}-\d{2}$/); return key==='已用'&&raw?raw[0]:''}
function statusNote(note,used,isPlus,changed){const today=nowText(); const usedDate=(changed===1&&used)?today:(statusDate(note,'已用')||(used?today:'')); const plusDate=(changed===2&&isPlus)?today:(statusDate(note,'Plus')||(isPlus?today:'')); return [used?'已用: '+usedDate:'',isPlus?'Plus: '+plusDate:''].filter(Boolean).join(', ')}
async function saveAliasMeta(i,fromStatus){const a=currentAliases[i]; if(!a)return; const oldUsed=!!a.used, oldPlus=!!a.is_plus, oldNote=a.note||''; const used=$('used_'+i).checked, isPlus=$('plus_'+i).checked; if(fromStatus)$('note_'+i).value=statusNote($('note_'+i).value,used,isPlus,fromStatus); const note=$('note_'+i).value; try{const d=await api('/api/aliases/meta',{method:'PUT',body:JSON.stringify({account_id:selectedAccount(),email:a.email,used,is_plus:isPlus,note})}); a.used=used; a.is_plus=isPlus; a.note=note; $('usedText_'+i).textContent=used?'已用':'未用'; $('plusText_'+i).textContent=isPlus?'Plus':'非Plus'; log(d)}catch(e){$('used_'+i).checked=oldUsed; $('plus_'+i).checked=oldPlus; $('note_'+i).value=oldNote; $('usedText_'+i).textContent=oldUsed?'已用':'未用'; $('plusText_'+i).textContent=oldPlus?'Plus':'非Plus'; log(e.message)}}
async function createAlias(){const id=selectedAccount(); if(!id)return alert('请选择账号'); const label=$('label').value||('Created '+new Date().toLocaleString()); busy(true); try{const d=await api('/api/create',{method:'POST',body:JSON.stringify({account_id:id,label})}); log(d); await loadAliases()}catch(e){log(e.message)}finally{busy(false)}}
async function deleteAlias(anonymousId){if(!confirm('确认删除这个别名？'))return; const id=selectedAccount(); busy(true); try{const d=await api('/api/aliases/'+encodeURIComponent(anonymousId),{method:'DELETE',body:JSON.stringify({account_id:id})}); log(d); await loadAliases()}catch(e){log(e.message)}finally{busy(false)}}
async function deactivateAlias(anonymousId){await aliasAction(anonymousId,'deactivate')}
async function reactivateAlias(anonymousId){await aliasAction(anonymousId,'reactivate')}
async function aliasAction(anonymousId, action){const id=selectedAccount(); busy(true); try{const d=await api('/api/aliases/'+encodeURIComponent(anonymousId)+'/'+action,{method:'POST',body:JSON.stringify({account_id:id})}); log(d); await loadAliases()}catch(e){log(e.message)}finally{busy(false)}}
async function loadInbox(){const id=selectedAccount(); if(!id)return; const alias=$('inboxAlias').value.trim(); const qs=new URLSearchParams({account_id:id,limit:'20'}); if(alias)qs.set('alias',alias); try{const d=await api('/api/inbox?'+qs); log(d)}catch(e){log(e.message)}}
async function reloadConfig(){try{const d=await api('/api/reload',{method:'POST'}); log(d); await loadAccounts()}catch(e){log(e.message)}}
async function syncCookies(){busy(true); try{const d=await api('/api/sync-cookies',{method:'POST',body:'{}'}); log(d); await reloadConfig(); await loadAccounts()}catch(e){log(e.message)}finally{busy(false)}}
async function loadAll(){await loadStatus(); await loadAccounts()}
function busy(v){document.querySelectorAll('button').forEach(b=>b.disabled=v)}
function escapeHtml(s){return String(s).replace(/[&<>'"]/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;',"'":'&#39;','"':'&quot;'}[c]))}
loadAll().catch(e=>log(e.message));
</script>
</body>
</html>`
