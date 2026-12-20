const fs=require('fs'),ts=require('typescript'),React=require('react'),{renderToStaticMarkup}=require('react-dom/server');
process.chdir(__dirname+'/..');
const read=p=>fs.readFileSync(p,'utf8');
const source=read('src/app/(auth)/layout.tsx')+`\nfunction Form(){const password='',error='',loading=false,handleSubmit=()=>{};`+read('src/app/(auth)/login/page.tsx').split('  return (').at(-1).replace(/^/,'return (');
const js=ts.transpileModule(source+'\nexport {Form}',{fileName:'preview.tsx',compilerOptions:{jsx:ts.JsxEmit.React,module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022}}).outputText;
const out={};new Function('React','exports','Button','Label','Input',js)(React,out,'button','label','input');
const markup=renderToStaticMarkup(React.createElement(out.default,null,React.createElement(out.Form))).replaceAll('/logo-480.png','data:image/png;base64,'+fs.readFileSync('public/logo-480.png').toString('base64'));
const css=read('src/styles/studio.css');
fs.mkdirSync('../studio-preview',{recursive:true});
for(const theme of ['light','dark'])fs.writeFileSync('../studio-preview/'+theme+'.html',`<!doctype html><html class="${theme}" lang="zh-CN"><meta charset=utf-8><meta name="viewport" content="width=device-width,initial-scale=1"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; img-src data:; form-action 'none'"><title>ARNOEX · 离线样式预览</title><style>${css}
*{box-sizing:border-box;margin:0}body{font:14px 'Microsoft Yahei',sans-serif;color:var(--foreground)}img{height:auto}form{display:flex;flex-direction:column}input,button{font:inherit;display:block;width:100%;padding:0 14px;border:1px solid var(--input);border-radius:var(--radius);background:var(--card);color:inherit}input{margin-top:7px}input[readonly]{background:var(--muted)}button{background:var(--primary);color:var(--primary-foreground);border:0;opacity:.6}p,input[readonly]{color:var(--muted-foreground)}.studio-form{animation:none}</style><body>${markup.replaceAll('<input ','<input disabled ')} </body></html>`);
