# Filter 与 Plugin 区别、执行顺序与优先级

> **Middleware / Filter / Plugin 三者关系与复杂度说明**见 [MIDDLEWARE-FILTER-PLUGIN.md](./MIDDLEWARE-FILTER-PLUGIN.md)。  
> 下文仅描述 **Filter** 与 **Plugin**（RapidContainer 使用的链）；**Middleware** 仅在 Gateway 入口使用，与 Filter 职责等价但不同管线。

## 一、概念区别

| 维度 | Filter | Plugin |
|------|--------|--------|
| **定位** | 请求链路中的**一层**，可包裹「后续整条链路」 | **请求体/请求的加工器**，只做输入变换，不直接接触响应 |
| **接口** | `Do(ctx, req, next) (resp, err)`，必须调用 `next.Next(ctx, req)` 才能继续 | `Process(ctx, req) (newReq, err)`，只处理请求，返回新请求 |
| **可见范围** | 既能改 `req`，也能用 `resp`（如写 response header、打响应日志） | 只改 `req`（如 Body 加密、JS 变换），看不到响应 |
| **典型用途** | 日志、RequestID、鉴权、限流、链路追踪等横切逻辑 | 加密/解密、JS 脚本处理 Body 等「数据加工」 |
| **配置方式** | 代码里写死顺序（如 RequestID → Log → PluginFilter → Terminal） | 通过配置 `pluginChain` 指定顺序（如 `encrypt,js:conf/transform.js`） |

## 二、执行顺序（请求从进入到转发完成）

整体顺序是**固定**的，依次为：

```
请求进入
    ↓
① RequestID Filter      ← 生成/透传 X-Request-Id，写回响应头
    ↓
② Log Filter             ← 打 "request in"，再调 next；next 返回后打 "request out"
    ↓
③ PluginFilter（可选）   ← 若配置了 pluginChain，在此按顺序执行所有 Plugin
    │                        · 内部顺序 = pluginChain 配置顺序（如先 encrypt，再 js:xxx）
    │                        · 只改 req，再交给 next
    ↓
④ Terminal               ← 路由 + 转发（单目标或多目标），得到 resp 并返回
    ↓
响应返回（沿链回溯：Terminal → PluginFilter → Log → RequestID）
```

也就是说：**Filter 按链顺序执行；Plugin 只在 PluginFilter 内部按 `pluginChain` 顺序执行，且整体作为「一个 Filter」插在 Log 之后、Terminal 之前。**

## 三、优先级（谁先谁后）

- **Filter 之间**：顺序固定，**先加入链的优先级更高**（先执行）。  
  当前顺序：**RequestID > Log > PluginFilter > Terminal**。
- **Plugin 之间**：在 PluginFilter 内部按 **`pluginChain` 从左到右** 的顺序执行，**左边的 Plugin 先执行**。  
  例如 `pluginChain=encrypt,js:conf/transform.js` 表示先执行 `encrypt`，再执行 `js:conf/transform.js`。

总结成一句话：**先经过 RequestID、Log，再经过「按 pluginChain 顺序排列的 Plugin」，最后才进入路由与转发（Terminal）。**

## 四、调用关系示意

```
                    ┌─────────────────────────────────────────────────────────┐
  HTTP Request ──→ │ RequestID.Do → Log.Do → PluginFilter.Do → Terminal.Next  │
                    │                    │         │                          │
                    │                    │         └→ Registry.Chain(ids, req)  │
                    │                    │              即: encrypt → js → …   │
                    │                    │              得到 req2 → next.Next(ctx, req2)
                    │                    │         │                          │
                    │                    │         └→ 后续 Terminal 路由+转发  │
                    └─────────────────────────────────────────────────────────┘
                                         ↓
  HTTP Response ←──  (resp 沿链返回: Terminal → PluginFilter → Log → RequestID)
```

## 五、小结

- **Filter**：管的是「整条请求-响应链路」的一环，可前后环绕、改 req 和 resp，顺序由链的组装顺序决定。
- **Plugin**：只做「请求加工」，通过 **PluginFilter** 挂到链上；Plugin 之间的顺序由 **pluginChain** 决定，且整体在 Log 之后、Terminal 之前执行。
