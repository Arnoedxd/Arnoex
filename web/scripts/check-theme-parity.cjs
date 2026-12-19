const fs = require('node:fs');
const path = require('node:path');
process.chdir(path.resolve(__dirname, '..'));
const from = path.resolve('src/app/globals.css');
require('postcss')([require('@tailwindcss/postcss')({base:path.resolve('src')})])
  .process(fs.readFileSync(from,'utf8'),{from}).then(({css})=>{
    const example = '<h1>外观偏好</h1><div data-slot="card"><div data-slot="card">系统</div></div><button data-slot="tabs-trigger" data-state="active">主题</button><table><tr data-slot="table-row"><th data-slot="table-head">名称</th></tr></table>';
    fs.mkdirSync('../studio-preview',{recursive:true});
    const main=fs.readFileSync('src/app/(main)/_components/main-content.tsx','utf8');
    const header=main.slice(main.indexOf('<header'),main.indexOf('</header>')+9);
    if(!header.includes('arnoex-bar')) throw Error('Missing original header');
    const code=require('typescript').transpileModule(`const View=()=>(${header});`,{fileName:'header.tsx',compilerOptions:{jsx:2,target:9}}).outputText;
    const React=require('react');
    const components=['SidebarTrigger','Separator','SearchDialog','UpdateBadge','LayoutControls','ThemeSwitcher','AccountSwitcher'];
    const View=new Function('React','cn','version','currentUser',...components,code+';return View')(React,(...s)=>s.join(' '),'1.0.2',{},...components.map((name,i)=>()=>React.createElement('button',{style:{width:i===2?130:34,height:32}},['☰','|','搜索','↑','⚙','☀','A'][i])));
    const bar=require('react-dom/server').renderToStaticMarkup(React.createElement(View));
    const doc=`<!doctype html><html data-navbar-style="sticky"><meta charset=utf-8><style>${css}</style><body>${bar}<article>正文</article></body></html>`;
    fs.writeFileSync('../studio-preview/header-test.html',`<!doctype html><meta charset=utf-8><iframe style="border:0" srcdoc="${doc.replaceAll('&','&amp;').replaceAll('"','&quot;')}"></iframe><script>onload=()=>{const frame=document.querySelector('iframe'),d=frame.contentDocument,results=[];for(const w of [320,390,768,769,960,1440,3393]){frame.width=w;const b=d.querySelector('header').getBoundingClientRect();const items=[...d.querySelectorAll('button,.arnoex-version')];const ok=items.length===8&&items.every(x=>{const r=x.getBoundingClientRect();return r.width>0&&r.left>=0&&r.right<=w&&r.bottom<=b.bottom+1})&&d.querySelector('article').getBoundingClientRect().top>=b.bottom;results.push([w,b.height,ok])}document.title=JSON.stringify(results)}</script>`);
    fs.writeFileSync('../studio-preview/parity.html',`<!doctype html><meta charset=utf-8><style>${css}</style><section class="arnoex-workspace">${example}</section><section data-slot="sidebar-inset">${example}</section><script>
      const props=['color','fontSize','fontWeight','letterSpacing','lineHeight','borderRadius','boxShadow','transitionDuration'];
      let checks=0; const failures=[];
      for(const theme of ['light','dark']){
        document.documentElement.className=theme;
        const [a,b]=Array.from(document.querySelectorAll('section'),e=>e.querySelectorAll('h1,[data-slot]'));
        a.forEach((item,i)=>{for(const p of props){checks++;if(getComputedStyle(item)[p]!==getComputedStyle(b[i])[p]) failures.push(theme+'-'+i+'-'+p)}});
      }
      document.title=checks+' checks '+JSON.stringify(failures);
    </script>`);
  });
