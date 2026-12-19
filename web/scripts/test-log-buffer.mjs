import assert from 'node:assert/strict';
import { appendLive } from '../src/app/(main)/system/logs/live-buffer.ts';

function original(prev, batch) {
  for (const l of batch) {
    prev = prev.some((x) => x.seq === l.seq) ? prev : [...prev, l].slice(-3000);
  }
  return prev;
}
const rows = (n, start = 0) => Array.from({length:n}, (_,i) => ({seq:start+i, text:String(i)}));
const initial = Object.freeze(rows(3000));
assert.equal(appendLive(initial, []), initial);
assert.equal(appendLive(initial, rows(10)), initial);
for (const base of [[],initial]) {
  for (const batch of [rows(1,3000), rows(8), [...rows(4,2999), ...rows(5), ...rows(5)]]) {
    assert.deepEqual(appendLive(base,batch),original(base,batch));
  }
}
const stream = rows(10000,3000);
for (const count of [200,2000]) {
  const history=rows(count,-count);
  const live=rows(3000,1);
  const mixed=Object.freeze([...history,...live]);
  assert.equal(appendLive(mixed,[live[0]]),mixed);
  for (const batch of [rows(1,3001),rows(256,3001),stream]) {
    const result=appendLive(mixed,batch);
    assert.deepEqual(result.slice(0,count),history);
    assert.deepEqual(result.slice(count),original(live,batch));
  }
}
function run(fn) {
  let current = initial;
  const start = performance.now();
  for (let i=0;i<stream.length;i+=100) current=fn(current,stream.slice(i,i+100));
  return {ms:performance.now()-start,current};
}
const old=[], updated=[];
for(let i=0;i<8;i++) {
  const a=run(original), b=run(appendLive);
  assert.deepEqual(a.current,b.current);
  if(i) { old.push(a.ms); updated.push(b.ms); }
}
const median = a => a.sort((x,y)=>x-y)[3];
console.log('PASS median ms:',median(old),median(updated));

// Distinct persisted rows may share a process-local seq after backend restart.
const rowA = {seq: 7, db_id: 101, text: "a"};
const rowB = {seq: 7, db_id: 102, text: "b"};
assert.deepEqual(appendLive([], [rowA, rowB]).map((x) => x.db_id), [101, 102], "db_id collision");
assert.deepEqual(appendLive([rowA], [rowB, rowA]).map((x) => x.db_id), [101, 102], "db_id replay");
