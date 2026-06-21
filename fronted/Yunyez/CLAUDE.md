# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## 项目概述

云也子AI机器人后台管理系统。Vue 3 + Vite 7 + Element Plus + Pinia + Vue Router，Hash 路由模式。

## 常用命令

```bash
npm run dev       # 启动开发服务器（Vite）
npm run build     # 生产构建
npm run preview   # 预览生产构建
```

## 架构核心

### 路由：动态加载机制

路由采用**后端菜单数据 + 本地路由文件**的动态匹配模式：

1. `src/router/index.js` 中只定义静态路由（`/login`、`/main`）
2. 登录成功后，后端返回菜单数据（含 `url`、`name`、`icon`、`children`、`type`、`permission` 等字段），存入 `localStorage('menuData')`
3. `mapMenusToRoutes()` 扫描 `src/router/main/**/*.js` 下所有本地路由文件，与菜单数据中的 `url` 匹配，匹配到的路由通过 `router.addRoute('main', route)` 动态挂载
4. 页面刷新时 `loadLocalCacheAction()` 从 localStorage 恢复菜单和路由

**添加新页面时**：除了创建 Vue 组件，还需要在 `src/router/main/<模块>/` 下建一个路由文件导出 `{ path, component, meta }`。

### API 层：双 Axios 实例

- **`src/utils/request.js`** — 真实 API 实例。开发环境通过 Vite proxy（`/api` → `VITE_API_BASE_URL`）。带完整的 access/refresh token 双令牌刷新逻辑：access token 过期时自动调用 `/login/refresh`（携带 httpOnly cookie 中的 refresh token），期间并发的其他请求排队等待，刷新成功后批量重试。
- **`src/mock/requestMock.js`** — Apifox Mock 实例，baseURL 指向 `http://127.0.0.1:4523/m1/3339466-2916181-default`。用于获取用户信息、菜单、设备列表等。

目前登录接口、登出、修改密码、删除设备走真实 API；用户信息、菜单、设备列表走 Mock。

### 权限系统

- 登录时 `mapMenuToPermissions()` 递归菜单树，提取 `type === 3` 的按钮权限节点，存入 `loginStore.permissions`（字符串数组，如 `["device:create", "device:delete"]`）
- 组件中通过 `usePermissions("device:create")` 检查权限，返回布尔值控制按钮显隐
- 路由级别的权限由动态路由匹配自然保证（后端不下发的菜单对应的路由不会注册）

### Pinia Store 职责

| Store | 用途 |
|---|---|
| `useLoginStore` | 用户信息、菜单数据、权限数组；登录/登出/修改密码/本地缓存恢复 |
| `useTabsStore` | 标签页导航（`visitedViews`、`activeTabPath`），在 `router.afterEach` 中自动添加 |
| `useDeviceStore` | 设备列表的获取与删除，分页数据 |

### 布局结构

```
App.vue → <el-config-provider> → <router-view>
  ├── Login (login/index.vue)        — Canvas 粒子背景 + 登录表单
  └── Main (main/main.vue)           — 经典后台布局
        ├── el-aside → main-menu     — 侧边栏菜单（可折叠）
        ├── el-header → main-header  — 顶栏（用户头像、下拉菜单）
        ├── main-tabs                 — 标签页导航
        └── el-main → router-view    — 带 <keep-alive> 缓存
```

### RSA 密码加密

`src/utils/encrypt.js` — 登录和修改密码前对密码进行 RSA 加密。公钥从 `/rsa/publicKey` 获取并缓存在内存中（有过期时间）。

### 环境变量

`.env.development` 中 `VITE_API_BASE_URL` 指向后端地址，开发时 Vite proxy 将 `/api` 代理到该地址。
