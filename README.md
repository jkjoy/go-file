<div align="center">

# Go File

**轻量、单文件、开箱即用的自托管文件分享、本地目录浏览与图床服务**

[![License](https://img.shields.io/github/license/jkjoy/go-file?color=4967d8)](https://github.com/jkjoy/go-file/blob/master/LICENSE)
[![Release](https://img.shields.io/github/v/release/jkjoy/go-file?color=7c3aed)](https://github.com/jkjoy/go-file/releases/latest)
[![Docker GHCR](https://img.shields.io/badge/ghcr.io-jkjoy%2Fgo--file-06b6d4?logo=github)](https://github.com/jkjoy/go-file/pkgs/container/go-file)
[![Docker Hub](https://img.shields.io/badge/docker.io-jkjoy%2Fgo--file-2496ed?logo=docker)](https://hub.docker.com/r/jkjoy/go-file)

</div>

---

## 功能特性

- **单文件部署**：基于 Go 与 `embed.FS`，全部模板与静态资源内嵌于单一可执行文件，无需 Node.js 或外部构建流程。
- **统一 Nebula 前端**：零 CSS 框架依赖，支持明暗双模式自动跟随系统与完整移动端适配，静态资源自动附加内容指纹实现长缓存。
- **文件与纯文本分享**：支持多文件拖拽上传、实时进度与中途取消；未选文件仅填描述时自动创建文本分享；支持二维码扫码、直链复制与文件类型彩色徽标。
- **在线预览**：无需下载即可直接预览图片（PNG / JPG / GIF / WebP / SVG / AVIF）、音视频、PDF 及常见代码与纯文本文件。
- **本地目录浏览（`/explorer`）**：支持挂载指定本地目录，提供面包屑导航、当前目录即时筛选与 `README.md` 自动渲染。
- **内置图床（`/image`）**：支持多图拖拽、选择与剪贴板直接粘贴截图，上传后展示缩略图并一键复制直链 / Markdown / HTML，支持 API 接入 Typora 与 PicGo。
- **在线视频（`/video`）**：通过 `--video` 挂载本地视频目录，提供面包屑与侧边播放列表（支持 MP4 / WebM / Ogg / MKV）。
- **持久化访问统计**：默认启用，数据直接写入 SQLite（WAL 模式）或 MySQL（无需 Redis），保留近 30 天记录；管理后台提供 PV / UV 趋势图表与高频 URL / IP 排行。
- **权限、安全与 Token API**：支持按访客 / 普通用户 / 管理员配置上传与下载权限；支持 Token 鉴权、敏感操作二次确认及可选 Redis 限流。

---

## 快速开始

### 1. Docker 部署（推荐）

同时提供 **GitHub Container Registry (GHCR)** 与 **Docker Hub** 镜像：

```bash
# 使用 GHCR 镜像
docker run -d \
  --name go-file \
  --restart unless-stopped \
  -p 3000:3000 \
  -e TZ=Asia/Shanghai \
  -v /path/to/data:/data \
  ghcr.io/jkjoy/go-file:latest
```

也可将镜像地址替换为 Docker Hub：`jkjoy/go-file:latest`。

#### Docker Compose 示例

```yaml
services:
  go-file:
    image: ghcr.io/jkjoy/go-file:latest
    container_name: go-file
    restart: unless-stopped
    ports:
      - "3000:3000"
    environment:
      TZ: Asia/Shanghai
      SESSION_SECRET: change-this-to-a-random-string
    volumes:
      - ./data:/data
```

### 2. 二进制运行

前往 [Releases](https://github.com/jkjoy/go-file/releases) 下载对应平台（Linux amd64/arm64、macOS、Windows）的可执行文件并直接运行：

```bash
chmod +x go-file
./go-file --port 3000 --no-browser
```

- 默认监听 `http://localhost:3000`。
- 首次启动会自动创建默认管理员账号：**用户名 `admin`，密码 `123456`**。
- **公网部署请务必第一时间登录后台（`系统管理 → 账户管理`）修改默认密码，并按需调整访客上传/下载权限。**

### 3. 从源码编译

需要 Go 1.19+ 及 CGO 环境（用于 SQLite）：

```bash
git clone https://github.com/jkjoy/go-file.git
cd go-file
go test ./...
go build -ldflags "-s -w" -o go-file .
```

---

## 配置参考

### 命令行参数

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `--port` | `3000` | 服务监听端口 |
| `--host` | 自动探测 | 指定外部可访问的 IP 或域名（多网卡主机建议指定，确保二维码链接正确） |
| `--path` | `upload` | 「文件」浏览页（`/explorer`）挂载的本地根目录 |
| `--video` | `upload` | 「视频」播放页（`/video`）挂载的本地视频目录 |
| `--no-browser` | `false` | 启动时不自动打开浏览器 |
| `--log-dir` | 空（控制台） | 日志输出目录 |
| `--enable-p2p` | `false` | 是否启用 P2P 中继服务 |
| `--p2p-port` | `9377` | P2P 服务端口 |
| `--version` | - | 输出当前版本号并退出 |
| `--help` | - | 输出命令行帮助信息 |

示例：

```bash
./go-file --port 8080 --host 192.168.1.10 --path /srv/share --video /srv/videos --no-browser
```

### 环境变量

| 变量名 | 默认值 | 说明 |
| --- | --- | --- |
| `PORT` | 读取 `--port` | 覆盖监听端口（常用于容器或 PaaS 平台） |
| `UPLOAD_PATH` | `upload` | 文件、图床及默认浏览根目录路径 |
| `SQLITE_PATH` | `go-file.db` | SQLite 数据库文件路径（容器内默认位于 `/data/go-file.db`） |
| `SQL_DSN` | 空 | MySQL DSN（如 `user:pass@tcp(host:3306)/gofile`），设置后自动切换为 MySQL |
| `REDIS_CONN_STRING` | 空 | Redis 连接串（如 `redis://default:password@localhost:6379`），设置后启用 Redis 会话存储与频率限制 |
| `SESSION_SECRET` | 每次随机生成 | 会话签名密钥，建议生产环境固定设置以防重启后登录失效 |
| `GIN_MODE` | `release` | 设为 `debug` 时启用 Gin 调试日志 |

---

## API 与图床集成

登录后台 `系统管理 → 账户管理` 点击 **生成新的 Token** 后，即可在请求头中通过 `Authorization: <YOUR_TOKEN>` 或 `Authorization: Bearer <YOUR_TOKEN>` 调用接口：

| 接口 | 方法 | 说明 |
| --- | --- | --- |
| `/api/file` | `POST` | 上传文件（`multipart/form-data`，字段 `file`、`description`、`path`） |
| `/api/file` | `DELETE` | 删除文件（需登录或 Token） |
| `/api/image` | `POST` | 上传图片到图床（`multipart/form-data`，字段 `image`） |
| `/api/image` | `DELETE` | 删除图床图片（需登录或 Token） |
| `/api/stat/summary` | `GET` | 获取访问统计汇总（管理员，支持 `?days=7`） |
| `/status` | `GET` | 获取服务版本与运行状态 |

- **Typora 图床上传脚本**：参见 [script/typora.py](./script/typora.py)
- **PicGo 插件**：可配合 [picgo-plugin-gofile](https://github.com/songquanpeng/picgo-plugin-gofile) 使用

---

## 致谢与协议

本项目基于 [songquanpeng/go-file](https://github.com/songquanpeng/go-file) 进行界面重构与功能增强，源代码遵循 [MIT License](./LICENSE) 协议开源。
