# spool 运营统计与费用预测站 (`spool-analytics`)

独立的管理员运营数据统计与费用预测 Web 应用，位于 `analytics/` 目录，完全不修改主仓库 `backend/` 与 `frontend/`，确保 `spool` 后续同步上游 `Wei-Shaw/sub2api` 零冲突。

## 核心能力

- **周 / 月 / 季 / 年四维周期切换**：基于 `Asia/Shanghai` 自然日/ISO 周/自然月/自然季/自然年边界，支持任意历史周期切换与「回到当期」。
- **三口径财务核算**：同时展示 **实际扣费 (`actual_cost`)**、**标准计费 (`total_cost`)** 与 **账号估算成本 (`account_cost`)**，并自动计算有效折合率与估算净差额。
- **周期预计费用与年化预测**：
  - 当前进行中的周期：使用近 7 个完整日日均 (65%) + 当期至今均值 (35%) 加权推算本周期结束预计费用，并给出波动区间带；
  - 同步提供 **本周预计 / 本月预计 / 本季预计 / 全年预计** 4 张全景卡片及 30 日年化运行速率。
- **同进度环比 & 同比**：进行中周期自动对齐上一周期与去年同期的「同等已过时长」做公平比较。
- **多维明细拆解与导出**：支持按 **模型（请求模型/上游模型）**、**分组**、**渠道**、**账号** 筛选排序，并一键导出带 UTF-8 BOM 的 CSV 报表。
- **单二进制部署**：Go 服务内嵌构建好的 Vue 3 前端静态资源（`//go:embed all:web/dist`），只读连接线上 PostgreSQL。

---

## 1. 本地快速预览（演示数据模式）

无需连接线上数据库即可预览完整界面与交互：

```bash
cd analytics/web && pnpm install && pnpm run build && cd ..
ADMIN_PASSWORD=preview ANALYTICS_DEMO=true go run ./cmd/server
```

浏览器打开 `http://127.0.0.1:10088`，输入密码 `preview`。

---

## 2. 本地直连线上 PostgreSQL 预览（SSH 隧道）

1. 先在生产库创建只读账号（密码自行替换，勿入库）：
   ```bash
   # 参考 analytics/deploy/readonly_role.sql
   ```
2. 本机建立只读 SSH 端口转发：
   ```bash
   ssh -N -L 15432:127.0.0.1:5432 root@192.204.35.114
   ```
3. 启动本地统计站连接线上只读副本：
   ```bash
   cd analytics
   DATABASE_URL="postgres://spool_analytics_ro:YOUR_PG_PASS@127.0.0.1:15432/sub2api?sslmode=disable" \
   ADMIN_PASSWORD="YOUR_ADMIN_PASS" \
   go run ./cmd/server
   ```

---

## 3. 生产服务器独立部署

1. 构建单二进制产物：
   ```bash
   bash analytics/deploy/build_release.sh /tmp/spool-analytics-linux-amd64
   ```
2. 在生产机创建目录与配置 `/opt/spool-analytics/.env`（权限 `0600`，属主 `sub2api:sub2api`）：
   ```env
   LISTEN_ADDR=127.0.0.1:10088
   DATABASE_URL=postgres://spool_analytics_ro:YOUR_PG_PASS@127.0.0.1:5432/sub2api?sslmode=disable
   ANALYTICS_TIMEZONE=Asia/Shanghai
   ADMIN_PASSWORD=YOUR_STRONG_ADMIN_PASSWORD
   SESSION_SECRET=YOUR_RANDOM_64_HEX_SECRET
   COOKIE_SECURE=true
   ```
3. 安装二进制并启用 `analytics/deploy/spool-analytics.service` 与 `analytics/deploy/nginx.conf.example`。
