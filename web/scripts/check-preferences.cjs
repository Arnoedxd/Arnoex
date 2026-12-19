const path=require('node:path'),fs=require('node:fs');
const {webpack}=require('next/dist/compiled/webpack/webpack');
process.chdir(path.resolve(__dirname,'..'));
const dir=path.resolve('../studio-preview/preferences');
fs.mkdirSync(dir,{recursive:true});
fs.writeFileSync(path.join(dir,'preferences.js'),`import React from 'react';import {createRoot} from 'react-dom/client';import {LayoutControls} from '@/app/(main)/_components/sidebar/layout-controls';
import * as D from '@/components/ui/dialog';import * as S from '@/components/ui/sheet';
import * as N from '@/components/ui/sidebar';import {Bell,ScrollText} from 'lucide-react';
const kind=document.body.dataset.kind, h=React.createElement;
if(kind.startsWith('nav')){
 const row=(icon,label,active)=>h(N.SidebarMenuItem,{key:label},h(N.SidebarMenuButton,{isActive:active,'aria-label':label},h(icon),h('span',null,label)));
 createRoot(document.querySelector('main')).render(h(N.SidebarProvider,null,h(N.Sidebar,{collapsible:'icon'},h(N.SidebarHeader,null,h('div',{className:'arnoex-lockup flex items-center'},h('img',{src:'data:image/svg+xml;base64,${fs.readFileSync('public/arnoex.svg').toString('base64')}',width:34}),h('span',null,'Arnoex'))),h(N.SidebarContent,null,h(N.SidebarGroup,null,h(N.SidebarMenu,null,row(Bell,'通知推送',true),row(ScrollText,'系统日志',false))))),h(N.SidebarInset,null,h(N.SidebarTrigger))));
 if(kind==='navmini'||innerWidth<768)setTimeout(()=>document.querySelector('[data-sidebar=trigger]')?.click(),350);
 setTimeout(()=>{document.getAnimations().forEach(a=>a.finish());const side=document.querySelector('[data-sidebar=sidebar]');if(!side){document.title='missing';return}const b=side.getBoundingClientRect();document.title=JSON.stringify({width:innerWidth,sidebar:b.width,inside:b.left>=0&&b.right<=innerWidth,icons:[...side.querySelectorAll('svg')].filter(s=>s.getBoundingClientRect().width>0).length,clipped:[...side.querySelectorAll('span')].filter(s=>s.clientWidth&&s.scrollWidth>s.clientWidth+1).length});},1300);
}else{
const panel=kind==='sheet'?S:D, name=kind==='sheet'?'Sheet':'Dialog';
createRoot(document.querySelector('main')).render(kind==='prefs'?h(LayoutControls):h(panel[name],{defaultOpen:true},h(panel[name+'Content'],null,h(panel[name+'Header'],null,h(panel[name+'Title'],null,'恢复默认外观与工作区布局'),h(panel[name+'Description'],null,'主题、字体和导航栏将恢复为默认设置。')))));
if(kind==='prefs')setTimeout(()=>document.querySelector('button')?.click(),250);
setTimeout(()=>{
const el=document.querySelector('[data-slot=popover-content],[data-slot=dialog-content],[data-slot=sheet-content]'); if(!el){document.title='missing';return;}
el.getAnimations().forEach(a=>a.finish());
const b=el.getBoundingClientRect(), items=[...el.querySelectorAll('button,label,h2,h4,p')];
const before=el.scrollTop;el.scrollTop=el.scrollHeight;
const last=items.at(-1).getBoundingClientRect();el.scrollTop=before;
document.title=[innerWidth,Math.round(b.width),Math.round(b.height),items.filter(x=>x.clientWidth&&x.scrollWidth>x.clientWidth+1).length,b.left>=0&&b.right<=innerWidth&&last.bottom<=innerHeight,el.querySelectorAll('[data-state=on]').length].join(':');
document.title+=':right='+b.right+':bottom='+last.bottom;
},1000);}`);
fs.writeFileSync(path.join(dir,'store.js'),`export const usePreferencesStore=f=>f({themeMode:document.documentElement.className,resolvedThemeMode:document.documentElement.className,themePreset:'default',font:'inter',contentLayout:'full-width',navbarStyle:'sticky',sidebarVariant:'inset',sidebarCollapsible:'icon'});`);
const from=path.resolve('src/app/globals.css');
require('postcss')([require('@tailwindcss/postcss')({base:path.resolve('src')})]).process(fs.readFileSync(from,'utf8'),{from}).then(({css})=>{
  for(const [w,h,theme] of [[390,600,'dark'],[1440,900,'light'],[960,540,'light']]){
    for(const kind of ['prefs','dialog','sheet','nav','navmini']){
    const doc=`<!doctype html><html lang="zh-CN" class="${theme}"><meta charset=utf-8><meta http-equiv="Content-Security-Policy" content="default-src 'none';style-src 'unsafe-inline';script-src 'self' file:"><style>${css}main{padding:12px;text-align:right}</style><body><main></main><script src="bundle.js"></script></body></html>`;
    const content=doc.replace('<body>',`<body data-kind="${kind}">`).replace("default-src 'none';", "default-src 'none';img-src data:;").replace('main{padding:12px;text-align:right}',kind.startsWith('nav')?'':'main{padding:12px;text-align:right}').replace('</body>',kind.startsWith('nav')?'<script src="measure.js"></script></body>':'</body>');
    fs.writeFileSync(path.join(dir,`${kind==='prefs'?'':kind}${w}.html`),`<!doctype html><meta charset=utf-8><style>body{margin:0}iframe{border:0;display:block}</style><iframe width=${w} height=${h} srcdoc="${content.replaceAll('&','&amp;').replaceAll('"','&quot;')}"></iframe><script>setTimeout(()=>document.title=document.querySelector('iframe').contentDocument.title,1800)</script>`);
    }
  }
});
fs.writeFileSync(path.join(dir,'measure.js'),`setTimeout(()=>{
  const content=document.querySelector('[data-sidebar=content]');
  if(!content)return;
  const group=content.firstElementChild;
  for(let i=1;i<10;i++)content.append(group.cloneNode(true));
  const last=content.querySelectorAll('[data-sidebar=menu-button]');
  content.scrollTop=content.scrollHeight;
  const rect=last[last.length-1].getBoundingClientRect(), box=content.getBoundingClientRect();
  document.title=JSON.stringify({items:last.length,overflow:getComputedStyle(content).overflowY,scroll:content.scrollTop,visible:rect.bottom<=box.bottom+1&&rect.top>=box.top});
},1500);`);
fs.writeFileSync(path.join(dir,'font.js'),'export default function font(){ return {variable:"",className:""}; }');
webpack({plugins:[new (require('next/dist/compiled/webpack/webpack').webpack.NormalModuleReplacementPlugin)(/^next\/font\/local$/,path.join(dir,'font.js'))],mode:'production',entry:path.join(dir,'preferences.js'),output:{path:dir,filename:'bundle.js'},optimization:{minimize:false},resolve:{extensions:['.tsx','.ts','.js','.mjs'],modules:[path.resolve('node_modules'),'node_modules'],alias:{'@/stores/preferences/preferences-provider$':path.join(dir,'store.js'),'@':path.resolve('src')}},module:{rules:[{test:/\.tsx?$/,loader:path.resolve('scripts/ui-ts-loader.cjs')}]}},(err,stats)=>{if(err||stats.hasErrors()){console.error(err||stats.toString({all:false,errors:true}));process.exitCode=1;}});
