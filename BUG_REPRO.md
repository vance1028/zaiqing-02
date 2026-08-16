# Bug Reproduction

## 包的性质

当前 test_model_fix 保存的是被测模型修复后的结果源码，不是初始含 Bug 源码。要复现原始缺陷，必须检出下面固定的 parent SHA；不要在当前修复结果源码上期待重新出现修复前失败。生成系统使用的可信验证补丁和完整验证日志仅在本地留存，不提交到结果分支。

## 问题现象

作业板上的活只开工不收工：zaiqing work 打「开工 8 件，收工 0 件，在办 8 件，峰值 8 件」，而且 zaiqing roll 逐区县出到第 9 个区县就报 CONFLICT: 8 piece(s) of work already in flight，帮我修掉。

作业板的约定是：一件活开工，然后收工，两半必须成对。开工这个调用会把「收工」交回来，所以唯一正确的用法是把交回来的那个东西调掉。板上的时间以拍计、不读时钟，所以同一份数据每次跑出来的数一样。现在的表现（演示数据 14 个区县、上限 8 件）：

1. 跑一件活，跑完之后板上说开工 1 件、收工 0 件、在办 1 件，本该是 1 / 1 / 0；
2. 连着跑 5 件，在办数一路涨到 5，峰值也是 5，本该在办 0、峰值 1；
3. 跑到第 9 件时直接被自己的上限挡住，报「已有 8 件在办，装不下」——可这 8 件其实都已经跑完了；
4. 「收支平衡」（开工数等于收工数且在办为 0）恒为否；「空闲」恒为否；
5. 「未收工」列表里躺着每一件跑过的活；
6. 「最久」问不出来：一件活都没被记成跑完，所以没有耗时可比，答「无」；
7. 一件活里再跑一件（嵌套）同样，两件都不收工；
8. 跑一件必然失败的活，失败照样传上来——但那件活也不收工；
9. 直接调开工、再调它交回来的那个东西，一切正常：开工 1 收工 1 在办 0——这一条反而是对的；清空板也正常；
10. 命令行 zaiqing work 打「开工 8 件，收工 0 件，在办 8 件，峰值 8 件，上限 8 件」「空闲 否，收支平衡 否」「最久 无」；zaiqing roll 退出码 7，报 the roll stopped at county C-302 after 8 card(s)。

复现：用板跑一件活，跑完之后问板上在办几件。

期望行为：
- 一件活跑完之后：开工 1、收工 1、在办 0、峰值 1、空闲 是、收支平衡 是；
- 连着跑 5 件、跑 20 件都要收支平衡，在办始终回到 0，峰值不超过 1；
- 只要每件活都跑完，就永远不会撞上上限；
- 「未收工」列表在跑完之后是空的；
- 「最久」能问出来，并且拍数大于 0；
- 嵌套跑活时内外两件都要收工，峰值为 2；
- 一件失败的活：失败照样传上来，而且它也要被记成收工；
- 直接调开工再调交回来的那个东西、以及清空板，这两条现有行为不许变。

仓库里已有覆盖这个行为的测试。修完请保证 go test ./... 全绿。

## 含 Bug 版本

- 仓库：vance1028/zaiqing-02
- 仓库地址：https://github.com/vance1028/zaiqing-02.git
- parent SHA：a6ea838929faee4810e397f9984899b175b06254

## 复现步骤

```bash
git clone -- https://github.com/vance1028/zaiqing-02.git bug-repro
cd bug-repro
git checkout --detach a6ea838929faee4810e397f9984899b175b06254
go test ./internal/trace/ -run TestRun -count=1 -v
```

## 双架构完整错误信息

### linux/amd64

- 容器内复现预期退出码：1
- 容器内复现实际退出码：1

stdout：

```text
$ go test ./internal/trace/ -run TestRun -count=1 -v
=== RUN   TestRunMarksTheWorkFinished
    run_behavior_test.go:27: 1 piece(s) of work still in flight after the only one came back, want 0: what Start hands back is the other half of it and has to be called
    run_behavior_test.go:32: 0 piece(s) of work marked finished, want 1
    run_behavior_test.go:38: the board is not idle after the only piece of work came back
    run_behavior_test.go:41: the board is not balanced: 1 begun, 0 finished, 1 in flight
--- FAIL: TestRunMarksTheWorkFinished (0.00s)
=== RUN   TestRunOneAfterAnother
    run_behavior_test.go:56: after 1 piece(s) of work, 1 still in flight, want 0
--- FAIL: TestRunOneAfterAnother (0.00s)
=== RUN   TestRunMoreThanTheLimit
    run_behavior_test.go:76: running piece-9 of 24: CONFLICT: 8 piece(s) of work already in flight, no room for "piece-9": a board whose count comes back down has room for any number of pieces one after another
--- FAIL: TestRunMoreThanTheLimit (0.00s)
=== RUN   TestRunInsideRun
    run_behavior_test.go:92: inside the outer piece of work, 0 in flight, want 1
    run_behavior_test.go:103: inside the inner piece of work, 0 in flight, want 2
    run_behavior_test.go:106: 2 piece(s) still in flight after both came back, want 0
    run_behavior_test.go:112: the board is not balanced after nested work
--- FAIL: TestRunInsideRun (0.00s)
=== RUN   TestRunOfWorkThatFails
    run_behavior_test.go:125: 1 piece(s) still in flight after failing work, want 0
    run_behavior_test.go:128: 0 piece(s) marked finished after failing work, want 1
    run_behavior_test.go:131: the board is not balanced after failing work
--- FAIL: TestRunOfWorkThatFails (0.00s)
=== RUN   TestRunLeavesNothingOpen
    run_behavior_test.go:149: 5 piece(s) of work were never marked finished: [piece-1 piece-2 piece-3 piece-4 piece-5]
    run_behavior_test.go:152: 0 piece(s) of work were marked finished, want 5
    run_behavior_test.go:156: "piece-1" has no end
    run_behavior_test.go:159: "piece-1" took 0 tick(s), want more than none
    run_behavior_test.go:156: "piece-2" has no end
    run_behavior_test.go:159: "piece-2" took 0 tick(s), want more than none
    run_behavior_test.go:156: "piece-3" has no end
    run_behavior_test.go:159: "piece-3" took 0 tick(s), want more than none
    run_behavior_test.go:156: "piece-4" has no end
    run_behavior_test.go:159: "piece-4" took 0 tick(s), want more than none
    run_behavior_test.go:156: "piece-5" has no end
    run_behavior_test.go:159: "piece-5" took 0 tick(s), want more than none
--- FAIL: TestRunLeavesNothingOpen (0.00s)
=== RUN   TestRunTheLongestPiece
    run_behavior_test.go:176: the board cannot say which piece of work took longest
--- FAIL: TestRunTheLongestPiece (0.00s)
=== RUN   TestRunStartOnItsOwn
--- PASS: TestRunStartOnItsOwn (0.00s)
=== RUN   TestRunOnASmallBoard
    run_behavior_test.go:214: running piece 3 on a board of two: CONFLICT: 2 piece(s) of work already in flight, no room for "piece-3"
--- FAIL: TestRunOnASmallBoard (0.00s)
=== RUN   TestRunResetEmptiesTheBoard
--- PASS: TestRunResetEmptiesTheBoard (0.00s)
FAIL
FAIL	zaiqing/internal/trace	0.002s
FAIL

```

stderr：

```text
warning: internal/trace/run_behavior_test.go has type 100755, expected 100644
warning: internal/trace/run_behavior_test.go has type 100755, expected 100644

```

### linux/arm64

- 容器内复现预期退出码：1
- 容器内复现实际退出码：1

stdout：

```text
$ go test ./internal/trace/ -run TestRun -count=1 -v
=== RUN   TestRunMarksTheWorkFinished
    run_behavior_test.go:27: 1 piece(s) of work still in flight after the only one came back, want 0: what Start hands back is the other half of it and has to be called
    run_behavior_test.go:32: 0 piece(s) of work marked finished, want 1
    run_behavior_test.go:38: the board is not idle after the only piece of work came back
    run_behavior_test.go:41: the board is not balanced: 1 begun, 0 finished, 1 in flight
--- FAIL: TestRunMarksTheWorkFinished (0.00s)
=== RUN   TestRunOneAfterAnother
    run_behavior_test.go:56: after 1 piece(s) of work, 1 still in flight, want 0
--- FAIL: TestRunOneAfterAnother (0.00s)
=== RUN   TestRunMoreThanTheLimit
    run_behavior_test.go:76: running piece-9 of 24: CONFLICT: 8 piece(s) of work already in flight, no room for "piece-9": a board whose count comes back down has room for any number of pieces one after another
--- FAIL: TestRunMoreThanTheLimit (0.00s)
=== RUN   TestRunInsideRun
    run_behavior_test.go:92: inside the outer piece of work, 0 in flight, want 1
    run_behavior_test.go:103: inside the inner piece of work, 0 in flight, want 2
    run_behavior_test.go:106: 2 piece(s) still in flight after both came back, want 0
    run_behavior_test.go:112: the board is not balanced after nested work
--- FAIL: TestRunInsideRun (0.00s)
=== RUN   TestRunOfWorkThatFails
    run_behavior_test.go:125: 1 piece(s) still in flight after failing work, want 0
    run_behavior_test.go:128: 0 piece(s) marked finished after failing work, want 1
    run_behavior_test.go:131: the board is not balanced after failing work
--- FAIL: TestRunOfWorkThatFails (0.00s)
=== RUN   TestRunLeavesNothingOpen
    run_behavior_test.go:149: 5 piece(s) of work were never marked finished: [piece-1 piece-2 piece-3 piece-4 piece-5]
    run_behavior_test.go:152: 0 piece(s) of work were marked finished, want 5
    run_behavior_test.go:156: "piece-1" has no end
    run_behavior_test.go:159: "piece-1" took 0 tick(s), want more than none
    run_behavior_test.go:156: "piece-2" has no end
    run_behavior_test.go:159: "piece-2" took 0 tick(s), want more than none
    run_behavior_test.go:156: "piece-3" has no end
    run_behavior_test.go:159: "piece-3" took 0 tick(s), want more than none
    run_behavior_test.go:156: "piece-4" has no end
    run_behavior_test.go:159: "piece-4" took 0 tick(s), want more than none
    run_behavior_test.go:156: "piece-5" has no end
    run_behavior_test.go:159: "piece-5" took 0 tick(s), want more than none
--- FAIL: TestRunLeavesNothingOpen (0.00s)
=== RUN   TestRunTheLongestPiece
    run_behavior_test.go:176: the board cannot say which piece of work took longest
--- FAIL: TestRunTheLongestPiece (0.00s)
=== RUN   TestRunStartOnItsOwn
--- PASS: TestRunStartOnItsOwn (0.00s)
=== RUN   TestRunOnASmallBoard
    run_behavior_test.go:214: running piece 3 on a board of two: CONFLICT: 2 piece(s) of work already in flight, no room for "piece-3"
--- FAIL: TestRunOnASmallBoard (0.00s)
=== RUN   TestRunResetEmptiesTheBoard
--- PASS: TestRunResetEmptiesTheBoard (0.00s)
FAIL
FAIL	zaiqing/internal/trace	0.141s
FAIL

```

stderr：

```text
warning: internal/trace/run_behavior_test.go has type 100755, expected 100644
warning: internal/trace/run_behavior_test.go has type 100755, expected 100644

```

## 通过条件

通过标准：
1. 定向复现命令在修复后全部通过：go test ./internal/trace/ -run TestRun -count=1 -v
2. 全量回归通过：go test ./... -count=1（本仓库全量可跑，未做范围收敛）
3. go build ./...、go vet ./... 与 go test ./... 均通过
4. 仓库自带的 Dockerfile 仍可 docker build --target runtime 成功并 docker run <image> overview 起来
5. 断言的是公开行为：跑一件活后的五个计数、连着跑多件后的收支平衡、跑得比上限多也不撞上限、未收工列表为空、最久问得出来且拍数大于 0、嵌套跑活的峰值为 2、失败的活既传出失败也被记成收工，以及直接调开工与清空板两条现有行为
6. 不得通过修改或跳过测试、放宽断言使结果变绿
7. 不得靠调高上限来掩盖：用例断言的是收工数与在办数，不是上限
8. 不得改成「在 Run 返回前手动减一次计数」而绕过成对约定：同包用例断言直接调开工再调交回来的闭包也必须成对，且重复调用是无害的
