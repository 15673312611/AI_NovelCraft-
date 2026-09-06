# Rules / Skills / Modules / Policies 治理设计

本文件用于约束系统长期演进，避免后面 skills 和模块越堆越乱。

## 1. 四层分工

### 1.1 Rules

Rules 是常驻规则，负责定义长期约束。

例如：

- 当前作品不能出现第一人称
- 平台要求节奏更快
- 角色名字不能改
- 世界观禁忌不能破

### 1.2 Skills

Skills 是可按需加载的场景工作流。

例如：

- 黄金三章
- 反派压迫感
- 感情线升温
- 七猫节奏强化

### 1.3 Modules

Modules 是封装接口、提示词和处理链路的执行单元。

例如：

- 章节续写
- 选段重写
- 审稿
- 错字修复

### 1.4 Policies

Policies 是系统控制规则，决定：

- 什么能自动继续
- 什么必须停在检查点
- 哪些 skill 可以配哪些 module

## 2. 为什么必须分层

如果不分层，系统会出现三种常见混乱：

1. 把长期规则写进每个 skill
2. 把 skill 当成 module 别名
3. 把系统行为约束塞进主 Agent prompt

最终结果就是：

- 难维护
- 难调优
- 难解释

## 3. 推荐目录 / 注册结构

建议逻辑上至少有四套 registry：

- `RuleRegistry`
- `SkillRegistry`
- `ModuleRegistry`
- `PolicyRegistry`

不一定一开始就写成四个独立类，但概念上必须独立。

## 4. Rules 分层建议

### 4.1 User Rules

用户个人偏好：

- 更偏爽文
- 不要太多意识流
- 更克制的感情戏

### 4.2 Novel Rules

作品级规则：

- 叙事视角
- 题材定位
- 主角行为边界
- 世界观底线

### 4.3 Platform Rules

平台级规则：

- 节奏
- 爽点
- 标题感
- 章节长度偏好

### 4.4 Task Rules

本次任务临时规则：

- 只给建议不替换
- 这次优先保留原文
- 只优化选中段落

## 5. Skill 设计原则

skill 不应该重复定义作品事实，它只负责“怎么做”。

例如：

- `感情线拉扯`
  负责推进方式
- 但不负责定义男女主是谁

人物和设定属于上下文，不属于 skill 本体。

## 6. Module 设计原则

module 应尽量稳定，不带太多作品绑定知识。

例如：

- `chapter_rewrite` 是通用模块
- 具体风格由：
  - rules
  - skills
  - context

共同决定

## 7. Policy 设计原则

policy 不关心“写得好不好”，而关心“这个系统行为是否允许”。

例如：

- 整章替换必须确认
- 低风险错字修复可自动应用
- `workspace_manage` 任务最多自动创建 5 个文档
- `golden_three` skill 不能用于 `proofread_only`

## 8. 冲突处理

### 8.1 Rules 冲突

优先级建议：

`Task Rules > Novel Rules > Platform Rules > User Rules`

原因：

- 当前任务的明确要求优先
- 作品事实高于个人偏好
- 平台策略高于风格习惯

### 8.2 Skill 冲突

例如：

- `极致快节奏`
- `细腻情绪铺垫`

这类 skill 可能冲突。

建议：

- 在 skill 元数据中声明 `conflictsWith`
- 冲突时：
  - 主控 Agent 只选一个
  - 或进入轻量确认

### 8.3 Module 与 Policy 冲突

如果 module 想自动覆盖正文，但 policy 禁止：

- 以 policy 为准
- module 降级为生成候选稿

## 9. 版本策略

skills 和 modules 长期一定会演进。

建议元数据带版本：

- `skillVersion`
- `moduleVersion`
- `policyVersion`

原因：

- 方便回溯
- 方便灰度
- 方便比较不同版本效果

## 10. 评估与淘汰

每个 skill 不应永久存在。

建议记录：

- 命中次数
- 被用户手动选择次数
- 自动调用成功率
- 最终被应用比例
- 用户接管率

长期低价值 skill 应考虑：

- 合并
- 下线
- 重写

## 11. 第一版建议的 skill 组

### 11.1 剧情推进组

- 黄金三章
- 爽点加压
- 悬念升级
- 反派压迫感

### 11.2 情感关系组

- 感情线拉扯
- 暧昧升温
- 矛盾激化

### 11.3 平台风格组

- 七猫节奏强化
- 男频推进强化
- 女频情绪强化

### 11.4 质量保障组

- 章纲对齐检查
- 角色一致性审查
- 机械感消解
- 错字语病修复

## 12. 第一版建议的 policies

- 整章替换必须 checkpoint
- 跨章生成必须 checkpoint
- 只读分析任务禁止正文写入
- 审稿子代理禁止目录写入
- 低风险修复可自动应用
- 自动链路最大步数 8

## 13. 结论

后续系统稳不稳，很大程度不取决于模型，而取决于这四层是否清楚：

- Rules 定长期约束
- Skills 定场景策略
- Modules 定执行能力
- Policies 定系统边界

这四层一旦混在一起，系统会很快不可维护。
