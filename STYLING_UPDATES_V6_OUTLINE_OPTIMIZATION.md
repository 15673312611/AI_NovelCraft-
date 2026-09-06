# 卷规划页面美化更新 V6 - 大纲弹窗优化

## 更新日期
2026-08-02 (第六次更新)

## 本次修改内容

### ✅ 大纲弹窗布局全面优化

#### 问题分析
- 左右padding太大（26px），浪费空间
- 内容最大宽度限制为720px，在1100px宽的弹窗里显得很小
- 字体偏小（13px），阅读不够舒适
- 标题字体也偏小
- 整体感觉内容被压缩在中间

#### 优化方案

**1. 增大弹窗宽度**
```tsx
// 旧的: width={1100}
// 新的: width={1200}
```

**2. 减少左右padding，增加上下间距**
```css
/* 旧的 */
.foundation-modal-panel-body {
  padding: 18px 26px 28px;
}

/* 新的 - 单列布局专用 */
.foundation-modal-grid--single .foundation-modal-panel-body {
  padding: 24px 32px 32px;  /* 左右32px，上24px，下32px */
}
```

**3. 移除内容最大宽度限制**
```css
/* 旧的 */
.foundation-rich-markdown {
  max-width: 720px;  /* 限制最大宽度 */
  font-size: 13px;
}

/* 新的 - 单列布局专用 */
.foundation-modal-grid--single .foundation-rich-markdown {
  max-width: 100%;   /* 不限制宽度，充分利用空间 */
  font-size: 15px;   /* 放大字体 */
  line-height: 1.85; /* 增加行高 */
}
```

**4. 放大所有标题**
```css
/* H1标题 */
.foundation-modal-grid--single .foundation-rich-markdown h1 {
  font-size: 24px;  /* 旧: 21px */
  margin: 0 0 20px;
  padding-bottom: 12px;
}

/* H2标题 */
.foundation-modal-grid--single .foundation-rich-markdown h2 {
  font-size: 19px;  /* 旧: 16px */
  margin: 28px 0 14px;
}

/* H3标题 */
.foundation-modal-grid--single .foundation-rich-markdown h3 {
  font-size: 16px;  /* 旧: 14px */
  margin: 20px 0 10px;
}
```

**5. 增加段落间距**
```css
.foundation-modal-grid--single .foundation-rich-markdown p,
.foundation-modal-grid--single .foundation-rich-markdown ul,
.foundation-modal-grid--single .foundation-rich-markdown ol {
  margin: 0 0 14px;  /* 旧: 12px */
}
```

**6. 优化Header区域**
```css
.foundation-modal-grid--single .foundation-modal-panel-head {
  padding: 16px 32px;  /* 与body保持一致的左右padding */
  min-height: 56px;
}
```

```tsx
// 说明文字放大
<p style={{ 
  margin: 0, 
  fontSize: '14px',      // 旧: 13px
  color: '#64748b', 
  lineHeight: '1.6' 
}}>
  主线、人物、世界规则、卷级推进与伏笔安排
</p>
```

**7. 优化编辑模式**
```css
.foundation-modal-grid--single .ant-input-textarea textarea {
  font-size: 15px !important;
  line-height: 1.85 !important;
  padding: 16px 20px !important;
}
```

**8. 优化空状态**
```css
.foundation-modal-grid--single .foundation-modal-empty {
  font-size: 15px;
  padding: 60px 20px;
}
```

---

## 视觉对比

### 布局空间
| 旧设计 | 新设计 |
|--------|--------|
| ❌ 弹窗宽度: 1100px | ✅ 弹窗宽度: 1200px |
| ❌ 内容最大宽度: 720px | ✅ 内容最大宽度: 100% |
| ❌ 左右padding: 26px | ✅ 左右padding: 32px |
| ❌ 内容只占65% | ✅ 内容占90%+ |

### 字体大小
| 元素 | 旧设计 | 新设计 |
|------|--------|--------|
| 正文 | 13px | **15px** ⬆️ |
| H1 | 21px | **24px** ⬆️ |
| H2 | 16px | **19px** ⬆️ |
| H3 | 14px | **16px** ⬆️ |
| 说明 | 13px | **14px** ⬆️ |

### 间距
| 旧设计 | 新设计 |
|--------|--------|
| ❌ 段落间距: 12px | ✅ 段落间距: 14px |
| ❌ 上padding: 18px | ✅ 上padding: 24px |
| ❌ 下padding: 28px | ✅ 下padding: 32px |

---

## 设计理念

### 充分利用空间
- 弹窗更宽（1200px）
- 内容不限宽（100%）
- 左右padding适中（32px）
- 内容占据90%以上宽度

### 提升可读性
- 正文15px，舒适阅读
- 行高1.85，不拥挤
- 标题层级分明
- 段落间距合理

### 视觉平衡
- 上下padding增加
- 左右padding统一
- Header与Body协调
- 整体更宽敞

---

## 文件修改清单

1. `frontend/src/pages/WritingStudioPage.tsx`
   - 弹窗宽度: 1100 → 1200
   - 添加 `writing-foundation-modal--single` 类名
   - 说明文字字体: 13px → 14px

2. `frontend/src/pages/WritingStudioPage.css`
   - 添加 `.foundation-modal-grid--single` 所有相关样式
   - Header padding优化
   - Body padding优化
   - 内容宽度和字体优化
   - 标题字体放大
   - 编辑模式优化
   - 空状态优化

---

## 用户体验改进

✅ **视觉更宽敞**
- 弹窗更宽，内容不再受限
- 左右空白合理，不会太空
- 充分利用屏幕空间

✅ **阅读更舒适**
- 字体更大（15px）
- 行高更合适（1.85）
- 标题层级清晰
- 段落间距适中

✅ **编辑更友好**
- 编辑框字体同步放大
- Padding更舒适
- 与阅读模式一致

✅ **整体更专业**
- 布局更合理
- 间距更统一
- 视觉更平衡

---

## 技术细节

### CSS选择器策略
使用 `.foundation-modal-grid--single` 作为命名空间，避免影响双列布局：

```css
/* ❌ 不好 - 会影响所有弹窗 */
.foundation-rich-markdown {
  max-width: 100%;
}

/* ✅ 好 - 只影响单列布局 */
.foundation-modal-grid--single .foundation-rich-markdown {
  max-width: 100%;
}
```

### 响应式考虑
小屏幕下（<900px）自动切换为单列，这些样式会自动生效。

---

## 总结

这次优化让大纲弹窗：
1. ✅ 更宽敞（1200px宽，内容100%）
2. ✅ 更易读（15px字体，1.85行高）
3. ✅ 更清晰（标题放大，间距增加）
4. ✅ 更专业（布局平衡，视觉统一）

从"内容挤在中间"变成"充分利用空间"的现代布局！
