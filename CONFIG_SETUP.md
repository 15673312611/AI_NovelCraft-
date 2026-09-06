# 配置文件说明

## 快速开始

1. 复制示例配置文件：
```bash
# 后端配置
cp backend/src/main/resources/application-example.yml backend/src/main/resources/application.yml

# Docker 配置（如果使用 Docker）
cp docker-compose-example.yml docker-compose.yml
```

2. 修改配置文件中的敏感信息：
   - 数据库连接信息（用户名、密码、地址）
   - Redis 连接信息
   - JWT Secret（建议使用至少32位的随机字符串）
   - AI API Key

## 环境变量

推荐使用环境变量来配置敏感信息，而不是直接写在配置文件中：

```bash
export DB_HOST=localhost
export DB_PORT=3306
export DB_NAME=ai_novel
export DB_USERNAME=root
export DB_PASSWORD=your_password

export REDIS_HOST=localhost
export REDIS_PORT=6379
export REDIS_PASSWORD=your_redis_password

export JWT_SECRET=your_jwt_secret_key_at_least_32_characters
export AI_API_KEY=your_openai_api_key
```

## 配置文件说明

- `application-example.yml` - 示例配置文件（会提交到 git）
- `application.yml` - 实际使用的配置文件（不会提交到 git）
- `application-dev.yml` - 开发环境配置（不会提交到 git）
- `application-prod.yml` - 生产环境配置（不会提交到 git）
- `docker-compose-example.yml` - Docker 示例配置（会提交到 git）
- `docker-compose.yml` - 实际使用的 Docker 配置（不会提交到 git）

## 安全提示

⚠️ **重要**：请勿将包含真实密码、API Key 等敏感信息的配置文件提交到 git！

这些文件已经在 `.gitignore` 中被忽略：
- `*.txt` - 所有文本文件（提示词等）
- `application*.yml` - 所有应用配置文件（除了 example）
- `docker-compose.yml` - Docker 配置文件（除了 example）
