# 通知中心设计说明

## 1. 目标

把当前的“首页弹窗公告”升级为“通知中心”。

核心要求：

- 不弹窗，只在前端头部显示红色未读数字
- 支持后台管理新增和发布通知
- 用户刷新页面、重新聚焦页面或定时轮询时，能看到最新未读数
- 支持已读、单条已读、一键全部已读
- 支持历史记录
- 没点开通知入口时，不查通知正文
- 点开通知入口后，先查列表元数据；点开某一条时，再查正文

## 2. 现有实现的问题

当前项目里的公告是这一套：

- 用户端：[frontend/src/components/AnnouncementModal.tsx](/E:/code/a测试小说写作系统/novel-creation-system/frontend/src/components/AnnouncementModal.tsx)
- 用户端服务：[frontend/src/services/announcementService.ts](/E:/code/a测试小说写作系统/novel-creation-system/frontend/src/services/announcementService.ts)
- 后端接口：[backend/src/main/java/com/novel/controller/AnnouncementController.java](/E:/code/a测试小说写作系统/novel-creation-system/backend/src/main/java/com/novel/controller/AnnouncementController.java)
- 后台管理：[admin-go/frontend/src/pages/Announcement/index.tsx](/E:/code/a测试小说写作系统/novel-creation-system/admin-go/frontend/src/pages/Announcement/index.tsx)

这套实现本质上是：

- `system_ai_config` 里只有一条公告配置
- 前端打开首页就取整条公告内容
- 是否展示靠前端 `localStorage`

它不适合做通知中心，因为做不了：

- 多条通知
- 用户级已读状态
- 一键已读
- 历史记录
- 后台多次推送

结论：通知中心不要复用 `announcement_*` 配置项，要单独建表。

## 3. 推荐的交互方案

### 用户端

入口位置建议放在用户端头部，也就是 [frontend/src/components/layout/ModernLayout.tsx](/E:/code/a测试小说写作系统/novel-creation-system/frontend/src/components/layout/ModernLayout.tsx) 的右上区域，放在联系客服按钮和用户头像之间。

表现建议：

- 未读数为 `0` 时不显示徽章
- 未读数为 `1-99` 时显示红色数字
- 未读数大于 `99` 时显示 `99+`

点击通知图标后：

- 打开一个下拉面板或右侧抽屉
- 默认展示通知列表，不直接展示正文
- 列表字段只展示：标题、摘要、时间、是否已读、分类
- 点开某条通知时，再请求正文详情
- 打开详情后即标记该条为已读

列表页建议有两个 tab：

- 未读
- 历史记录

历史记录建议就是“当前用户可见的全部通知”，其中已读未读都能看到。

### 后台管理

建议把现在的“公告管理”升级为“通知管理”，支持：

- 新建通知
- 编辑草稿
- 发布通知
- 撤回通知
- 查看通知状态

后台表单字段建议：

- 标题
- 摘要
- 正文
- 分类
- 优先级
- 接收范围
- 生效时间
- 过期时间
- 跳转链接

接收范围第一期建议先支持：

- 全部用户
- 指定用户

## 4. 前端加载策略

这是这次设计最关键的点。

### 页面初始化时

只请求未读数接口：

- `GET /api/notifications/unread-count`

这个接口只返回：

```json
{
  "count": 3
}
```

不返回通知正文，不返回大字段。

### 用户点击通知图标时

再请求通知列表：

- `GET /api/notifications?box=all&page=0&size=20`
- `GET /api/notifications?box=unread&page=0&size=20`

这个接口只返回列表元数据，不返回 `content`。

### 用户点击某一条通知时

再请求通知详情：

- `GET /api/notifications/{id}`

这个接口才返回正文内容。

然后前端再调用：

- `POST /api/notifications/{id}/read`

或者也可以在详情接口里支持 `markRead=true`，但我更建议分开，语义更清楚。

### 未读数刷新时机

建议在这些时机刷新未读数：

- 用户登录成功后
- 页面刷新后
- 页面从后台切回前台时
- 浏览器窗口重新获得焦点时
- 每 60 秒轮询一次
- 用户手动已读/一键已读后

这样就能满足你说的“用户刷新页面或者是啥之类的就会显示红色数字”。

## 5. 后端职责拆分

结合当前项目结构，建议这样分工：

### 用户端接口

走 Java 后端，也就是 `backend`。

原因：

- 用户端已有 JWT 和 `AuthUtils.getCurrentUserId()`
- 更适合做“当前登录用户”的通知查询、已读、一键已读

### 后台管理接口

走 `admin-go`。

原因：

- 现在后台管理已经是单独的 Go 服务
- 通知的创建、发布、撤回直接放到 admin-go 最顺

两边共享同一套通知表。

## 6. 推荐接口

### 用户端接口

- `GET /api/notifications/unread-count`
- `GET /api/notifications?box=all&page=0&size=20`
- `GET /api/notifications?box=unread&page=0&size=20`
- `GET /api/notifications/{id}`
- `POST /api/notifications/{id}/read`
- `POST /api/notifications/read-all`

### 后台接口

- `GET /admin/notifications`
- `POST /admin/notifications`
- `PUT /admin/notifications/{id}`
- `POST /admin/notifications/{id}/publish`
- `POST /admin/notifications/{id}/revoke`
- `GET /admin/notifications/{id}`

## 7. 表设计

我建议第一期用 3 张表。

### 表 1：`notifications`

通知主表，存通知本身。

关键点：

- 一条通知只有一份正文
- 不给每个用户复制一份通知
- 全员通知和指定用户通知都从这张主表出发

主要字段：

- `id`: 通知 ID
- `title`: 标题
- `summary`: 摘要，列表页显示
- `content`: 正文，详情页显示
- `content_format`: 正文格式，默认 `HTML`
- `category`: 分类，如 `SYSTEM`、`ACTIVITY`
- `priority`: 优先级，数值越大越靠前
- `receiver_type`: 接收范围，建议 `ALL` 或 `USER`
- `status`: 状态，建议 `DRAFT`、`PUBLISHED`、`REVOKED`
- `action_text`: 操作按钮文案
- `action_url`: 点击跳转地址
- `publish_time`: 生效时间
- `expire_time`: 过期时间，可空
- `created_by`: 创建管理员 ID
- `published_by`: 发布管理员 ID
- `published_at`: 实际发布时间
- `created_at`
- `updated_at`

### 表 2：`notification_target_users`

指定用户接收表。

只有 `receiver_type = 'USER'` 时才需要写这张表。

如果是全员通知，不需要往这张表插数据。

主要字段：

- `id`
- `notification_id`
- `user_id`
- `created_at`

### 表 3：`notification_user_status`

用户通知状态表。

这张表只存“用户与通知之间的状态”，不存正文。

第一期建议只记录已读状态，不预生成全量收件箱数据。

也就是说：

- 通知发布给全员时，不给每个用户都插一行
- 某个用户读了某条通知后，才往状态表里写一行

这样做的好处：

- 节省数据量
- 后台发一条全员通知时不会给所有用户批量插数据

主要字段：

- `id`
- `notification_id`
- `user_id`
- `read_at`
- `read_source`: `DETAIL` 或 `BATCH`
- `created_at`
- `updated_at`

唯一键建议：

- `uk_notification_user (notification_id, user_id)`

## 8. 为什么不做“每个用户一条收件箱记录”

不推荐第一期就做“发一条全员通知，给所有用户都插 inbox 记录”的方案。

原因：

- 一条全员通知会放大成 N 条用户记录
- 后台发通知成本高
- 用户量大时很浪费

这次的需求只有：

- 红色未读数字
- 已读
- 一键已读
- 历史记录

用“通知主表 + 目标用户表 + 用户状态表”已经足够。

## 9. 查询逻辑

### 未读数

未读数只统计：

- 已发布
- 已到生效时间
- 未过期
- 当前用户可见
- 当前用户没有 `read_at`

### 列表

列表页不查正文，只查：

- `id`
- `title`
- `summary`
- `category`
- `priority`
- `publish_time`
- `read_at`

### 详情

详情页才查：

- `content`
- `action_text`
- `action_url`

## 10. 一键已读的实现方式

`POST /api/notifications/read-all`

后端做法建议是：

- 找出当前用户所有“可见且未读”的通知
- 批量写入 `notification_user_status`
- 已存在状态行的就更新 `read_at`

这样不需要前端一条一条点。

## 11. 结论

这次需求的最合适实现，不是改现有弹窗公告，而是新增通知中心。

推荐最终方案：

- 前台只查未读数，不预加载通知正文
- 打开通知入口时才查列表
- 点开某条时再查正文
- 后台管理单独维护通知主表
- 用用户状态表做已读和一键已读
- 用目标用户表支持全员推送和指定用户推送

最终推荐表：

- `notifications`
- `notification_target_users`
- `notification_user_status`

