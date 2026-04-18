# Middleware、Filter、Plugin 关系与复杂度说明

## 一、三者分别是什么

| 概念 | 所在包 | 接口/形态 | 作用 |
|------|--------|------------|------|
| **Middleware** | `gateway` + `middleware` | `MiddlewareFunc = func(next HandlerFunc) HandlerFunc` | 包裹「下一段处理」，可改请求和响应（如 Recovery、RequestID、Logger） |
| **Filter** | `core/filter` | `Filter.Do(ctx, req, next) (resp, err)`，必须调 `next.Next()` | 同上：链上的一环，可改请求和响应 |
| **Plugin** | `core/plugin` | `Plugin.Process(ctx, req) (newReq, err)`，只处理请求 | 只做请求变换（加密、JS 等），不碰响应 |

- **Middleware** 和 **Filter** 本质相同：都是「链式的一环，包住 next，可前后处理请求/响应」。
- **Plugin** 是「只改请求」的窄化版，通过 **PluginFilter**（一个 Filter）或 **Terminal 内按路由 pluginIds** 挂到链上。

## 二、当前在代码里怎么用

- **Gateway 入口**（如 `cmd/main.go` 用 `gateway.New()` + `g.Use(middleware.xxx)`）  
  - 请求只经过：**Middleware** → terminal(路由+转发)。  
  - 这里**没有** Filter 链、**没有** PluginFilter，所以**不会**跑 Plugin。

- **RapidContainer 入口**（内部用 `NewServerWithChain` 建 HTTP 服务）  
  - 请求经过：**Filter**（RequestID → Log → [PluginFilter]）→ Terminal。  
  - Plugin 只在这一条链里出现（PluginFilter 里按 `pluginChain` 执行，或 Terminal 里按路由 `pluginIds` 执行）。

因此：

- **Middleware** 和 **Filter** 是两套并行的「链式处理」抽象，分别服务两种入口。
- **Plugin** 只接在 Filter 这条链上（作为 PluginFilter 或 Terminal 内部的一步），不接在 Middleware 链上。

## 三、复杂度评估

- **概念数量**：三个名字（Middleware、Filter、Plugin），其中 Middleware 与 Filter 职责重叠。
- **两套链**：Gateway 用 Middleware 链，RapidContainer 用 Filter 链，行为相似但实现和入口不同，心智负担较高。
- **Plugin 的位置**：Plugin 是「只改请求」的逻辑，挂在 Filter 链的某一环里，关系是清晰的；复杂点主要来自「链」本身有两套。

**结论**：  
- **Plugin 与 Filter 的关系**：不复杂，Plugin = 请求阶段的可配置处理器，Filter = 链上的一环，Plugin 通过 PluginFilter 或 Terminal 嵌入 Filter 链。  
- **复杂度偏高**主要体现在：**Middleware 与 Filter 两套链并存**，容易让人困惑「到底该用哪一个、两者区别是什么」。

## 四、简化建议（降低复杂度）

### 方案 A：统一成「一条链」——只保留 Filter（推荐）

- **目标**：只有一种「链」的概念，便于理解和扩展。
- **做法**：
  - 让 **Gateway** 也走 **Filter 链**（或与 Filter 链同构的抽象），不再单独维护 Middleware 链。
  - 把现有 Middleware（Recovery、RequestID、Logger 等）改成 **Filter 实现**，在 Gateway 初始化时组一条链：  
    `RecoveryFilter → RequestIDFilter → LogFilter → [PluginFilter] → Terminal`。
  - 对外 API 可以保留 `g.Use(...)`，但内部把 `Use` 转成「往 Filter 链里追加 Filter」。
- **效果**：  
  - 只有一个「请求-响应链」概念（Filter 链）。  
  - Middleware 一词可弃用或仅作兼容别名。  
  - Plugin 仍然是「链中某一步里的请求处理器」，关系不变，复杂度不升高。

### 方案 B：保留两套链，但明确分工并写进文档

- **目标**：不改代码，只降低理解成本。
- **做法**：
  - 文档明确写清：  
    - **Gateway** = 面向「编程式、Echo/Gin 风格」的入口，用 **Middleware** 链。  
    - **RapidContainer** = 面向「配置驱动、多协议」的入口，用 **Filter** 链；Plugin 只在这条链里生效。
  - 在 README 或架构图里画两条管线，并标明「Middleware ≈ Filter，只是不同入口用的名字不同」。
- **效果**：  
  - 实现不变，概念更清晰，但「两套链」的复杂度仍在。

### 方案 C：Plugin 改名为「Processor」或并入 Filter

- **目标**：减少「Filter / Plugin」两个名词带来的歧义。
- **做法**：
  - 把 Plugin 改名为 **Processor**（或 RequestProcessor），表示「只处理请求的一环」；  
    或
  - 不再单独要 Plugin 接口，而是定义「只改请求的 Filter」（例如 `RequestOnlyFilter`），现有 Plugin 都实现成这种 Filter，由 PluginFilter 按配置调用。
- **效果**：  
  - 概念上只剩「链 + 链上的环节」，但会有一批重命名或小重构。

---

**已采用方案 A**：Gateway 已统一为 Filter 链。Gateway 内部使用 `NewServerWithChain`，链为 Recovery → RequestID → Log → [PluginFilter] → Terminal；`g.Use()` 改为接受 `filter.Filter`，默认链为 Recovery、RequestID、Log。`pkg/middleware` 仅作兼容保留，新代码请使用 `pkg/core/filter/filters`。
