# Go Admin Backend

Java Spring Boot 后端已用 Go 重写。

## 目录结构

```
go-backend/
├── main.go              # 入口
├── go.mod
├── config/config.go     # 配置（环境变量）
├── middleware/          # JWT + CORS
├── handler/             # 所有接口处理器
│   ├── auth.go          # 登录/登出
│   ├── dashboard.go     # 仪表盘统计
│   ├── user.go          # 用户管理
│   ├── novel.go         # 小说管理
│   ├── aitask.go        # AI任务管理
│   ├── aimodel.go       # AI模型配置
│   ├── credit.go        # 积分管理
│   ├── template.go      # 提示词模板
│   ├── system.go        # 公告/微信/邮件/系统配置/日志
│   └── qimao.go         # 七猫数据
├── model/model.go       # 数据模型
└── router/router.go     # 路由注册
```

## 启动

```bash
# 直接运行（默认连接 localhost:3307/ai_novel）
./novel-admin.exe

# 自定义配置（环境变量）
DB_HOST=your-host DB_PASS=your-pass ./novel-admin.exe
```

## 环境变量

| 变量 | 默认值 | 说明 |
|------|--------|------|
| SERVER_PORT | 8081 | 监听端口 |
| DB_HOST | 127.0.0.1 | MySQL 主机 |
| DB_PORT | 3307 | MySQL 端口 |
| DB_NAME | ai_novel | 数据库名 |
| DB_USER | ai_novel | 用户名 |
| DB_PASS | GWRd3MCyBCWNCrWD | 密码 |
| JWT_SECRET | 随机生成 | JWT 密钥，生产环境必须单独配置且不要泄露 |
| JWT_EXPIRATION | 86400000 | Token 有效期(ms) |

## 前端

前端代码在 `../frontend/`，开发时运行：

```bash
cd ../frontend
npm install
npm run dev   # 访问 http://localhost:5180
```

前端 vite.config.ts 已配置代理：`/admin` → `http://localhost:8081`
