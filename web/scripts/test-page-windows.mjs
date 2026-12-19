import assert from 'node:assert/strict';
import { pageWindows } from '../src/components/page-windows.ts';
for (let total = 1; total <= 100; total++) {
  for (let page = 1; page <= total; page++) {
    const items = pageWindows(page, total);
    assert.equal(items[0], 1);
    assert.equal(items.at(-1), total);
    assert.ok(items.includes(page) && items.length <= 7);
    const numbers = items.filter(x => x !== '...');
    assert.ok(numbers.every((n,i) => !i || n > numbers[i-1]));
  }
}
assert.deepEqual(pageWindows(5, 1000000), [1,'...',4,5,6,'...',1000000]);
assert.deepEqual(pageWindows(1, Infinity), []);
console.log('PASS 5050 page combinations + large and invalid totals');
