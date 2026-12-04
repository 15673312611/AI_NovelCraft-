DO NOT send optional commentary

# 前端修改约束

- 保留各页面现有的视觉风格。首页、小说列表、大纲规划、写作工作台可以有不同的配色、密度、圆角和布局，不以全站统一为重构目标。
- 结构重构以当前渲染结果为基准。移动代码时保留标签层级、className、内联样式、文案、图标、Portal 挂载位置、响应式行为和组件状态生命周期。
- 保持现有 CSS 导入位置和相对顺序。不要顺手合并全局 CSS、删除 !important、修改同名变量或将页面 CSS 改成按路由加载；这些操作可能改变其他页面的实际样式。
- 页面专属组件放在对应功能目录，不因名称相似就合并不同页面的 UI。共享逻辑可以提取 hook 或工具函数，页面的展示和交互规则仍由页面决定。
- 写作页文本处理、流式消息解析、偏好存储分别复用 src/utils/novelTextFormat.ts、writingStreamChunks.ts、writingStudioStorage.ts，不复制回页面。
- Ant Design 当前基础配置在 src/theme/antdTheme.ts；它不是所有页面的唯一视觉来源，不要直接与 CSS 变量合并或强制各页面采用它的数值。
- 当前结构和样式来源见 FRONTEND_ARCHITECTURE.md。DESIGN_SYSTEM.md 是历史设计提案，不能根据其中的示例值覆盖当前外观。
- 修改后执行 npm run typecheck、npm run build。涉及文本/偏好/下拉定位逻辑时运行 npm run check:writing；涉及撤销重做、章节同步或自动保存时运行 npm run check:writing-state。涉及外观的修改需检查相关页面、主要状态和不同窗口尺寸；没有浏览器验证时明确说明。
