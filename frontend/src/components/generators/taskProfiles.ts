export interface TaskField {
  key: string;
  label: string;
  placeholder?: string;
  required?: boolean;
  multiline?: boolean;
  options?: string[];
  initial?: string;
}

export interface TaskProfile {
  lead: string;
  action: string;
  fields: TaskField[];
  refinements: string[];
}

const genre: TaskField = { key: 'genre', label: '作品题材', options: ['玄幻', '仙侠', '都市', '科幻', '悬疑', '规则怪谈', '古代言情', '现代言情', '历史', '游戏'], placeholder: '选择或输入，例如：赛博修仙' };
const platform: TaskField = { key: 'platform', label: '目标平台', options: ['番茄', '起点', '七猫', '晋江', '不限'], initial: '不限' };
const idea: TaskField = { key: 'idea', label: '故事构思与核心卖点', required: true, multiline: true, placeholder: '主角是谁，遇到了什么困境，有什么独特能力？写几句话就能开始。' };
const reference: TaskField = { key: 'reference', label: '对标作品 / 参考内容', required: true, multiline: true, placeholder: '粘贴参考作品的书名、简介或核心设定。提供实际内容，拆解会更准确。' };
const extra: TaskField = { key: 'extra', label: '补充要求', multiline: true, placeholder: '想保留的设定、需要避开的套路、语言风格……（选填）' };
const basic = (lead: string, fields: TaskField[], refinements: string[], action = '开始生成'): TaskProfile => ({ lead, fields: [...fields, extra], refinements, action });

export function getTaskProfile(name = ''): TaskProfile {
  if (name.includes('对标简介')) return basic('先拆解参考作品的吸引力，再为你的故事写出不同方向的简介。', [reference, idea, genre, platform], ['强化前三句', '给我强悬念版', '更突出人设反差', '控制在150字'], '拆解并重构');
  if (name.includes('对标书名')) return basic('借鉴标题结构，保留你自己的卖点，找出值得测试的书名。', [reference, idea, genre, platform], ['再给10个方向', '保留结构换卖点', '更适合番茄', '挑出最强3个'], '拆解并起名');
  if (name.includes('对标脑洞')) return basic('从参考作品中拆出读者期待，演化出有差异的新故事。', [reference, { ...idea, required: false, label: '你的创作方向', placeholder: '想写的题材、想融合的元素或不想重复的套路（选填）' }, genre], ['差异再大一点', '展开第一个脑洞', '设计黄金前三章', '检查长篇潜力'], '拆解并演化');
  if (name.includes('书名测试')) return basic('评估现有书名，也可以从故事构思出发生成候选，再比较吸引力。', [idea, { key: 'titles', label: '候选书名', multiline: true, placeholder: '每行一个；留空则先生成候选' }, genre, platform], ['给前三名改进版', '比较封面呈现', '增强题材辨识度', '设计A/B测试'], '开始评估');
  if (name.includes('起名')) return basic('人物、势力、地名或功法，按同一个世界的语言风格来命名。', [{ key: 'kind', label: '命名对象', options: ['主角', '配角', '反派', '宗门势力', '地名', '功法', '兵器法宝', '混合命名'], initial: '主角', required: true }, { ...idea, label: '命名背景与气质', placeholder: '例如：古风修仙，清冷坚韧的剑修少女，名字好读、不用生僻字。' }, genre, { key: 'count', label: '候选数量', options: ['5个', '10个', '20个'], initial: '10个' }], ['更简洁好记', '换一组不同气质', '解释名字寓意', '统一命名风格']);
  if (name.includes('世界观')) return basic('把核心创意变成有边界、有冲突、能支撑长篇的世界规则。', [idea, genre, { key: 'focus', label: '优先展开', options: ['完整世界观', '力量体系', '阵营与地理', '历史与社会规则'], initial: '完整世界观' }], ['细化力量体系', '补充阵营冲突', '检查规则漏洞', '设计开篇场景']);
  if (name.includes('词条') || name.includes('设定生成器')) return basic('让技能、道具和系统规则既有爽点，也有明确的限制与代价。', [{ key: 'kind', label: '设定类型', options: ['系统面板', '技能天赋', '功法', '装备道具', '天材地宝', '怪物', '任务', '规则条款'], initial: '技能天赋' }, { ...idea, label: '已有世界规则 / 想要的效果' }, { key: 'count', label: '生成数量', options: ['3条', '8条', '12条'], initial: '8条' }, genre], ['加上限制与代价', '给出升级路径', '补充实战例子', '检查数值平衡']);
  if (name.includes('细纲')) return basic('从卷大纲到每章的具体事件，把冲突、情绪和章末钩子接起来。', [{ ...idea, label: '卷大纲 / 已有剧情', placeholder: '粘贴卷大纲，说明上一章停在哪、这一段要推进到哪。' }, { key: 'range', label: '章节范围', required: true, placeholder: '例如：第21—25章，共5章' }, genre, { key: 'pace', label: '节奏取向', options: ['冲突爽点优先', '人物情绪优先', '悬念推进优先', '均衡'], initial: '均衡' }], ['细化场景节拍', '强化章末钩子', '调整爽点分布', '检查章节承接']);
  if (name.includes('书名')) return basic('从主角处境和故事卖点出发，给你一组有理由、有区别的候选。', [idea, genre, platform, { key: 'count', label: '候选数量', options: ['5个', '10个', '15个'], initial: '10个' }], ['再来5个不同风格', '更简短有力', '突出主角反差', '选出最有点击欲的3个']);
  if (name.includes('简介')) return basic('让读者一眼明白主角、异常点和故事承诺，最后留一个钩子。', [idea, genre, platform, { key: 'length', label: '简介长度', options: ['100字以内', '150字左右', '200字左右'], initial: '150字左右' }], ['强化第一句', '更突出主角反差', '少讲设定多留悬念', '换一个简介版本']);
  if (name.includes('金手指')) return basic('设计能推动剧情的核心能力，连同成长路线、限制和反制一起生成。', [idea, genre, { key: 'mechanism', label: '能力方向', options: ['系统流', '异能觉醒', '特殊重宝', '信息差优势', '重生先知', '反向金手指', '综合推演'], initial: '综合推演' }], ['增加合理代价', '设计成长阶段', '给出实战案例', '增加反套路玩法']);
  if (name.includes('大纲')) return basic('先确定主线目标，再拆成有递进、有高潮、能落地的剧情结构。', [idea, genre, { key: 'scale', label: '作品规模', placeholder: '例如：100万字、5卷，或20章短篇' }, { key: 'ending', label: '结局方向', placeholder: '想要怎样的终局？未定也可以' }], ['展开第一卷', '强化反派动机', '增加关键反转', '检查主线逻辑']);
  if (name.includes('开篇')) return basic('用具体处境和冲突打开故事，让读者在前三章形成期待。', [idea, genre, { key: 'opening', label: '开局场景', placeholder: '例如：退婚当天、诡异列车醒来……' }, { key: 'length', label: '输出范围', options: ['第一章', '黄金前三章设计', '前三章正文'], initial: '第一章' }], ['更快进入冲突', '强化开篇反差', '换一种开场方式', '增强追读钩子']);
  if (name.includes('角色')) return basic('从人物想得到什么、害怕失去什么，建立能推动故事的角色。', [{ ...idea, label: '角色定位与故事背景' }, genre, { key: 'role', label: '角色功能', options: ['主角', '反派', '配角', '感情线角色', '群像'], initial: '主角' }], ['强化动机与弱点', '补充人物关系', '设计出场场景', '增加成长弧线']);
  if (name.includes('正文')) return basic('提供剧情目标和已有上下文，生成后可以继续调整文风和情节。', [{ ...idea, label: '本章要发生的事', placeholder: '粘贴细纲，或者描述场景、人物行动和本章结尾。' }, { key: 'context', label: '前文 / 角色与设定', multiline: true, placeholder: '粘贴需要承接的前文（选填）' }, { key: 'length', label: '目标篇幅', options: ['1000字左右', '2000字左右', '3000字左右'], initial: '2000字左右' }, genre], ['增强动作与画面', '减少说明性叙述', '调整对话语气', '强化结尾悬念']);
  return basic('写下一个困境、一个灵感或一段需要打磨的内容，我们一起往下推进。', [{ ...idea, label: '这次想解决什么？', placeholder: '例如：主角打败新手村敌人后，怎样引出更大的世界？' }, genre], ['给我3个不同方案', '展开最有潜力的方向', '减少套路感', '给出可直接使用的版本']);
}

export function buildTaskPrompt(name: string, values: Record<string, string>): string {
  const profile = getTaskProfile(name);
  return `【${name || '网文创作工坊'}】创作推演需求：\n\n` + profile.fields
    .filter(field => values[field.key]?.trim())
    .map(field => `【${field.label}】\n${values[field.key].trim()}`).join('\n\n')
    + '\n\n请严格基于以上设定与要求，展开深度网文推演创作，直接呈现高水准产出结果。';
}
