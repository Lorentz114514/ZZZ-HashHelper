'use strict';
const $ = (id) => document.getElementById(id);
const $$ = (sel) => [...document.querySelectorAll(sel)];
const esc = (s) => String(s ?? '').replace(/[&<>"']/g, ch => ({
  '&':'&amp;', '<':'&lt;', '>':'&gt;', '"':'&quot;', "'":'&#39;'
})[ch]);
const number = n => Number(n).toLocaleString('zh-CN');
const paths = {
  agent:'M16 21v-2a4 4 0 0 0-4-4H7a4 4 0 0 0-4 4v2M13.5 7a4 4 0 1 1-8 0 4 4 0 0 1 8 0M19 7v6M16 10h6',
  scan:'M8 3H5a2 2 0 0 0-2 2v3M16 3h3a2 2 0 0 1 2 2v3M3 16v3a2 2 0 0 0 2 2h3m8 0h3a2 2 0 0 0 2-2v-3M3 12h18M8 8h8M8 16h8',
  database:'M4 6a8 3.3 0 1 0 16 0 8 3.3 0 0 0-16 0v12a8 3.3 0 0 0 16 0V6M4 12a8 3.3 0 0 0 16 0',
  history:'M3 5v5h5M3.3 10a9 9 0 1 1 1.5 7.5M12 7v5l3 2',
  help:'M21.5 12a9.5 9.5 0 1 1-19 0 9.5 9.5 0 1 1 19 0M9.3 9a2.8 2.8 0 1 1 4.2 2.5c-1 .5-1.5 1-1.5 2M12 17h.01',
  power:'M12 2v10M6.2 5.9a9 9 0 1 0 11.6 0',
  refresh:'M21 4v6h-6M3 20v-6h6M20.5 10A8.7 8.7 0 0 0 4 8M3.5 14A8.7 8.7 0 0 0 20 16',
  folder:'M2.5 6a2 2 0 0 1 2-2h5l2.5 3h7.5a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2h-15a2 2 0 0 1-2-2ZM3 10h18',
  upload:'M12 16V3M7 8l5-5 5 5M3 16v3a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-3',
  download:'M12 3v13m-5-5 5 5 5-5M3 16v3a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-3',
  play:'M21.5 12a9.5 9.5 0 1 1-19 0 9.5 9.5 0 1 1 19 0M10 8l6 4-6 4z',
  eye:'M2 12s3-7 10-7 10 7 10 7-3 7-10 7S2 12 2 12ZM15 12a3 3 0 1 1-6 0 3 3 0 1 1 6 0',
  search:'M17.5 10.5a7 7 0 1 1-14 0 7 7 0 1 1 14 0ZM16 16l5 5',
  shield:'M12 2 4 5v6c0 5 3 8 8 11 5-3 8-6 8-11V5ZM8.5 11.5l2.3 2.3 4.8-5',
  x:'m6 6 12 12M18 6 6 18',
  loader:'M21 12a9 9 0 1 1-9-9',
  check:'m4 12 5 5L20 6',
  alert:'M10.2 4.8a2 2 0 0 1 3.6 0l8 14a1.4 1.4 0 0 1-1.3 2h-17a1.4 1.4 0 0 1-1.3-2zM12 9v4m0 4h.01',
  lock:'M6 10h12a2 2 0 0 1 2 2v8H4v-8a2 2 0 0 1 2-2ZM7 10V7a5 5 0 0 1 10 0v3m-5 4v2',
  right:'m9 6 6 6-6 6', down:'m6 9 6 6 6-6', arrow:'M3 12h18m-6-6 6 6-6 6',
  ready:'M8 3H4v4m12-4h4v4M4 17v4h4m12-4v4h-4M7 12l3 3 7-7',
};
function icon(name) {
  return '<svg width="18" height="18" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="'+paths[name]+'"/></svg>';
}
$$('[data-icon]').forEach(i=>{i.innerHTML=icon(i.dataset.icon);});
const statusLabels = {all:'全部',ready:'可修复',review:'需确认',blocked:'已拦截',current:'已匹配',unknown:'未收录',applied:'已写入',pending:'待恢复',restored:'已恢复'};
const statusIcons = {ready:'ready',review:'alert',blocked:'lock',current:'check',unknown:'help',applied:'shield',pending:'alert',restored:'check'};
const tag = key => '<span class="tag '+key+'">'+icon(statusIcons[key])+statusLabels[key]+'</span>';
const session = location.hash.slice(1) || sessionStorage.getItem('localSession') || '';
if (session) sessionStorage.setItem('localSession',session);
history.replaceState(null,'','/');
const state = {
  config:null, mode:'library', view:'repair', plan:null, busy:false,
  selected:new Set(), expanded:new Set(), filter:'all', page:0, limit:50,
  rows:[], resources:null, agent:null, histories:null, ended:false
};

async function api(action,data={}) {
  let res;
  try {
    res=await fetch('/api/'+action,{method:'POST',headers:{'Content-Type':'application/json','X-ZZZ-Session':session},body:JSON.stringify(data),cache:'no-store'});
  } catch {
    throw new Error('与本地程序的连接已断开。请重新启动 ZZZ 哈希助手，检查备份记录后再操作。');
  }
  let result;
  try { result=await res.json(); } catch {throw new Error('无法读取本地程序的响应，请重新打开工具。');}
  if (!res.ok) throw new Error(result.error || '请求未能完成');
  return result;
}
let toastTimer;
function toast(text) {
  $('toast').textContent=text;$('toast').hidden=false;
  clearTimeout(toastTimer);toastTimer=setTimeout(()=>{$('toast').hidden=true;},4400);
}
function showError(error) {
  const alert=$('alert');
  alert.innerHTML='<button class="flat mini" aria-label="关闭错误">'+icon('x')+'</button>'+esc(error.message||error);
  alert.hidden=false;
  alert.querySelector('button').onclick=()=>alert.hidden=true;
  alert.scrollIntoView({block:'nearest'});
}
async function task(label,fn) {
  if(state.busy||state.ended)return;
  state.busy=true;
  $('alert').hidden=true;
  $('busyText').textContent=label;
  const timer=setTimeout(()=>{$('busy').hidden=false;},110);
  try {await fn();} catch (error) {showError(error);}
  finally{clearTimeout(timer);$('busy').hidden=true;state.busy=false;}
}

function modal(title,body,ok,action,askReview=false) {
  $('dialogTitle').textContent=title;
  $('dialogContent').innerHTML=body+(askReview?'<label class="confirmLabel"><input id="confirmReview" type="checkbox">我已核对全部所选记录的范围和变更内容</label>':'');
  $('cancel').hidden=!action;
  $('proceed').textContent=ok || '知道了';
  $('proceed').disabled=askReview;
  if(askReview)$('confirmReview').onchange=e=>{$('proceed').disabled=!e.target.checked;};
  $('proceed').onclick=()=>{
    $('dialog').close();
    if(action)action();
  };
  $('dialog').showModal();
  $('dialog').scrollTop=0;
}
$('cancel').onclick=$('closeDialog').onclick=()=>$('dialog').close();
$('help').onclick=()=>modal('使用说明',
  '<h3>1　先选目录</h3><p>关闭游戏或暂停配置编辑。通常选择 <code>XXMI Launcher\\ZZMI\\Mods</code>。也可以先选单个 Mod 文件夹试用。</p>'+
  '<h3>2　选择资料</h3><p>默认使用内置库或上次同步的缓存。点击「同步资料」会从 GitHub 下载公开的角色元数据，不上传本地文件。库日期是仓库提交日期，不代表游戏版本。</p>'+
  '<p>也可以用「本地对照」比较新旧角色资料，用「参考 Mod」读取同款服装的新版配置，用「帧分析」核对现有导出文件名，或使用可信的旧值和新值填写「手动映射」。内置资料不一定覆盖最新更新。</p>'+
  '<h3>3　预览并修复</h3><p>点击一行查看配置段、行号和判断依据。默认只选择明确匹配的项目。索引变化、贴图和推测结果需单独确认。系统配置、备份目录和 DISABLED 开头的项目会被跳过。</p>'+
  '<h3>4　验证与恢复</h3><p>写入前会把原始文件保存到 <code>DISABLED_ZZZHashBackups</code>，需要时在「备份恢复」中选择同一个扫描目录。请保留该目录。</p>'+
  '<p>在允许使用 Mod 的环境中重新加载并查看效果。模型拓扑、骨骼权重、缓冲区格式等变化需要另行修复。官服使用 Mod 存在账号风险。</p>'+
  '<p><a href="https://github.com/leotorrez/ZZ-Model-Importer-Assets" target="_blank" rel="noopener noreferrer">角色资料来源 ↗</a>　<a href="https://github.com/leotorrez/ZZ-Model-Importer" target="_blank" rel="noopener noreferrer">ZZMI 说明 ↗</a></p>');
$('exit').onclick=()=>modal('退出 ZZZ 哈希助手','<p>程序将关闭本机会话。尚未写入的预览会被清除，已保存的备份会继续保留。</p>','退出',()=>task('正在退出…',async()=>{
  await api('exit');state.ended=true;sessionStorage.removeItem('localSession');$('ended').hidden=false;
}));

function showInfo(info){
  state.config.info=info;
  $('catalogName').textContent=info.source+' · '+number(info.profiles)+' 份角色资料';
  $('catalogDate').textContent=info.date+'  /  '+info.head.slice(0,7);
  $('snapshot').title='角色和服装资料，含 '+number(info.known)+' 个历史哈希。日期为仓库提交日期。';
  $('note').textContent=info.note||'';$('note').hidden=!info.note;
}
const headings={
  repair:['Mod 修复','按角色和部件对照哈希，确认后再写入 INI。'],
  library:['角色库','查询角色、服装和历史哈希。资料来自 ZZMI 社区仓库。'],
  d3dx:['D3dx 角色位','安装 ZZZSlots 插件，在管理器里为新角色预留 Mod 位置。'],
  history:['备份恢复','选择修复时使用的目录，查看该位置保存的备份。']
};
function switchView(key){
  if(state.busy||state.ended)return;
  $('toast').hidden=true;
  state.view=key;
  $('alert').hidden=true;
  $$('.nav').forEach(b=>{
    b.classList.toggle('active',b.dataset.view===key);
    if(b.dataset.view===key)b.setAttribute('aria-current','page');else b.removeAttribute('aria-current');
  });
  for(const n of Object.keys(headings))$(n).hidden=key!==n;
  $('title').textContent=headings[key][0];$('subtitle').textContent=headings[key][1];
  $('setup').hidden=key==='library'||key==='d3dx';
  $('catalogStatus').hidden=key==='history'||key==='d3dx';
  if(key==='d3dx'&&!state.manager){
    const mods=$('root').value.trim();
    if(!$('managerPath').value&&/[\\/]home[\\/][^\\/]+[\\/]work[\\/]Mods(?:[\\/]|$)/i.test(mods)){
      $('managerPath').value=mods;
    }
    if($('managerPath').value)detectSlots();
  }
  $('loadHistory').hidden=key!=='history';
  $('scan').hidden=$('options').hidden=key!=='repair';
  if(key==='library')loadLibrary();
  if(key==='history')getHistory();
}
$$('.nav').forEach(b=>{b.onclick=()=>switchView(b.dataset.view);});
$('brand').onclick=e=>{e.preventDefault();switchView('repair');};
function resetPlan(keepSuccess=false) {
  state.plan=null;state.selected.clear();state.expanded.clear();state.rows=[];
  $('result').hidden=true;$('welcome').hidden=false;
  $('results').replaceChildren();
  if(!keepSuccess)$('success').hidden=true;
}
function clearHistory(){
  state.histories=null;$('batches').replaceChildren();$('historyNote').replaceChildren();
}
function pathChange(){
  $('alert').hidden=true;
  $('root').nextElementSibling.hidden=!$('root').value;
  resetPlan();clearHistory();
}
function changeMode(key){
  if(state.mode===key)return;
  state.mode=key;resetPlan();$('alert').hidden=true;
  $$('.switch').forEach(b=>{
    b.classList.toggle('active',b.dataset.mode===key);
    b.setAttribute('aria-pressed',String(b.dataset.mode===key));
  });
  $('syncCheck').hidden=key!=='library';
  $('refPanel').hidden=key!=='reference';
  $('framePanel').hidden=key!=='frame';$('local').hidden=key!=='local';$('manual').hidden=key!=='manual';
}
$$('[data-mode]').forEach(b=>{b.onclick=()=>changeMode(b.dataset.mode);});
['root','old','new','reference','frame','rules'].forEach(id=>{
  $(id).oninput=pathChange;
  if(id!=='rules')$(id).onkeydown=e=>{
    if(e.key==='Enter'&&!e.isComposing){e.preventDefault();if(state.view==='history')getHistory();else scan();}
  };
});
$$('[data-clear]').forEach(b=>{b.onclick=()=>{$(b.dataset.clear).value='';pathChange();$(b.dataset.clear).focus();};});
$$('[data-pick]').forEach(b=>{b.onclick=()=>task('请在系统窗口选择文件夹…',async()=>{
  const input=$(b.dataset.pick);
  const value=await api('pick',{root:input.value});
  if(value){
    input.value=value;
    if(input.id==='managerPath'){clearManager();await inspectSlots();}
    else pathChange();
  }
});});
$('fileLabel').onkeydown=e=>{if(e.key==='Enter'||e.key===' '){e.preventDefault();$('csv').click();}};
$('csv').onchange=()=>task('正在读取对照表…',async()=>{
  const file=$('csv').files[0];if(!file)return;
  $('csv').value='';
  if(file.size>1048576)throw new Error('请选小于 1 MiB 的 UTF-8 CSV 文件');
  $('rules').value=await file.text();pathChange();
});

async function syncCatalog(){
  const old=state.config.info.head;
  const r=await api('sync');
  showInfo(r.info);
  if(r.info.head!==old){resetPlan();state.resources=null;}
  if(state.view==='library')await renderLibraryData();
  toast(r.message);
}
$('sync').onclick=()=>task('正在比对 GitHub 角色资料…',syncCatalog);

function showNotices(element,notices){
  element.hidden=!notices.length;
  element.innerHTML=notices.length?'<details open class="notices"><summary>扫描提示（'+notices.length+'）</summary>'+notices.map(n=>'<p>'+esc(n)+'</p>').join('')+'</details>':'';
}
function mountPlan(plan) {
  state.plan=plan;state.filter='all';state.page=0;state.expanded.clear();
  state.selected=new Set(plan.rows.filter(r=>r.status==='ready').map(r=>r.id));
  $('find').value='';$('welcome').hidden=true;$('success').hidden=true;
  $('result').hidden=false;$('demoBanner').hidden=!plan.demo;
  $('actions').hidden=!!plan.demo;
  if(!plan.demo){$('root').value=plan.root;$('root').nextElementSibling.hidden=false;}
  const s=plan.summary;
  $('total').textContent=number(s.files)+' 个 INI · '+number(plan.rows.length)+' 条记录 · '+plan.source.source;
  $('total').title='跳过 '+s.skipped+' 个目录或配置文件';
  showNotices($('notices'),plan.notices);
  filterRows();
}
function scan(){
  if(!$('root').value.trim()){$('root').focus();showError(new Error('请先选择 Mods 目录，或点击「查看只读示例」。'));return;}
  task('正在扫描本地配置…',async()=>{
    resetPlan();
    if(state.mode==='library'&&$('autoSync').checked){
      $('busyText').textContent='正在同步角色资料…';
      await syncCatalog();
      $('busyText').textContent='正在扫描本地配置…';
    }
    const request={root:$('root').value,mode:state.mode};
    if(state.mode==='local'){request.old=$('old').value;request.new=$('new').value;}
    if(state.mode==='reference')request.new=$('reference').value;
    if(state.mode==='frame')request.new=$('frame').value;
    if(state.mode==='manual')request.rules=$('rules').value;
    const plan=await api('scan',request);mountPlan(plan);
    if(!plan.summary.ready&&!plan.summary.review&&plan.rows.length)toast('未发现可写入的变更，请查看各项状态。');
  });
}
$('scan').onclick=scan;
$('demo').onclick=()=>task('正在准备示例…',async()=>mountPlan(await api('demo')));
$('leaveDemo').onclick=()=>resetPlan();

function filterRows() {
  if (!state.plan)return;
  const text=$('find').value.trim().toLowerCase();
  const all=state.plan.rows;
  const match=all.filter(r=>!text||[r.agent,r.label,r.path,r.section,r.old,r.new,r.part,r.kind].some(v=>v.toLowerCase().includes(text)));
  state.rows=match.filter(r=>state.filter==='all'||state.filter===r.status);
  const tabs=['all','ready','review','blocked','current','unknown'];
  $('filters').innerHTML=tabs.map(k=>{
    const n=k==='all'?match.length:match.filter(r=>r.status===k).length;
    return '<button class="status '+(state.filter===k?'active':'')+'" data-filter="'+k+'" aria-pressed="'+(state.filter===k)+'">'+statusLabels[k]+'<b>'+number(n)+'</b></button>';
  }).join('');
  state.page=0;renderRows();
}
$('filters').onclick=e=>{
  const b=e.target.closest('[data-filter]');if(!b)return;
  state.filter=b.dataset.filter;filterRows();
};
$('find').oninput=filterRows;
function details(r){
  let html='<tr class="detail"><td colspan="6"><p><strong>'+esc(r.why)+'</strong></p>';
  html+='<p class="fullPath">'+esc(r.path)+'　<code>['+esc(r.section)+']</code>　L'+r.line+'</p>';
  if(r.source)html+='<p>匹配依据　'+esc(state.plan.source.source)+'　'+esc(r.source)+'</p>';
  for(const op of r.changes||[]){
    html+='<div class="fieldChange"><small>L'+op.line+'</small><code>'+esc(op.field)+'</code> <code>'+esc(op.from)+'</code>'+icon('arrow')+'<b class="mono">'+esc(op.to)+'</b></div>';
  }
  return html+'</td></tr>';
}
function renderRows(){
  const list=state.rows,start=state.page*state.limit,end=Math.min(start+state.limit,list.length);
  $('results').innerHTML=list.slice(start,end).map(r=>{
    const expanded=state.expanded.has(r.id);
    const allowed=['review','ready'].includes(r.status);
    const checked=state.selected.has(r.id);
    const title=r.label || r.agent || '未识别';
    const agent=r.agent&&r.agent!==title?'<span>'+esc(r.agent)+'</span>':'';
    const resources=[r.part,r.kind].filter(Boolean).join(' / ');
    const cfg=r.path.split('/'),name=cfg.pop();
    const changes=r.changes || [];
    const extra=changes.filter(o=>o.field!=='hash').length;
    let row='<tr class="dataRow'+(checked?' selected':'')+(expanded?' expanded':'')+'" data-row="'+r.id+'">'+
      '<td class="checks"><input type="checkbox" data-check="'+r.id+'" aria-label="选择 '+esc(title)+' 第 '+r.line+' 行" '+(!allowed?'disabled ':'')+(checked?'checked':'')+'></td>'+
      '<td><div class="actor"><strong title="'+esc(title+' '+r.agent)+'">'+esc(title)+agent+'</strong><small title="'+esc(resources)+'">'+esc(resources||'—')+'</small></div></td>'+
      '<td><div class="hashPair '+(r.status==='review'?'risk':'')+'"><span class="hash">'+esc(r.old||'—')+'</span>'+
      (r.new&&r.new!==r.old?icon('arrow')+'<span class="hash new">'+esc(r.new)+'</span>':'')+'</div>'+
      (extra?'<span class="extraCount">另有 '+extra+' 处索引条件</span>':'')+'</td>'+
      '<td><div class="config" title="'+esc(r.path)+'"><strong>'+esc(name)+'</strong><small>'+esc(cfg.join('/')+(cfg.length?' · ':''))+'L'+r.line+'</small></div></td>'+
      '<td title="'+esc(r.why)+'">'+tag(r.status)+'</td>'+
      '<td class="openDetail"><button class="flat" aria-label="'+(expanded?'收起':'查看')+'第 '+r.line+' 行详情" aria-expanded="'+expanded+'">'+icon('down')+'</button></td></tr>';
    if(expanded)row+=details(r);
    return row;
  }).join('')||'<tr><td class="noRows" colspan="6">没有符合条件的配置段</td></tr>';
  $('pages').hidden=list.length<=state.limit;
  $('pages').innerHTML='<span>'+(start+1)+' – '+end+' / '+number(list.length)+'</span><button class="secondary" data-page="-1" '+(!start?'disabled':'')+'>上一页</button><button class="secondary" data-page="1" '+(end===list.length?'disabled':'')+'>下一页</button>';
  updateActions();
}
$('pages').onclick=e=>{
  const b=e.target.closest('[data-page]');if(!b||b.disabled)return;
  state.page+=Number(b.dataset.page);renderRows();$('filters').scrollIntoView({block:'start'});
};
function toggleDetail(id) {
  if(state.expanded.has(id))state.expanded.delete(id);else state.expanded.add(id);
  renderRows();
}
$('results').onclick=e=>{
  const tr=e.target.closest('[data-row]');if(!tr||e.target.closest('.checks'))return;
  const id=Number(tr.dataset.row);
  toggleDetail(id);
  if(e.detail===0)$('results').querySelector('[data-row="'+id+'"] button')?.focus({preventScroll:true});
};
$('results').onchange=e=>{
  const b=e.target.closest('[data-check]');if(!b||b.disabled)return;
  const id=Number(b.dataset.check);
  if(b.checked)state.selected.add(id);else state.selected.delete(id);
  if(b.checked&&state.plan.rows[id-1].status==='review'&&!state.expanded.has(id)){
    toggleDetail(id);
    $('results').querySelector('[data-check="'+id+'"]')?.focus({preventScroll:true});
  }else{
    b.closest('tr').classList.toggle('selected',b.checked);
    updateActions();
  }
};
$('all').onchange=e=>{
  for(const r of state.rows){
    if(r.status!=='ready')continue;
    if(e.target.checked)state.selected.add(r.id);else state.selected.delete(r.id);
  }
  renderRows();
};
const selection=()=>[...state.selected].map(id=>state.plan.rows[id-1]);
function updateActions(){
  const list=selection();
  const eligible=state.rows.filter(r=>r.status==='ready');
  const checked=eligible.filter(r=>state.selected.has(r.id)).length;
  $('all').disabled=eligible.length===0;
  $('all').indeterminate=checked>0&&checked!==eligible.length;
  $('all').checked=eligible.length>0&&checked===eligible.length;
  $('apply').disabled=state.plan.demo||!list.length;
  const reviews=list.filter(r=>r.status==='review').length;
  const hidden=list.length-state.rows.filter(r=>state.selected.has(r.id)).length;
  $('scope').hidden=eligible.length===0||!hidden;
  $('deselect').hidden=!list.length;
  $('selected').textContent='已选 '+number(list.length)+' 条 · '+number(new Set(list.map(r=>r.path)).size)+' 个文件';
  $('backupHint').textContent=[hidden?'含 '+hidden+' 条筛选外记录':'',reviews?'含 '+reviews+' 条需确认项':'','写入前自动备份'].filter(Boolean).join(' · ');
}
$('deselect').onclick=()=>{state.selected.clear();renderRows();};
$('scope').onclick=()=>{
  state.selected=new Set(state.rows.filter(r=>r.status==='ready').map(r=>r.id));
  renderRows();
};
$('apply').onclick=()=>{
  if(!state.plan||state.plan.demo||!state.selected.size)return;
  const list=selection(),ids=list.map(r=>r.id),plan=state.plan;
  const paths=[...new Set(list.map(r=>r.path))];
  const conditions=list.filter(r=>r.status==='review');
  const fields=list.reduce((n,r)=>n+r.changes.length,0);
  const excluded=list.length-state.rows.filter(r=>state.selected.has(r.id)).length;
  const when=excluded?'<p class="warning">含 '+excluded+' 条不在当前筛选结果中的已选记录。</p>':'';
  const review=conditions.length?'<p class="warning">包括 '+conditions.length+' 条需确认项。请核对索引、贴图和推测结果。哈希更新无法修复模型或权重变化。</p>':'';
  modal('备份并修复 '+paths.length+' 个文件？',
    '<p>将更新 '+list.length+' 个配置段中的 '+fields+' 处字段。请先关闭游戏和配置编辑器。</p>'+
    '<div class="dialogBox"><strong>'+esc(plan.root)+'</strong><br>'+paths.slice(0,5).map(esc).join('<br>')+(paths.length>5?'<br>… 另有 '+(paths.length-5)+' 个文件':'')+'</div>'+
    '<p>原件将保存到该目录下的 <code>'+esc(/[\\/]work[\\/]Mods$/i.test(plan.root)?'_ZZZHashBackups':state.config.backupName)+'</code>。</p>'+when+review,
    '确认修复',()=>task('正在校验原件、备份并写入…',async()=>{
      const batch=await api('apply',{plan:plan.id,ids,reviewed:conditions.length>0});
      resetPlan();clearHistory();
      $('success').innerHTML=icon('check')+'<span>已备份并修复 '+batch.files+' 个 INI，共 '+batch.fields+' 处。可再次扫描核对结果。</span><button class="link" id="seeHistory">查看备份</button>';
      $('success').hidden=false;$('seeHistory').onclick=()=>switchView('history');
      $('success').scrollIntoView({block:'nearest'});
    }),conditions.length>0||excluded>0);
};
$('export').onclick=()=>{
  if(!state.plan)return;
  // Reports contain relative paths only. Remove ephemeral session identifiers.
  const {id,root,notices,...report}=state.plan;
  const {note,...source}=report.source;
  report.source=source;
  report.selectedIds=[...state.selected];
  const blob=new Blob([JSON.stringify(report,null,2)],{type:'application/json;charset=utf-8'});
  const a=document.createElement('a');a.href=URL.createObjectURL(blob);
  a.download='ZZZ-scan-'+new Date().toISOString().slice(0,10)+(report.demo?'-demo':'')+'.json';
  document.body.append(a);a.click();a.remove();setTimeout(()=>URL.revokeObjectURL(a.href),5000);
};

function loadLibrary(){return task('正在读取角色资料…',renderLibraryData);}
async function renderLibraryData(){
  if(!state.resources)state.resources=await api('library');
  drawLibrary();
}
function drawLibrary(){
  if(!state.resources)return;
  const q=$('catalogQuery').value.trim().toLowerCase().replace(/^0x/,'');
  const rows=state.resources.filter(r=>{
    if($('changed').checked&&!r.previous?.length)return false;
    return !q||[r.name,r.agent,r.hash,...(r.previous||[])].some(s=>s.toLowerCase().includes(q));
  });
  const map=new Map(rows.map(r=>[r.agent,r.name]));
  if(!map.has(state.agent))state.agent=map.keys().next().value;
  $('profiles').innerHTML=[...map].map(([key,name])=>
    '<button data-agent="'+esc(key)+'" class="profile '+(state.agent===key?'active':'')+'" aria-pressed="'+(state.agent===key)+'"><span><strong>'+esc(name)+'</strong><small>'+esc(key)+'</small></span>'+icon('right')+'</button>'
  ).join('')||'<div class="noRows">未找到角色</div>';
  const list=rows.filter(r=>r.agent===state.agent);
  $('agent').textContent=map.get(state.agent)||'没有匹配结果';
  $('agentSub').textContent=list.length?state.agent+'   /   '+list.length+' 条记录   /   最近变更 '+list[0].date:'请尝试其他名称或哈希';
  const hash=(v,kind)=>'<button class="hash '+kind+'" data-copy="'+esc(v)+'" title="复制 '+esc(v)+'">'+esc(v)+'</button>';
  $('values').innerHTML=list.map(r=>'<tr><td>'+esc(r.part)+(r.group?' <small>· '+esc(r.group)+'</small>':'')+'</td><td>'+esc(r.kind)+'</td><td>'+hash(r.hash,'copyNow')+'</td><td>'+(r.previous||[]).map(v=>hash(v,'old')).join('')+(!r.previous?'—':'')+'</td></tr>').join('')||'<tr><td class="noRows" colspan="4">没有符合条件的资源</td></tr>';
  document.querySelector('.resources .tableWrap').scrollTop=0;
}
$('catalogQuery').oninput=()=>{$('profiles').scrollTop=0;drawLibrary();};
$('changed').onchange=drawLibrary;
$('profiles').onclick=e=>{
  const b=e.target.closest('[data-agent]');if(!b)return;
  state.agent=b.dataset.agent;drawLibrary();
  $('profiles').querySelector('.active')?.focus({preventScroll:true});
};
$('values').onclick=async e=>{
  const b=e.target.closest('[data-copy]');if(!b)return;
  try{await navigator.clipboard.writeText(b.dataset.copy);toast('已复制 '+b.dataset.copy);}
  catch{const rng=document.createRange();rng.selectNodeContents(b);const sel=getSelection();sel.removeAllRanges();sel.addRange(rng);toast('已选中，请按 Ctrl+C 复制');}
};

function emptyHistory(title,description) {
  $('batches').innerHTML='<div class="panel empty">'+icon('history')+'<h2>'+esc(title)+'</h2><p>'+esc(description)+'</p></div>';
}
async function renderHistory(){
  clearHistory();
  const root=$('root').value.trim();
  if(!root){emptyHistory('选择原来的扫描目录','备份按修复时选择的目录保存。');return;}
  const h=await api('history',{root});state.histories=h;
  $('root').value=h.root;$('root').nextElementSibling.hidden=false;
  showNotices($('historyNote'),h.notices);
  if(!h.items.length){emptyHistory('这个目录还没有备份','修复前，程序会先备份原始 INI 文件。');return;}
  $('batches').innerHTML=h.items.map(b=>{
    const stamp=new Date(b.created).toLocaleString('zh-CN',{hour12:false});
    return '<article class="panel batch"><div><div class="batchTitle"><h3>'+esc(stamp)+'</h3>'+tag(b.state)+'</div>'+
      '<div class="batchInfo"><span>'+b.files+' 个文件 · '+b.fields+' 处字段</span><span>'+esc(b.source)+'</span></div>'+
      '<small class="mono">'+esc(b.id)+'</small>'+
      '<details><summary>查看原文件路径</summary>'+(b.sample||[]).map(f=>'<p>'+esc(f)+'</p>').join('')+
      (b.files>(b.sample?.length||0)?'<p>完整列表见备份文件夹下的 manifest.json。</p>':'')+'</details></div>'+
      (b.state==='restored'?'':'<button class="secondary" data-restore="'+esc(b.id)+'">'+icon('history')+'恢复此批次</button>')+'</article>';
  }).join('');
}
function getHistory(){return task('正在读取备份…',renderHistory);}
$('loadHistory').onclick=getHistory;
$('batches').onclick=e=>{
  const button=e.target.closest('[data-restore]');if(!button)return;
  const h=state.histories,b=h.items.find(item=>item.id===button.dataset.restore);
  if(!b)return;
  modal('恢复 '+b.files+' 个文件？',
    '<p>将把这个批次修改的 INI 恢复为修复前的内容。</p><div class="dialogBox">'+esc(h.root)+'<br><code>'+esc(b.id)+'</code></div>'+
    '<p>如果发现后续编辑、原件损坏或路径变化，程序会停止恢复并保留当前文件。</p>','确认恢复',
    ()=>task('正在校验备份并恢复…',async()=>{
      const restored=await api('restore',{root:h.root,id:b.id});
      resetPlan();await renderHistory();toast('已恢复 '+restored.files+' 个文件');
    }));
};
function clearManager(){
  state.manager=null;
  $('slotResult').hidden=true;
  $('alert').hidden=true;
  $('managerHelp').textContent='可选择 d3dxSkinManage.exe 所在文件夹，或管理器下的 home、用户文件夹、work\\Mods。';
}
function showManager(m){
  state.manager=m;
  $('managerPath').value=m.root;
  $('slotResult').hidden=false;
  $('profileList').textContent='发现用户 · '+m.users.join('、');
  $('installSlots').hidden=!['ready','upgrade'].includes(m.status);
  const statuses={
    ready:['已识别管理器目录','安装前请退出 D3dx。仅在 plugins 下新增 ZZZSlots，不会改动现有插件和账号。'],
    upgrade:['检测到 v1.1.0','安装前退出 D3dx，升级时会将旧插件移出 plugins 备份。'],
    installed:['已安装 ZZZSlots','重开 D3dx 即可查看 3.4 起的实装角色。'],
    conflict:['已有其他版本或自定义文件','没有覆盖任何文件。如需换版，退出 D3dx，把原 plugins\\ZZZSlots 文件夹移到 plugins 外备份后重新检测。']
  };
  [$('managerState').textContent,$('managerHelp').textContent]=statuses[m.status];
}
async function inspectSlots(){
  clearManager();
  const root=$('managerPath').value.trim();
  if(!root)throw new Error('请先选择包含 d3dxSkinManage.exe 的文件夹。');
  showManager(await api('d3dx',{root}));
}
function detectSlots(){task('正在识别管理器…',inspectSlots);}
$('managerPath').oninput=clearManager;
$('managerPath').onkeydown=e=>{if(e.key==='Enter'&&!e.isComposing)detectSlots();};
$('detectSlots').onclick=detectSlots;
$('installSlots').onclick=()=>{
  const m=state.manager;
  if(!m||!m.id||!['ready','upgrade'].includes(m.status))return;
  modal('安装 ZZZSlots 插件？',
    '<p>请先退出 D3dx。下次打开管理器时，它会通过原生插件接口加载本地 Python 插件。</p>'+
    '<div class="dialogBox"><strong>'+esc(m.root)+'\\plugins\\ZZZSlots</strong></div>'+
    '<p>插件每 12 小时检查 BWIKI 实装图鉴，分类参考 Enka。已有分类保持不变。</p>',
    '确认安装',()=>task('正在校验并安装插件…',async()=>{
      clearManager();
      showManager(await api('slots',{id:m.id}));
      toast('已安装插件，请重新打开 D3dx');
    }));
};

async function start(){
  try{
    state.config=await api('info');showInfo(state.config.info);
    $('version').textContent='ZZZ HashHelper  /  v'+state.config.version;
    $('root').value=state.config.root||'';
    $('managerPath').value=state.config.manager||'';
    pathChange();
    if(state.config.managerFirst)switchView('d3dx');
    if(!state.config.picker)$$('[data-pick]').forEach(b=>{b.hidden=true;});
    setInterval(async()=>{
      if(state.ended)return;
      try{await api('ping');}
      catch(err){if(!state.ended){$('connection').textContent='连接已断开';showError(err);}}
    },30000);
  }catch(err){$('connection').textContent='连接已断开';showError(err);}
}
start();
