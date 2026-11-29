const {test}=require('node:test');
const assert=require('node:assert/strict');
const time=require('../nethera-time.js');
test('UTC cloud timestamps show Austrian winter and summer time',()=>{
 const options={hour:'2-digit',minute:'2-digit',hourCycle:'h23'};
 assert.equal(time.format('2026-11-29T15:05:00',options),'16:05');
 assert.equal(time.format('2026-11-29T15:05:00Z',options),'16:05');
 assert.equal(time.format('2026-07-29T14:05:00Z',options),'16:05');
 assert.equal(time.format('2026-11-29T16:05:00+01:00',options),'16:05');
 assert.equal(time.format('2026-03-29T00:59:00Z',options),'01:59');
 assert.equal(time.format('2026-03-29T01:00:00Z',options),'03:00');
 assert.equal(time.format('2026-10-25T00:59:00Z',options),'02:59');
 assert.equal(time.format('2026-10-25T01:00:00Z',options),'02:00');
 assert.equal(time.format('bad',options),'—');
 assert.equal(time.parse('2026-11-29T15:05:00.123456').getTime(),Date.parse('2026-11-29T15:05:00.123Z'));
});
