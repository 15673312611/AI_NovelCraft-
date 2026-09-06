# ⚠️ 重要说明：后端技术栈

## 后端架构

**本项目后端使用 Go 语言（backend-go），不使用 Java！**

- ✅ **主后端**：`backend-go/` - Go语言实现
- ❌ **已废弃**：`backend/` - Java代码已移至其他目录，不再使用
- ⚠️ **Worktree中的Java代码**：`.claude/worktrees/*/backend/` - 仅供参考，不在运行时使用

## 开发指引

### 添加新功能时

1. **后端功能** → 在 `backend-go/` 中用 Go 实现
2. **前端功能** → 在 `frontend/` 中用 TypeScript/React 实现
3. **数据库迁移** → 在 `backend-go/internal/store/` 或直接SQL

### 不要

- ❌ 不要在 `backend/` 或 worktree 的 Java 代码中添加功能
- ❌ 不要创建 Java Service、Controller、Repository
- ❌ 不要引用 Spring Boot、MyBatis 等 Java 框架

## 当前运行服务

- `backend-go` - Go HTTP服务（主后端API）
- `frontend` - Vite开发服务器
- `database` - MySQL数据库

## 启动命令

```bash
# 启动所有服务（Go后端 + 前端）
start-dev.bat

# 或使用PowerShell
scripts/start-dev.ps1
```

---

**AI助手请注意：本项目后端是Go语言！请在backend-go目录中实现所有后端功能。**
