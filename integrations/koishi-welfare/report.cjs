const fs = require('node:fs');
const path = require('node:path');
const puppeteer = require('puppeteer-core');
const esc = value => String(value ?? '').replace(/[&<>"']/g, ch => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[ch]));
let font;
function validatePoints(snapshot) {
  if (!snapshot || !Number.isSafeInteger(snapshot.points) || snapshot.points < 0 || typeof snapshot.checked_in !== 'boolean') {
    throw new Error('INVALID_WELFARE_SNAPSHOT');
  }
}

function pointsText(snapshot) {
  validatePoints(snapshot);
  const state = snapshot.checked_in ? '今日已签到，明天再来' : '今天还没签到，发送「签到」获得 1 积分';
  return `我的积分 ${snapshot.points}\n${state}\n每天北京时间 0 点重置，网站和群聊共用一次签到。\n兑换与记录  ai.ptcrys.net/welfare`;
}

function buildHtml(snapshot) {
  validatePoints(snapshot);
  font ||= fs.readFileSync(path.join(__dirname, 'assets/Saira.ttf')).toString('base64');
  const date = new Intl.DateTimeFormat('zh-CN', {
    timeZone:'Asia/Shanghai', month:'2-digit', day:'2-digit', hour:'2-digit', minute:'2-digit', hourCycle:'h23'
  }).format(new Date(snapshot.generated_at));
  return `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8">
  <meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; font-src data:">
  <style>
  @font-face{font-family:Saira;src:url(data:font/ttf;base64,${font}) format('truetype');font-weight:100 900}
  *{box-sizing:border-box}
  body{margin:0;width:960px;font:26px/1.5 Saira,'Noto Sans CJK SC','Microsoft YaHei',sans-serif;background:#f4f4f2;color:#161616}
  #report{width:960px;border-top:7px solid #fffa00}
  header,footer,.link{display:flex;align-items:center;justify-content:space-between;gap:20px}
  header{padding:24px 40px 0;color:#ededed;font-size:24px}
  .summary{position:relative;isolation:isolate;background:#161616;color:#fff}
  .summary svg{position:absolute;right:0;bottom:0;z-index:-1;width:530px}
  h1{font-size:32px;margin:0;color:#fff}
  .points{padding:20px 40px 34px}
  strong{display:block;font-size:${snapshot.points > 9999999 ? 42 : snapshot.points > 9999 ? 70 : 112}px;line-height:1.15}
  small{font-size:28px;color:#ededed;font-weight:500;margin-left:15px}
  .checkin{display:inline-block;margin-top:16px;font-size:27px;font-weight:600;color:#161616;padding:8px 22px;background:${snapshot.checked_in ? '#e4e4e0' : '#fffa00'};clip-path:polygon(0 0,100% 0,100% 76%,calc(100% - 12px) 100%,0 100%)}
  .body{padding:26px 40px}
  p{margin:0 0 18px;font-weight:600;font-size:30px}
  .link{background:#e4e4e0;padding:14px 20px;font-size:25px}
  .link b{font-size:31px;color:#161616}
  footer{font-size:22px;color:#5c5c5c;padding:19px 0 0;overflow-wrap:anywhere}
  </style></head><body><main id="report">
  <div class="summary">
    <svg viewBox="0 0 530 268" aria-hidden="true">
      <defs><linearGradient id="sky" x2="0" y2="1"><stop stop-color="#161616"/><stop offset=".64" stop-color="#d9d9d6"/></linearGradient>
      <linearGradient id="fog"><stop stop-color="#161616"/><stop offset=".6" stop-color="#161616" stop-opacity="0"/></linearGradient></defs>
      <path fill="url(#sky)" d="M0 0h530v268H0z"/>
      <circle cx="302" cy="98" r="53" fill="#fffa00"/>
      <circle cx="302" cy="98" r="63" fill="none" stroke="#eee" stroke-dasharray="100 6 15 6" opacity=".7"/>
      <path fill="#f4f4f2" d="M161 94l118-4 62 4-97 3zm130-23 114-4-38 5z"/>
      <path fill="#707070" d="M0 76l83-26 32 46 32-17 31 45 31-8 40 52 54-21 43 14 65-91 28 14 37-52 54 40v196H0z"/>
      <path fill="#999" d="M442 80l34-48-5 21-13 7-7 30-12 9-28 50 7-39zm-38 9 7-19-4 34-15 8-8 16z"/>
      <path fill="#eee" opacity=".65" d="M401 108l54-4 21 2 34 1-69 3zm-199 20 28-3 61 3-57 2z"/>
      <path fill="#333" d="M206 74q8-2 15 3 6-7 14-6-9 2-13 11zm23-12 9 2 5-5-4 9zm-32 27 8 2 6-5-5 9z"/>
      <path fill="#cccccc" d="M156 182h374v86H156z"/>
      <path fill="#444444" d="M161 174h369v14H161zm58 14h32l-9 16v64h-16v-64zm83 0h32l-9 16v64h-16v-64zm83 0h32l-9 16v64h-16v-64z"/>
      <path stroke="#f8f8f8" stroke-width="3" d="M257 188v25m8-25v36m19-36v26m10-26v40m46-40v50m20-50v34m7-34v49m15-49v30"/>
      <path stroke="#eee" stroke-width="4" stroke-dasharray="2 7" d="M198 181h275"/>
      <path stroke="#242424" stroke-width="2" d="M202 166h252"/>
      <path stroke="#242424" stroke-width="9" stroke-dasharray="2 6" d="M202 170h252"/>
      <path fill="#ededed" d="M332 174v-21h26v-44h46v44h32v21z"/>
      <path stroke="#222222" stroke-width="5" d="M339 163h92m-68-22h38m-35-19h30m-16-19V57"/>
      <path fill="#222222" d="M316 145q40 1 65-16 23 17 65 16l-11 10H326zm20-40q26 0 45-17 18 17 44 17l-10 9h-69z"/>
      <path stroke="#212121" stroke-width="3" d="M358 112v22m45-22v22m-41-4h39m-66 24v21m97-21v21"/>
      <path stroke="#292929" stroke-dasharray="4 4" stroke-width="17" d="M365 124h31m-55 40h84"/>
      <path stroke="#fffa00" stroke-width="2" d="M343 109h75m-94 41h42m30 0h43"/>
      <path fill="#202020" d="M346 99l12 2 24-9 22 9 13-2-10 7h-53zm16 56h37v20h-37z"/>
      <path stroke="#fffa00" stroke-width="9" stroke-dasharray="4 4" d="M367 165h28"/>
      <path fill="#161616" d="M469 186l8-54-21-17 21 9 11-26 4-2-12 43 22-18-24 29v27zm-32-70 13-10 10 1 5-5 19 11-19-1-12 5zm31-18 15-12 13 2 9-5 20 13-22-2-23 8zm10 23 17-11 10 1 9-4 15 12-18-2-12 5z"/>
      <path fill="#fffa00" d="M382 62h29l-9 5 8 5h-28z"/>
      <path fill="#161616" d="M0 90l116 20 45 66 48 10 22 32 73 34 72-4 56-36 52-66 46-21v143H0z"/>
      <path fill="url(#fog)" d="M0 0h530v268H0z"/>
    </svg>
    <header><h1>福利中心</h1><span>小橘子  /  ${date} 更新</span></header>
    <div class="points">我的积分<strong>${snapshot.points}<small>积分</small></strong>
      <div class="checkin">${snapshot.checked_in ? '今日已签到' : '今日待签到'}</div>
    </div>
  </div>
  <div class="body"><p>${snapshot.checked_in ? '明天再来签到，继续积攒积分。' : '在群内提及小橘子，发送「签到」领取 1 积分。'}</p>
  <div class="link"><span>兑换商品 · 领取共享码奖励 · 查记录</span><b>ai.ptcrys.net/welfare</b></div>
  <footer><span>认证群 ${esc(snapshot.group_number)}</span><span>网站和群聊共用签到 · 北京时间每日 0 点重置</span></footer>
  </div></main></body></html>`;
}
class WelfareRenderer {
  constructor() { this.browser = null; this.queue = Promise.resolve(); this.disposed = false; this.pending = 0; }
  render(snapshot) {
    if(this.disposed) return Promise.reject(new Error('DISPOSED'));
    if (this.pending >= 4) return Promise.reject(new Error('RENDER_QUEUE_FULL'));
    this.pending++;
    const job = this.queue.then(() => this._render(snapshot)).finally(() => { this.pending--; });
    this.queue = job.catch(() => {});
    return job;
  }
  async _render(snapshot) {
    if (!this.browser?.connected) this.browser = await puppeteer.launch({executablePath:'/usr/bin/chromium',headless:true,timeout:15000,args:['--no-sandbox','--disable-setuid-sandbox','--disable-dev-shm-usage','--disable-background-networking','--no-first-run']});
    const page=await this.browser.newPage();
    try{
      await page.setViewport({width:960,height:800});await page.setJavaScriptEnabled(false);await page.setRequestInterception(true);
      page.on('request',r=>r.url().startsWith('data:')?r.continue():r.abort());
      await page.setContent(buildHtml(snapshot),{waitUntil:'load',timeout:12000});await page.evaluate(()=>document.fonts.ready);
      const height=await page.$eval('#report',el=>el.scrollHeight);if(height>12000)throw new Error('REPORT_TOO_LARGE');
      const png=Buffer.from(await(await page.$('#report')).screenshot({type:'png'}));if(png.length>4*1024*1024)throw new Error('REPORT_TOO_LARGE');return png;
    }finally{await page.close()}
  }
  async close(){this.disposed=true;await this.queue;await this.browser?.close()}
}
module.exports={buildHtml,pointsText,WelfareRenderer};
