import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { runInNewContext } from 'node:vm';
import ts from 'typescript';

function snippet(path, from, to) {
  const source = readFileSync(new URL('../src/' + path, import.meta.url), 'utf8').replace(/\r\n/g, '\n');
  const start = source.indexOf(from), end = source.indexOf(to, start);
  assert.ok(start >= 0 && end > start);
  return ts.transpileModule(source.slice(start,end), {compilerOptions:{target:ts.ScriptTarget.ES2022}}).outputText;
}
const copy = snippet('components/copy-button.tsx','const [copied','return (\n    <Button');
let dispose, timers = 0, notices = 0;
const pending = [];
const click = runInNewContext(copy+'\nhandleCopy', {
  React:{useState:()=>[false,()=>{}],useRef:current=>({current}),useEffect:fn=>{dispose=fn();}},
  text:'sample',successMessage:'ok',toast:{success(){notices++},error(){notices++}},
  setTimeout(){return timers++},clearTimeout(){timers--},copyText:()=>new Promise(resolve=>pending.push(resolve)),
});
const first=click(),second=click();
pending[1](true);await second;
pending[0](false);await first;
assert.deepEqual([timers,notices],[1,1]);
const late=click();dispose();pending[2](true);await late;
assert.deepEqual([timers,notices],[0,1]);
const notify=snippet('app/(main)/system/notify/page.tsx','const { secretKeys, defaultRate }','return (\n    <div');
let prev, cached, calls=0;
const ctx={form:{kind:'a'},meta:{kinds:[{kind:'a',secret_keys:['example'],default_rate_per_min:5}]},
  React:{useMemo(fn,deps){if(!prev || deps.some((v,i)=>v!==prev[i])){calls++;cached=fn();prev=deps;}return cached;}}};
const render=runInNewContext('()=>{'+notify+'\nreturn [secretKeys.has("example"),defaultRate]}',ctx);
for(let i=0;i<100;i++)assert.deepEqual([...render()],[true,5]);
assert.equal(calls,1);
ctx.form.kind='unknown';assert.deepEqual([...render()],[false,0]);
ctx.meta.kinds=[{kind:'unknown',default_rate_per_min:2}];assert.deepEqual([...render()],[false,2]);
assert.equal(calls,3);
console.log('PASS: 0 remaining timers; 1 metadata computation per 100 stable renders; both dependencies invalidate');
