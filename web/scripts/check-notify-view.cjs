// Offline render of the actual initial notification route, without API calls.
const fs=require('node:fs'), path=require('node:path'),ts=require('typescript');
const React=require('react'),{renderToStaticMarkup}=require('react-dom/server');
process.chdir(path.resolve(__dirname,'..'));
const source=path.resolve('src');
const cache=new Map();
let pagePath='';
function load(file){
  if(cache.has(file))return cache.get(file);
  const out={};cache.set(file,out);
  const code=ts.transpileModule(fs.readFileSync(file,'utf8'),{fileName:file,compilerOptions:{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022,jsx:ts.JsxEmit.ReactJSX,esModuleInterop:true}}).outputText;
  new Function('exports','require',code)(out,id=>{
    if(id==='@/lib/api')return {api:{}};
    if(id==='next/navigation')return {usePathname:()=>pagePath,useRouter:()=>({})};
    if(id==='next/link')return ({children,href,prefetch,replace,...props})=>React.createElement('a',props,children);
    if(id==='@/hooks/use-current-user')return {useCurrentUser:()=>({id:'demo',name:'预览用户',avatar:'',email:''})};
    if(id==='@/lib/auth')return {auth:{}};
    if(id==='@/config/app-config')return {APP_CONFIG:{name:'Arnoex'}};
    if(id==='@/stores/preferences/preferences-provider')return {usePreferencesStore:f=>f({isSynced:true,sidebarVariant:'inset',sidebarCollapsible:'icon',themeMode:'system'})};
    if(id==='@/lib/fonts/registry')return {fontOptions:[]};
    if(id==='./update-badge')return {UpdateBadge:()=>null};
    if(!id.startsWith('@/')&&!id.startsWith('.'))return require(id);
    const base=id.startsWith('@/')?path.join(source,id.slice(2)):path.resolve(path.dirname(file),id);
    return load(['.tsx','.ts','/index.ts'].map(ext=>base+ext).find(fs.existsSync));
  });return out;
}
async function main(){
  const from=path.resolve('src/app/globals.css');
  const {css}=await require('postcss')([require('@tailwindcss/postcss')({base:source})]).process(fs.readFileSync(from,'utf8'),{from});
  fs.mkdirSync('../studio-preview',{recursive:true});
  if(process.argv.includes('--alerts-only')){
    const {Alert,AlertTitle,AlertDescription,AlertAction}=load(path.resolve('src/components/ui/alert.tsx'));
    const h=React.createElement;
    const note=renderToStaticMarkup(h(Alert,{variant:'destructive'},h(AlertTitle,null,'暂时无法加载'),h(AlertDescription,null,'请稍后重试。'+ 'A'.repeat(70)),h(AlertAction,null,h('button',null,'重试'))));
    fs.writeFileSync('../studio-preview/alerts.html',`<!doctype html><meta charset=utf-8><style>${css}</style><main>${note}</main><script>
    const main=document.querySelector('main'),a=document.querySelector('[data-slot=alert-action]'),d=document.querySelector('[data-slot=alert-description]');
    const checks=[];for(const theme of ['light','dark']){document.documentElement.className=theme;for(const width of [280,390,720]){main.style.width=width+'px';const x=a.getBoundingClientRect(),y=d.getBoundingClientRect(); checks.push([theme,width,main.scrollWidth<=width&&x.right<=width&&(x.left>=y.right||x.top>=y.bottom)])}}document.title=JSON.stringify(checks)</script>`);
    return;
  }
  const missing=renderToStaticMarkup(React.createElement(load(path.resolve('src/app/not-found.tsx')).default))
    .replaceAll('/arnoex.svg','data:image/svg+xml;base64,'+fs.readFileSync('public/arnoex.svg').toString('base64'));
  for(const [width,theme] of [[390,'dark'],[1440,'light']]) {
    const html=`<!doctype html><html lang="zh-CN" class="${theme}"><meta charset=utf-8><meta http-equiv="Content-Security-Policy" content="default-src 'none';style-src 'unsafe-inline';img-src data:"><style>${css}</style><body inert>${missing}</body></html>`;
    fs.writeFileSync(`../studio-preview/404-${width}.html`,`<!doctype html><meta charset=utf-8><style>body{margin:0}iframe{display:block;border:none;height:100vh}</style><iframe width="${width}" srcdoc="${html.replaceAll('&','&amp;').replaceAll('"','&quot;')}"></iframe><script>onload=()=>{const d=document.querySelector('iframe').contentDocument;document.title=JSON.stringify([d.documentElement.clientWidth,d.documentElement.scrollWidth,d.querySelector('img').naturalWidth,[...d.querySelectorAll('h1,p,a')].filter(e=>e.scrollWidth>e.clientWidth+1).length])}</script>`);
  }
  if(process.argv.includes('--404-only'))return;
  const Layout=load(path.resolve('src/app/(auth)/layout.tsx')).default;
  for(const name of ['login','setup']) {
    const src=fs.readFileSync(`src/app/(auth)/${name}/page.tsx`,'utf8');
    const pending=src.match(/<div role="status" className="ember-pending">[^<]+<\/div>/)?.[0];
    if(!pending)throw Error(name+' missing pending state');
    const content=renderToStaticMarkup(React.createElement(Layout,null,React.createElement('div',{dangerouslySetInnerHTML:{__html:pending}}))).replace('<div><div role="status"','<div role="status"').replace('</div></div></main>','</div></main>').replaceAll('/arnoex.svg','data:image/svg+xml;base64,'+fs.readFileSync('public/arnoex.svg').toString('base64'));
    fs.writeFileSync(`../studio-preview/pending-${name}.html`,`<!doctype html><meta charset=utf-8><style>${css}</style><body>${content}<script>onload=()=>{const n=document.querySelector('[role=status]');document.title=JSON.stringify({overflow:document.documentElement.scrollWidth>innerWidth,visible:n.getBoundingClientRect().bottom<=innerHeight,animation:getComputedStyle(n,'::before').animationName})}</script>`);
  }
  if(process.argv.includes('--pending-only'))return;
  for(const route of ['login','setup','unavailable']) {
    const page=route==='login'?'login':'setup';
    const src=fs.readFileSync(`src/app/(auth)/${page}/page.tsx`,'utf8');
    const start=src.lastIndexOf('  return (');
    if(start<0) throw Error('missing form');
    const code=ts.transpileModule(`function Form(){const password='',confirm='',error='',loading=false,unavailable=${route==='unavailable'},handleSubmit=()=>{};${src.slice(start)}`,{fileName:'form.tsx',compilerOptions:{jsx:ts.JsxEmit.React,target:ts.ScriptTarget.ES2022}}).outputText;
    const Form=new Function('React','Button','Label','Input',code+';return Form')(React,...['button','label','input'].map(x=>load(path.resolve(`src/components/ui/${x}.tsx`))[x[0].toUpperCase()+x.slice(1)]));
    const body=renderToStaticMarkup(React.createElement(Layout,null,React.createElement(Form))).replaceAll('/arnoex.svg','data:image/svg+xml;base64,'+fs.readFileSync('public/arnoex.svg').toString('base64'));
    for(const width of [390,1440]) {
      const html=`<!doctype html><html lang="zh-CN" class="${width===390?'dark':'light'}"><meta charset=utf-8><meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; img-src data:; form-action 'none'"><style>${css}.studio-form{animation:none}</style><body inert>${body}</body></html>`;
      const doc=html.replaceAll('&','&amp;').replaceAll('"','&quot;');
      fs.writeFileSync(`../studio-preview/${route}-${width}.html`,`<!doctype html><meta charset=utf-8><style>body{margin:0}iframe{display:block;border:none;height:100vh}</style><iframe width="${width}" srcdoc="${doc}"></iframe><script>onload=()=>{const d=document.querySelector('iframe').contentDocument;document.title=[d.documentElement.clientWidth,d.documentElement.scrollWidth,Array.from(d.querySelectorAll('button,h2,p,label')).filter(n=>n.scrollWidth>n.clientWidth+1 && n.clientWidth).length,d.querySelector('h2').innerText].join(':')}</script>`);
    }
  }
  for(const [route,title] of [['notify','通知推送'],['logs','系统日志']]) {
    const component=load(path.resolve(`src/app/(main)/system/${route}/page.tsx`)).default;
    const body=renderToStaticMarkup(React.createElement(component));
    if(!body.includes(title))throw Error('title missing');
    pagePath='/system/'+route;
    const h=React.createElement, ui=load(path.resolve('src/components/ui/sidebar.tsx'));
    const {AppSidebar}=load(path.resolve('src/app/(main)/_components/sidebar/app-sidebar.tsx'));
    const {MainContent}=load(path.resolve('src/app/(main)/_components/main-content.tsx'));
    const {TooltipProvider}=load(path.resolve('src/components/ui/tooltip.tsx'));
    const frame=h(ui.SidebarProvider,{style:{'--sidebar-width':'17rem'}},h(AppSidebar),h(ui.SidebarInset,{className:'min-w-0 overflow-x-hidden'},h(MainContent,null,h(component))));
    const shell=renderToStaticMarkup(h(TooltipProvider,null,frame)).replaceAll('/arnoex.svg','data:image/svg+xml;base64,'+fs.readFileSync('public/arnoex.svg').toString('base64'));
    for(const theme of ['light','dark'])fs.writeFileSync(`../studio-preview/frame-${route}-${theme}.html`,`<!doctype html><html lang="zh-CN" class="${theme}"><meta charset=utf-8><meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; img-src data:;script-src 'nonce-check'"><style>${css}</style><body inert>${shell}<script nonce="check">onload=()=>{const items=[...document.querySelectorAll('[data-sidebar=content] [data-sidebar=menu-item]')];document.title=JSON.stringify([items.length,items.filter(n=>n.getBoundingClientRect().bottom<=innerHeight).length,document.documentElement.scrollWidth,innerWidth])}</script></body></html>`);
    for(const theme of ['light','dark'])fs.writeFileSync(`../studio-preview/${route}-${theme}.html`,`<!doctype html><html lang="zh-CN" class="${theme}"><meta charset=utf-8><meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; script-src 'nonce-check'"><style>${css}</style><body><main class="arnoex-workspace p-4 md:p-6">${body}</main><script nonce="check">onload=()=>{document.title='width:'+document.documentElement.clientWidth+' scroll:'+document.documentElement.scrollWidth+' heading:'+document.querySelector('h1').innerText}</script></body></html>`);
    for(const width of [390,1440,3393]) {
      const mode=width===390?'dark':'light';
      const page=fs.readFileSync(`../studio-preview/${route}-${mode}.html`,'utf8');
      const doc=page.replaceAll('&','&amp;').replaceAll('"','&quot;');
      fs.writeFileSync(`../studio-preview/${route}-${width}.html`, `<!doctype html><meta charset=utf-8><style>body{margin:0}iframe{display:block;border:none;height:100vh}</style><iframe width="${width}" onload="document.title=this.contentDocument.title" srcdoc="${doc}"></iframe>`);
    }
    console.log(route,body.length);
  }
}
main().catch(e=>{console.error(e);process.exitCode=1});
