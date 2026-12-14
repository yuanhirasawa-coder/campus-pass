# Campus Pass — School & Classroom AI Quota Platform (Based on New API)

> 專為學校與課堂教學設計的 AI 模型管理與點數池發放平台，基於 [QuantumNous/new-api](https://github.com/QuantumNous/new-api)（AGPL-3.0）擴充打造。

Campus Pass extends **New API** into a classroom-ready AI gateway for schools, labs, and workshops. Instead of asking teachers and students to manage raw API keys manually, Campus Pass adds three-tier academic roles, class point pools with short claim codes, date-time claim windows, automatic expiry & unused quota reclamation, and one-click OAuth 2.0 + PKCE desktop authorization for Cindy.

---

## Key Features / 核心特色

### 1. Three-Tier Academic Roles / 三層校園角色權限
- **Admin / 管理者（`RoleAdminUser` / `RoleRootUser`）**：管理模型渠道、查看全校帳本總覽（School Ledger）、提拔或調整教師權限、建立不扣個人餘額的校級點數池。
- **Teacher / 教師（`RoleTeacherUser`）**：從個人額度原子性切分課堂預算建立點數池、即時追蹤領取進度與班級用量分析，下課後可手動或自動關閉點數池並退回未用額度。
- **Student / 學生（`RoleCommonUser`）**：在個人總覽輸入老師提供的 6 碼短代碼或開啟領取連結，一鍵領取課堂額度並透過桌面端 OAuth 授權使用模型。

### 2. Classroom Point Pools / 課程點數池（Campus Pass）
- **6-Character Read-Aloud Claim Codes / 易讀 6 碼領取碼**：自動去除易混淆字元（`0 / O / 1 / I / L`），方便課堂口頭唸出或寫在白板讓學生直接輸入領取。
- **Date & Time Claim Window / 指定日期時間領取區段**：可選開啟領取視窗限制（`schedule_start_at` ～ `schedule_end_at`），精準控制開放領取的起訖日期與時分。
- **Auto-Close & Unused Quota Reclamation / 到期自動關閉與退點回收**：
  - 到期背景排程每分鐘自動結算（`auto_close_on_expiry`），將未被領取的餘額退回教師帳戶。
  - 支援每池開關 `reclaim_claimed_on_close`：關閉或到期時，可選擇將「學生已領取但尚未花完」的剩餘額度一併收回給教師。
- **Pool Analytics / 課堂用量統計**：依點數池、學生與時間範圍統計 Token 消耗、成功／錯誤請求次數與活躍人數。

### 3. Desktop OAuth 2.0 + PKCE & Per-Site Plugin / 桌面端一鍵授權與站點插件
- 支援符合 RFC 7636 的 OAuth 2.0 Authorization Code + PKCE 流程（僅允許 `127.0.0.1` loopback 回呼），並內建獨立授權頁面防點擊劫持（`X-Frame-Options: DENY` / `frame-ancestors 'none'`）與專屬頻率限制（適合電腦教室同 IP 大批同時登入）。
- 支援依站點設定自動產生並下載專屬 Cindy 插件套件（`/api/cindy/plugin`）。

### 4. Security Hardening / 校園網路安全強化
- **Failure-Only Sign-In Lockout**：僅於密碼錯誤達上限時鎖定，避免教室共用單一 NAT IP 時正常使用者互相鎖死。
- **Dedicated OAuth Token Rate Limiting**：可針對單一電腦教室規模調整 `CINDY_TOKEN_RATE_LIMIT`。

---

## Quick Start / 快速部署

### Docker Compose

1. Clone this repository and copy the environment file:

```bash
git clone https://github.com/yuanhirasawa-coder/campus-pass.git
cd campus-pass
cp .env.example .env
```

2. Build and start with Docker Compose:

```bash
docker compose up -d --build
```

### Key Campus Pass Environment Variables / 重要環境變數

| Variable | Default | Description |
| --- | --- | --- |
| `TZ` | `Asia/Taipei` | Server timezone (used for logs and legacy schedule windows) |
| `DEFAULT_LANGUAGE` | `zh-TW` | Default UI language (`zh-TW`, `zh`, `en`, `ja`, `fr`, `ru`, `vi`) |
| `CINDY_DESKTOP_AUTH_ENABLED` | `false` | Enable desktop OAuth 2.0 + PKCE endpoints under `/api/cindy/*` |
| `CINDY_CLIENT_ID` | `cindy-desktop` | OAuth client ID for desktop authorization |
| `CINDY_TOKEN_TTL_DAYS` | `30` | Issued personal access token lifetime (days) |
| `CINDY_TOKEN_RATE_LIMIT` | `120` | Per-IP token exchange requests allowed per window (`0` = unlimited) |
| `CINDY_TOKEN_RATE_LIMIT_DURATION` | `600` | Token exchange rate-limit window in seconds |
| `LOGIN_FAILURE_LIMIT` | `5` | Consecutive wrong-password attempts per account+IP before lock |
| `LOGIN_FAILURE_IP_LIMIT` | `30` | Total wrong-password attempts per IP before lock |
| `LOGIN_FAILURE_LOCK_SECONDS` | `300` | Sign-in lockout duration in seconds |
| `CINDY_PLUGIN_TEMPLATE` | *(empty)* | Optional path to `.cindy` template package for per-site download |
| `CINDY_PLUGIN_SLUG` | *(empty)* | Lowercase site slug used when rewriting plugin metadata |

---

## Development & Testing / 本地開發與測試

### Prerequisites
- **Go 1.24+** (tested with Go 1.26)
- **Bun 1.3+** (or Node.js 22+) for the React + Rsbuild frontend in `web/`

### Build Frontend & Backend

```bash
# 1. Type-check and build frontend (embedded into the Go binary via go:embed)
cd web
bun install
bun run build:check

# 2. Build Go server binary
cd ..
go build -o campus-pass .
```

### Run Tests

```bash
# Point pool, course group, Cindy OAuth & security guard unit tests
go test -v ./controller -run 'TestPointPool|TestCindy|TestCourseGroup'
go test -v ./middleware -run 'TestCindy|TestLoginFailure'
```

---

## Architecture Overview / 目錄結構亮點

- `model/point_pool.go` — Point pool data model, atomic teacher funding, short claim code generator, date-time claim window validation, expiry auto-close, and unused quota reclamation.
- `controller/point_pool.go` — REST API handlers under `/api/pool/*` for pool CRUD, status transitions, claim preview/redemption, school ledger, and analytics.
- `service/point_pool_expiry_task.go` — Background ticker (1-minute interval) closing expired pools and refunding budgets.
- `controller/cindy_auth.go`, `controller/cindy_plugin.go`, `middleware/cindy_guard.go` — OAuth 2.0 + PKCE authorization, per-site plugin bundler, framing & rate-limit guards.
- `middleware/login_failure.go` — Failure-only login brute-force protection tailored for shared classroom NAT IPs.
- `web/src/features/point-pools/` — Teacher/admin point pool management console, create drawer with date-time claim window picker, graduated meter, analytics panel, and student claim page.
- `web/src/features/dashboard/components/overview/` — Role-aware overview dashboard, teacher quick-claim workspace, and admin school ledger card.

---

## Upstream Attribution & License / 上游致謝與授權條款

This project is a derivative work of **[New API](https://github.com/QuantumNous/new-api)** by QuantumNous and its contributors (originally forked from [One API](https://github.com/songquanpeng/one-api)).

In accordance with the upstream license, this repository is licensed under the **GNU Affero General Public License v3.0 (AGPL-3.0)**. See [LICENSE](./LICENSE), [NOTICE](./NOTICE), and [THIRD-PARTY-LICENSES.md](./THIRD-PARTY-LICENSES.md) for complete copyright and license terms.
