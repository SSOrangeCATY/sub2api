const http = require('node:http');
const { h } = require('koishi');
const { WelfareRenderer, pointsText } = require('./report.cjs');

function eventFor(session, action, argument = '') {
  if (session?.platform !== 'qq' || session.isDirect || !session.userId || !session.messageId || !session.channelId) {
    throw new Error('请在认证 QQ 群内使用福利命令。');
  }
  const code = String(argument).trim();
  if (code.length > 64) throw new Error('命令参数过长。');
  if (!['points', 'checkin', 'verify', 'bind-group'].includes(action)) throw new Error('兑换和领取请前往网站福利中心。');
  if (['verify', 'bind-group'].includes(action) && !/^[A-Fa-f0-9]{32}$/.test(code)) {
    throw new Error(action === 'verify'
      ? '请在 ai.ptcrys.net/welfare 生成认证码，复制完整的「认证 认证码」命令后在本群发送。'
      : '请从网站后台复制完整的「福利连接 连接码」命令，并在指定群内发送。');
  }
  return {
    action, group_id: session.guildId || session.channelId,
    actor_id: session.userId, message_id: session.messageId,
    code,
  };
}

function bridge(event, socketPath = '/koishi/welfare-center/bridge.sock') {
  return new Promise((resolve, reject) => {
    const body = Buffer.from(JSON.stringify(event));
    const request = http.request({ socketPath, path: '/event', method: 'POST', timeout: 20000,
      headers: { 'Content-Type': 'application/json', 'Content-Length': body.length } }, response => {
      const chunks = []; let size = 0;
      response.on('data', chunk => {
        size += chunk.length;
        if (size > 512 * 1024) { response.destroy(new Error('RESPONSE_TOO_LARGE')); return; }
        chunks.push(chunk);
      });
      response.on('error', reject);
      response.on('end', () => {
        try {
          const data = JSON.parse(Buffer.concat(chunks).toString());
          if (response.statusCode !== 200 || data.code !== 0) {
            resolve({ message: /^WELFARE_/.test(data.reason || '') ? String(data.message) : '福利服务暂不可用，请稍后重试。' });
          } else resolve(data.data);
        } catch { reject(new Error('INVALID_RESPONSE')); }
      });
    });
    request.on('error', reject);
    request.on('timeout', () => request.destroy(new Error('BRIDGE_TIMEOUT')));
    request.end(body);
  });
}

async function pointsReply(snapshot, renderer, logger) {
  const fallback = pointsText(snapshot);
  try {
    return h.image(await renderer.render(snapshot), 'image/png');
  } catch {
    logger.warn('Points image unavailable, returning text');
    return fallback;
  }
}

const help = [
  '小橘子 · 福利中心',
  '首次使用请在 ai.ptcrys.net/welfare 生成认证码，回到指定群直接发送复制的命令。请勿转发认证码。',
  '状态  查看渠道健康和响应速度',
  '签到  每天 +1 积分，网站和群聊共用一次机会',
  '积分  查看剩余积分和今日签到状态',
  '每天北京时间 0 点重置。商品兑换、共享码领取和记录查询请前往网站。'
].join('\n');

exports.pointsReply = pointsReply;
exports.name = 'welfare-center';
exports.eventFor = eventFor;
exports.bridge = bridge;
exports.apply = ctx => {
  const renderer = new WelfareRenderer();
  const logger = ctx.logger('welfare-center');
  ctx.command('福利帮助', '查看认证、签到和积分使用说明').action(({ session }) => {
    try { eventFor(session, 'points'); }
    catch (error) { return error.message; }
    return help;
  });
  const commands = [
    ['签到', 'checkin', '每日签到获得 1 积分'],
    ['积分', 'points', '查看个人积分与签到状态'],
    ['认证 <code:string>', 'verify', '使用网站生成的认证码绑定账号'],
    ['福利连接 <code:string>', 'bind-group', '管理员连接认证群'],
  ];
  for (const [name, action, description] of commands) {
    ctx.command(name, description).action(async ({ session }, argument) => {
      let event;
      try { event = eventFor(session, action, argument); }
      catch (error) { return error.message; }
      try {
        const result = await bridge(event);
        if (result.points) return await pointsReply(result.points, renderer, logger);
        return result.message || '福利服务暂不可用，请稍后重试。';
      } catch {
        logger.warn('Welfare request unavailable');
        if (action === 'checkin') return '暂时无法确认签到结果，请稍后发送「积分」查看今日状态。';
        if (action === 'points') return '积分查询暂不可用，请稍后再试。';
        return '暂时无法确认认证结果，请先刷新网站查看状态，避免重复发送认证码。';
      }
    });
  }
  ctx.on('dispose', () => renderer.close());
};
