import {createRoot} from 'react-dom/client';
import {useState} from 'react';
import {Bell,ScrollText,SlidersHorizontal,Sun,Moon,ChevronRight} from 'lucide-react';
const pages=['通知管理','系统日志','外观偏好'];
const icons=[Bell,ScrollText,SlidersHorizontal];
const events=['界面资源已加载','通知列表已刷新','外观设置已更新','本地预览已就绪'];
function Preview(){
  const [page,go]=useState(0),[dark,theme]=useState(false),[query,search]=useState('');
  const [enabled,toggle]=useState([true,true,false]);
  function change(on:boolean){document.documentElement.classList.toggle('dark',on);theme(on)}
  return <><aside><strong><img width="36" height="36" src="arnoex.svg" alt=""/>Arnoex</strong><nav>{pages.map((title,i)=>{const Icon=icons[i];return <button key={title} data-sidebar="menu-button" data-active={page===i} onClick={()=>go(i)}><Icon size={18}/>{title}</button>})}</nav></aside>
  <main><header className="arnoex-bar">工作台 <ChevronRight size={15}/>{pages[page]}<button aria-label="切换主题" onClick={()=>change(!dark)}>{dark?<Sun/>:<Moon/>}</button></header>
  <section className="arnoex-workspace"><small>离线预览 · 示例数据</small><h1>{pages[page]}</h1>
  {page===0?<><p>切换渠道仅改变当前页面的显示，不会发送消息。</p><article data-slot="card">{['团队消息','值班通知','每日摘要'].map((title,i)=><div key={title}><span>{title}<small>{['飞书','企业微信','钉钉'][i]}</small></span><button role="switch" aria-checked={enabled[i]} aria-label={title} onClick={()=>toggle(enabled.map((x,j)=>i===j?!x:x))}>{enabled[i]?'已启用':'已停用'}</button></div>)}</article></>:page===1?<><input type="search" placeholder="筛选日志" aria-label="筛选日志" value={query} onChange={e=>search(e.target.value)}/><article data-slot="card">{events.filter(x=>x.includes(query)).map(x=><div key={x}><code>09:0{events.indexOf(x)}</code>{x}</div>)}{!events.some(x=>x.includes(query))&&<div>暂无匹配记录</div>}</article></>:<article data-slot="card"><div>深色模式<button role="switch" aria-checked={dark} onClick={()=>change(!dark)}>{dark?'已开启':'已关闭'}</button></div><div>恢复浅色外观<button onClick={()=>change(false)}>恢复默认</button></div></article>}
  </section></main></>;
}
createRoot(document.getElementById('root')!).render(<Preview/>);
