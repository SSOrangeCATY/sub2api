const {test}=require('node:test');
const assert=require('node:assert/strict');
const {eventFor, apply, pointsReply}=require('./index.cjs');
const {buildHtml,WelfareRenderer}=require('./report.cjs');
const session={platform:'qq',isDirect:false,userId:'actor',channelId:'channel',guildId:'group',messageId:'incoming-message'};
test('uses platform event identity and rejects private messages and unsupported bot actions',()=>{
 assert.deepEqual(eventFor(session,'points'),{action:'points',group_id:'group',actor_id:'actor',message_id:'incoming-message',code:''});
 for(const action of ['overview','records','exchange','claim'])assert.throws(()=>eventFor(session,action,'12'));
 for(const other of [{...session,platform:'discord'},{...session,isDirect:true},{...session,messageId:''}])assert.throws(()=>eventFor(other,'checkin'));
 for(const id of ['-1','1.1','0','1;DROP'])assert.throws(()=>eventFor(session,'exchange',id));
});
test('points image excludes products and receipts, validates points, and contains no external assets',()=>{
 const snapshot={points:2,checked_in:false,products:[{id:1,title:'<script>alert(1)</script>',points_cost:1,balance_value:1,stock:2}],orders:[{id:'receipt',title:'<receipt>&"\'',balance_value:1}],generated_at:'2026-11-03T06:00:00Z',group_number:'487375322'};
 const html=buildHtml(snapshot);assert.ok(!html.includes('alert(1)'));assert.ok(!html.includes('receipt'));assert.ok(!html.includes('福利兑换'));assert.ok(!html.includes('福利领取'));assert.ok(html.includes('ai.ptcrys.net/welfare'));assert.ok(!html.includes('<script>'));assert.ok(html.includes("default-src 'none'"));assert.ok(!/https?:\/\//.test(html));
 assert.throws(()=>buildHtml({...snapshot,points:-1}));assert.throws(()=>buildHtml({...snapshot,points:1.1}));
});
test('personalized rendering never reuses another user result and recovers after failure',async()=>{
 const renderer=new WelfareRenderer();const calls=[];
 renderer._render=async snapshot=>{calls.push(snapshot.points);await new Promise(r=>setTimeout(r,5));if(snapshot.points===3)throw new Error('fixture failure');return Buffer.from(String(snapshot.points));};
 const results=await Promise.all([renderer.render({points:1}),renderer.render({points:2})]);assert.deepEqual(results.map(x=>x.toString()),['1','2']);
 await assert.rejects(renderer.render({points:3}));assert.equal((await renderer.render({points:4})).toString(),'4');assert.deepEqual(calls,[1,2,3,4]);await renderer.close();await assert.rejects(renderer.render({points:5}));
});

test('only accepts a full verification or group code without echoing invalid input', () => {
  const code = '0123456789abcdef'.repeat(2);
  for (const action of ['verify', 'bind-group']) {
    assert.equal(eventFor(session, action, ' ' + code + ' ').code, code);
    for (const value of ['', 'private-value', code + 'a', code.slice(1), 'z'.repeat(32)]) {
      assert.throws(() => eventFor(session, action, value), err => !value || !err.message.includes(value));
    }
  }
});

test('help is available in QQ groups without contacting the bridge', async () => {
  const handlers = new Map();
  let dispose;
  apply({
    logger: () => ({}),
    command: name => ({ action: handler => handlers.set(name, handler) }),
    on: (event, handler) => { if (event === 'dispose') dispose = handler; }
  });
  const help = handlers.get('福利帮助');
  assert.match(help({session}), /签到.*积分/);
  assert.match(help({session: {...session, isDirect:true}}), /请在认证 QQ 群内/);
  assert.match(help({session: {...session, platform:'discord'}}), /请在认证 QQ 群内/);
  await dispose();
});

test('text fallback keeps the same points and daily status without exposing private fields', async () => {
  for (const checked_in of [true, false]) {
    const snapshot = {points:0, checked_in, products:['secret'], orders:['receipt']};
    const logs = [];
    let calls = 0;
    const reply = await pointsReply(snapshot, {
      render: async () => { calls++; throw new Error('secret'); }
    }, {warn: msg => logs.push(msg)});
    assert.equal(calls, 1);
    assert.match(reply, /我的积分 0/);
    assert.match(reply, checked_in ? /今日已签到/ : /发送「签到」/);
    assert.doesNotMatch(reply + logs.join(''), /secret|receipt/);
  }
});

test('renderer rejects excess work and accepts the next request when capacity returns', async () => {
  const renderer = new WelfareRenderer();
  renderer._render = async snapshot => snapshot.points;
  const jobs = [1,2,3,4].map(points => renderer.render({points}));
  await assert.rejects(renderer.render({points:5}), /RENDER_QUEUE_FULL/);
  assert.deepEqual(await Promise.all(jobs), [1,2,3,4]);
  assert.equal(await renderer.render({points:6}), 6);
  await renderer.close();
});
