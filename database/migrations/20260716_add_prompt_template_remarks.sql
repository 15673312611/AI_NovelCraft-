ALTER TABLE prompt_templates
  ADD COLUMN remark VARCHAR(1000) NULL COMMENT '后台管理备注：说明调用入口、触发条件与维护状态' AFTER description;

UPDATE prompt_templates
SET remark = CASE prompt_key
  WHEN 'novel.outline.advanced' THEN '全书方向大纲。前端卷管理页调用 /api/outline/generate-stream；未选择手动大纲模板时读取。'
  WHEN 'volume.plan.legacy' THEN '旧整书分卷兼容链路。仅旧确认大纲/非当前卷模式且未选模板时读取；当前四步创作设定页通常不走。'
  WHEN 'volume.chapter_outline.next_batch.json.v2' THEN '卷内下一批章纲。写作台调用 /api/volumes/:volumeId/chapter-outlines/generate 时读取。'
  WHEN 'agentic.chapter_writing.default' THEN '正文默认主系统提示。写作台正文生成未选择文风模板时读取。'
  WHEN 'agentic.chapter_writing.outline_context' THEN '正文全量大纲上下文。仅 outlineContextMode 非 SIMPLIFIED 时读取。'
  WHEN 'agentic.chapter_writing.message_injections' THEN '正文消息插入规则 JSON。每次正文生成都会解析；只有启用的规则才会插入消息。'
  WHEN 'agentic.chapter_writing.core_settings_context' THEN '正文精简设定上下文。默认 SIMPLIFIED 模式读取。'
  WHEN 'agentic.chapter_writing.writing_requirements' THEN '正文写作硬要求。每次 /api/agentic/generate-chapters-stream 都会读取。'
  WHEN 'agentic.chapter_writing.volume_blueprint' THEN '正文当前卷蓝图上下文。能定位当前卷时读取。'
  WHEN 'agentic.chapter_writing.system_prompt_envelope' THEN '正文系统提示外层包装。每次正文生成都会读取。'
  WHEN 'agentic.chapter_writing.chapter_outline' THEN '正文当前章纲上下文。当前章存在已生成章纲时读取。'
  WHEN 'agentic.chapter_writing.user_references' THEN '正文作者关联素材。请求携带参考资料时读取。'
  WHEN 'agentic.chapter_writing.word_count.simple' THEN '正文目标字数约束。每次正文生成都会读取。'
  WHEN 'agentic.chapter_writing.task_description.simple' THEN '正文任务说明。每次正文生成都会读取。'
  WHEN 'agentic.chapter_writing.user_adjustment' THEN '正文本次临时要求。请求携带 userAdjustment 时读取。'
  ELSE remark
END
WHERE prompt_key IN (
  'novel.outline.advanced',
  'volume.plan.legacy',
  'volume.chapter_outline.next_batch.json.v2',
  'agentic.chapter_writing.default',
  'agentic.chapter_writing.outline_context',
  'agentic.chapter_writing.message_injections',
  'agentic.chapter_writing.core_settings_context',
  'agentic.chapter_writing.writing_requirements',
  'agentic.chapter_writing.volume_blueprint',
  'agentic.chapter_writing.system_prompt_envelope',
  'agentic.chapter_writing.chapter_outline',
  'agentic.chapter_writing.user_references',
  'agentic.chapter_writing.word_count.simple',
  'agentic.chapter_writing.task_description.simple',
  'agentic.chapter_writing.user_adjustment'
);
