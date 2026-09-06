# Go后端人设提取功能实现指南

## 已完成 ✅

### 1. 章节识别优化（已完成）
- **文件**: `backend-go/internal/service/importer.go`
- **修改内容**:
  - 字符限制：80 → 120
  - 支持罗马数字章节（Chapter I, II, III）
  - 支持引子、间章、过渡章
  - 支持更灵活的分隔符（`|`）

### 2. SQL模板准备（已完成）
- **文件**: `backend/sql/import_enhancement_prompts.sql`
- 包含4个提示词模板（character_extraction等）

---

## 待实现功能：人设智能提取

### 实现方案

在 `backend-go/internal/service/importer.go` 的 `FinalizeImportedNovel` 方法中，添加人设提取逻辑。

### 核心代码框架

```go
// 在 ImportService 结构体中添加方法
func (s *ImportService) ExtractCharactersFromImport(ctx context.Context, novelID int64) error {
    // 1. 查询所有导入的章节
    var chapters []struct {
        ID      int64
        Title   string
        Content string
    }
    
    err := s.db.WithContext(ctx).
        Table("chapters").
        Select("id, title, content").
        Where("novel_id = ?", novelID).
        Order("chapter_number ASC").
        Limit(50). // 只分析前50章
        Scan(&chapters).Error
    
    if err != nil {
        return err
    }
    
    // 2. 从prompt_templates表获取提示词
    var promptTemplate struct {
        Content string
    }
    err = s.db.WithContext(ctx).
        Table("prompt_templates").
        Select("content").
        Where("type = ? AND category = ? AND is_active = ? AND is_default = ?", 
            "official", "character_extraction", true, true).
        First(&promptTemplate).Error
    
    if err != nil {
        return fmt.Errorf("未找到角色提取模板: %w", err)
    }
    
    // 3. 构建分析内容（分批处理）
    var contentBuilder strings.Builder
    for _, ch := range chapters {
        contentBuilder.WriteString(fmt.Sprintf("【%s】\n%s\n\n", ch.Title, ch.Content))
    }
    
    // 4. 调用AI提取
    prompt := strings.Replace(promptTemplate.Content, "{CHAPTER_CONTENT}", contentBuilder.String(), 1)
    
    aiResponse, err := s.ai.CallLLM(ctx, "", prompt, "") // 使用默认模型
    if err != nil {
        return fmt.Errorf("AI调用失败: %w", err)
    }
    
    // 5. 解析JSON响应
    var characters []map[string]interface{}
    
    // 提取JSON部分
    start := strings.Index(aiResponse, "[")
    end := strings.LastIndex(aiResponse, "]")
    if start >= 0 && end > start {
        jsonStr := aiResponse[start : end+1]
        if err := json.Unmarshal([]byte(jsonStr), &characters); err != nil {
            return fmt.Errorf("解析AI响应失败: %w", err)
        }
    }
    
    // 6. 保存到characters表
    for _, char := range characters {
        name, _ := char["name"].(string)
        if name == "" {
            continue
        }
        
        // 检查是否已存在
        var existing int64
        s.db.Table("characters").
            Where("novel_id = ? AND name = ?", novelID, name).
            Count(&existing)
        
        if existing > 0 {
            continue // 跳过已存在的角色
        }
        
        // 构建character记录
        character := map[string]interface{}{
            "novel_id":     novelID,
            "name":         name,
            "description":  char["identity"],
            "status":       "ACTIVE",
            "created_time": time.Now(),
            "updated_time": time.Now(),
        }
        
        // 处理性格（personality数组转字符串）
        if personality, ok := char["personality"].([]interface{}); ok {
            var traits []string
            for _, p := range personality {
                if s, ok := p.(string); ok {
                    traits = append(traits, s)
                }
            }
            character["personality"] = strings.Join(traits, "、")
        }
        
        // 处理首次出场章节
        if firstChapter, ok := char["firstAppearanceChapter"].(float64); ok {
            character["first_appearance_chapter"] = int(firstChapter)
        }
        
        // 处理重要性
        importance, _ := char["importance"].(string)
        switch importance {
        case "主角":
            character["character_type"] = "PROTAGONIST"
            character["is_protagonist"] = true
            character["importance_score"] = 100
        case "重要反派":
            character["character_type"] = "MAJOR"
            character["is_antagonist"] = true
            character["importance_score"] = 80
        default:
            character["character_type"] = "MAJOR"
            character["is_major_character"] = true
            character["importance_score"] = 60
        }
        
        // 插入数据库
        s.db.Table("characters").Create(&character)
    }
    
    return nil
}
```

### 在FinalizeImportedNovel中集成

在 `FinalizeImportedNovel` 方法的最后添加：

```go
// 在返回前添加
if err := s.ExtractCharactersFromImport(ctx, novelID); err != nil {
    // 只记录错误，不中断流程
    // 可以返回warning
}
```

### 添加HTTP端点（可选）

在 `backend-go/internal/http/handlers/compat.go` 中添加：

```go
// POST /novels/:novelId/import/extract-characters
func (h *CompatHandler) ExtractCharactersFromImport(c *gin.Context) {
    novelID, err := strconv.ParseInt(c.Param("novelId"), 10, 64)
    if err != nil {
        response.Error(c, http.StatusBadRequest, "无效的小说ID")
        return
    }
    
    userID := middleware.CurrentUserID(c)
    
    // 验证权限
    var novel struct {
        AuthorID int64
    }
    err = h.services.DB.Table("novels").
        Select("author_id").
        Where("id = ?", novelID).
        First(&novel).Error
    
    if err != nil {
        response.Error(c, http.StatusNotFound, "小说不存在")
        return
    }
    
    if novel.AuthorID != userID {
        response.Error(c, http.StatusForbidden, "无权操作")
        return
    }
    
    // 调用提取服务
    importer := service.NewImportService(h.services.DB, h.services.Schema, h.services.Chapter)
    err = importer.ExtractCharactersFromImport(c.Request.Context(), novelID)
    
    if err != nil {
        response.Error(c, http.StatusInternalServerError, fmt.Sprintf("提取失败: %v", err))
        return
    }
    
    response.Success(c, gin.H{
        "message": "人设提取完成",
        "novelId": novelID,
    })
}
```

在 `router.go` 中注册路由：

```go
novels.POST("/:novelId/import/extract-characters", compat.ExtractCharactersFromImport)
```

---

## 测试步骤

1. 重启Go后端
2. 导入一部测试小说
3. 查看 `characters` 表是否有新增记录
4. 前端显示提取结果

## 数据库表

人设保存在 `characters` 表，主要字段：
- `novel_id` - 小说ID
- `name` - 角色名
- `description` - 身份描述
- `personality` - 性格（字符串）
- `first_appearance_chapter` - 首次出场章节
- `character_type` - 角色类型（PROTAGONIST/MAJOR/MINOR）
- `importance_score` - 重要性评分

---

## 注意事项

⚠️ **本项目后端是Go语言，不是Java！**

- 所有后端功能必须在 `backend-go/` 中实现
- 使用 GORM 操作数据库
- 使用 Gin 框架处理HTTP请求
- AI调用通过 `AIService` 接口
