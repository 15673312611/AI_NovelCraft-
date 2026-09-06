# backend-go

Go 版客户端后端迁移目录。

当前已落地：

- 基础工程结构：`Gin + Gorm + JWT + MySQL`
- 客户端鉴权：`/auth/login` `/auth/register` `/auth/profile` `/auth/change-password` `/auth/logout`
- 小说主链路：列表、详情、创建、更新、删除、大纲文本
- 章节主链路：列表、详情、创建、更新、删除、摘要读取
- 写作工作室数据链路：文件夹、文档、自动保存、文档搜索、默认文件夹初始化
- 卷与章纲/卷人设的 CRUD/读取兼容接口
- 参考文件：`txt/docx` 上传与读取
- 写作版本历史：章节/文档历史读取
- AI 历史：小说 AI 对话历史读取、单条删除、清空
- 章节/小说导入：`txt/md/json/docx` 预解析、章节识别、超长章节拆分、章节落库、导入结构初始化
- 积分与支付：余额、交易、套餐、兑换码、后台套餐管理、注册赠送配置、易支付订单创建和回调到账
- 通用 AI 调用：OpenAI-compatible `/chat/completions`、非流式/流式 SSE、余额检查、预冻结/确认扣费、调用日志
- Agentic 图谱管理：角色状态、关系状态、开放任务的 MySQL 读写与管理接口
- Agent 运行：运行记录、事件流、事件/产物落库、基础上下文读取和 AI 回复执行
- 短篇/视频脚本工作流：创建、列表、详情、状态、配置、重试、AI 生成设定/大纲/导语/章节或剧集内容、日志写入
- 邮箱/微信外部登录：行为验证码、邮箱验证码持久化、SMTP 发送、微信授权 URL/code/callback 登录
- 第二批前端兼容接口：提示词库、通知、AI 任务、AI 生成器、Agent 技能/运行、短篇、视频脚本、图谱入口、常用 AI/SSE 入口
- Java 兼容增强：大纲生成/优化 SSE、卷大纲优化 SSE、确认大纲触发卷规划和核心设定提炼、请求级 AI 配置覆盖、导入后记忆/图谱抽取

## 启动

```powershell
cd backend-go
go mod tidy
go run .
```

默认监听 `:8080`，接口前缀为 `/api`，与 Java 后端默认值一致。配置可放在可执行文件同级 `.env` 或 `backend-go/.env`，只需要数据库配置：

```dotenv
DB_HOST=localhost
DB_PORT=3306
DB_NAME=ai_novel
DB_USERNAME=root
DB_PASSWORD=root
```

## 打 Linux 包

在项目根目录运行：

```powershell
.\build-go-linux.bat
```

输出：

- `dist/novel-backend-go-linux-amd64/novel-backend-go`
- `dist/novel-backend-go-linux-amd64/.env`
- `dist/novel-backend-go-linux-amd64/run.sh`
- `dist/novel-backend-go-linux-amd64.tar.gz`

部署到 Linux 后只改同级 `.env` 的数据库配置，然后运行：

```bash
chmod +x ./run.sh ./novel-backend-go
./run.sh
```

## 当前定位

这版 Go 后端按 Java 控制器路由和主要业务语义实现替换，覆盖数据接口、导入链路、支付到账、AI 调用、SSE、大纲/卷规划、图谱管理、Agent、短篇和视频脚本工作流。上线前仍建议使用同一套 MySQL 数据做接口回归和前端全链路冒烟，重点覆盖 AI 模型配置、支付回调和长耗时 SSE。
