# zaiqing

一个自然灾害灾情研判台账的后端与命令行。纯 Go，只用标准库，没有第三方依赖，也不访问任何外部服务。

台账管的是一个地区的灾情：辖区按区县划分，每个区县记常住人口与耕地；灾害事件按灾种立案
（洪涝、台风、地震、滑坡、干旱、冰雹），每起事件记起始时间与波及区县；区县按事件逐次上报
受灾人口、转移人口、死亡失踪、倒房间数、农作物受灾面积与直接经济损失；预警按级别
（蓝、黄、橙、红）发布并有有效期；转移出来的人进安置点；救灾物资按区县调拨；核查组下去看过
的区县记一条核查。台账在这些原始记录上算出：分区县与分灾种的损失构成、预警命中率与空响、
安置点占用率与床位缺口、核查覆盖率、物资缺口，以及不合规上报的普查。

## 装与跑

```sh
go build -o zaiqing ./cmd/zaiqing
./zaiqing overview
./zaiqing serve -addr 127.0.0.1:8850
```

不带参数或 `zaiqing help` 会打印子命令一览。台账自带一份演示数据（钉在 2026-08-16 18:00
+08:00），所以每个子命令和每条路由都能直接出东西。

大部分子命令都接受三个共用参数：`-county` 只看一个区县、`-event` 只看一起事件、
`-days` 改回看天数（默认 30 天）。

## 子命令

| 子命令 | 做什么 |
| --- | --- |
| `overview` | 全域总览：上报、受灾、损失、预警、安置、核查 |
| `counties` | 分区县直接经济损失与占比 |
| `events` | 灾害事件台账，按损失从重到轻 |
| `reports` | 上报记录明细 |
| `hazards` | 分灾种直接经济损失与占比 |
| `warnings` | 预警台账、命中率与空响 |
| `shelters` | 安置点占用，按占用率从高到低 |
| `gaps` | 床位缺口，按缺口从大到小 |
| `checks` | 核查台账与覆盖率 |
| `sweep` | 逐区县并发汇总 |
| `audit` | 不合规上报普查，按类别归堆 |
| `card -county <编号>` | 一个区县的灾情卡 |
| `fold -event <编号>` | 一个事件的上报折算 |
| `roll` | 逐区县出卡 |
| `work` | 作业板：开工、收工、在办、峰值、最久 |
| `supplies` | 救灾物资库存与缺口 |
| `serve` | 起 HTTP 服务 |
| `version` | 版本 |

## HTTP

共 29 条路由：1 条 `GET /healthz`、26 条只读 `GET`、2 条写入 `POST`（安置、标记已核查）。

只读的账面路由（`/api/counties`、`/api/events`、`/api/shelters`、`/api/supplies`、
`/api/moves`）不需要头。需要查询口径的路由（`/api/reports`、`/api/warnings`、
`/api/report/...`、`/api/counties/{id}/card`、`/api/events/{id}/fold`）必须带
`X-Actor` 头（说明谁在问，用于记账），可选 `X-County` 与 `X-Event` 收窄口径，
可选 `?days=N` 改回看天数。

服务本身**没有鉴权**：`X-Actor` 只是记账用的署名，不是身份验证。只供本地与容器内使用。

失败按类别对应 HTTP 状态：`BAD_REQUEST` 400、`NOT_FOUND` 404、`NO_SCOPE` 403、
`STALE` 409、`NO_ROWS` 409、`CONFLICT` 409、`INTERNAL` 500。

命令行的退出码也按类别分档：0 成功、2 `BAD_REQUEST`、3 `NOT_FOUND`、4 `NO_SCOPE`、
5 `STALE`、6 `NO_ROWS`、7 `CONFLICT`、1 其他。

## 单位与口径

- 人口一律以**人**计。
- 面积一律以**公亩**（100 平方米）存放，打印时折成公顷（`12345` → `123.45公顷`）。
- 金额一律以**元**存放，打印时折成万元，四舍五入到分（`2322559` → `232.26万元`）。
- 比率一律以**千分之几**存放，打印成百分比（`861` → `86.1%`）。
- 「天数」按日历天算：同一天是 0 天。
- 作业板的时间以**拍**计，不读时钟，所以同一份数据每次跑出来的数一样。

## 包

| 包 | 做什么 |
| --- | --- |
| `internal/errs` | 失败的类别、HTTP 状态、退出码、包装与链 |
| `internal/model` | 区县、事件、上报、预警、安置点、物资、调拨、核查，以及各种打印 |
| `internal/rank` | 排序：从重到轻、从轻到重、取前几名 |
| `internal/scope` | 查询口径（区县、事件、跨度、谁在问）与期限 |
| `internal/store` | 内存台账，读写锁 |
| `internal/trace` | 作业板：在办、已办、峰值 |
| `internal/warn` | 预警在效性与命中率 |
| `internal/shelter` | 安置点占用与床位缺口 |
| `internal/loss` | 损失汇总与构成 |
| `internal/intake` | 上报校验、折算与不合规普查 |
| `internal/survey` | 核查台账 |
| `internal/fan` | 逐区县并发汇总 |
| `internal/report` | 总览与各张报表 |
| `internal/api` | HTTP |
| `internal/seed` | 演示数据 |
| `cmd/zaiqing` | 命令行 |

## 开发

```sh
gofmt -l .
go vet ./...
go test ./... -count=1
```

容器里跑同一套（`verify` 阶段就是干这个的）：

```sh
docker build --target verify -t zaiqing-verify .
```

编出静态二进制并跑一次：

```sh
docker build --target runtime -t zaiqing .
docker run --rm zaiqing overview
docker run --rm -p 8850:8850 zaiqing serve -addr 0.0.0.0:8850
```
