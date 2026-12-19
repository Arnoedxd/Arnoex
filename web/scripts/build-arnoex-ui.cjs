const fs=require('node:fs'),path=require('node:path');
const {webpack}=require('next/dist/compiled/webpack/webpack');
process.chdir(path.resolve(__dirname,'..'));
const dir=path.resolve('../arnoex-ui');
fs.mkdirSync(dir,{recursive:true});
webpack({mode:'production',optimization:{minimize:false},devtool:false,entry:path.resolve('scripts/arnoex-ui.tsx'),output:{path:dir,filename:'ui.js'},resolve:{extensions:['.tsx','.ts','.js','.mjs'],alias:{'@':path.resolve('src')}},module:{rules:[{test:/\.tsx?$/,loader:path.resolve('scripts/ui-ts-loader.cjs')}]}},(err,stats)=>{
  if(err||stats.hasErrors()){console.error(err||stats.toString({all:false,errors:true}));process.exitCode=1;return;}
  const css=['studio','arnoex'].map(n=>fs.readFileSync(`src/styles/${n}.css`,'utf8')).join('\n');
  const styles=require('lightningcss').transform({filename:'ui.css',code:Buffer.from(css+fs.readFileSync('scripts/arnoex-ui.css','utf8')),minify:true});
  fs.writeFileSync(path.join(dir,'ui.css'),styles.code);
  fs.copyFileSync('public/arnoex.svg',path.join(dir,'arnoex.svg'));
  fs.writeFileSync(path.join(dir,'index.html'),`<!doctype html><html lang="zh-CN"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'self' file:; script-src 'self' file:; img-src 'self' file:; connect-src 'none'; form-action 'none'"><title>Arnoex · 离线预览</title><link rel="stylesheet" href="ui.css"><link rel="icon" href="arnoex.svg"><body><div id="root"></div><script src="ui.js"></script></body></html>`);
  const file=path.join(dir,'ui.js');
  const js=fs.readFileSync(file,'utf8');
  const result=require('next/dist/compiled/terser').minify_sync(js,{format:{comments:'some'}});
  fs.writeFileSync(file,result.code);
  console.log('JS bytes',Buffer.byteLength(js),fs.statSync(file).size,'CSS bytes',styles.code.length);
});
