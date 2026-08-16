package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"zaiqing/internal/errs"
)

// promptly is how long one subcommand may take. Everything the ledger reads is in
// memory, so a subcommand that has not come back in this long is not slow, it is
// stuck.
const promptly = 3 * time.Second

// shell runs one subcommand and hands back what it printed and what it returned.
//
// run writes to a file rather than to a writer, so the output is caught in a
// temporary file and read back.
func shell(t *testing.T, args ...string) (string, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "out.txt")
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("open a file for the output: %v", err)
	}
	// Some subcommands work every county out at once, so one that never comes back
	// would hang the whole run instead of saying so. Waiting with a limit turns
	// that into one plain failure on the test that asked.
	done := make(chan error, 1)
	go func() { done <- run(args, file) }()
	var runErr error
	select {
	case runErr = <-done:
	case <-time.After(promptly):
		t.Fatalf("zaiqing %s did not come back within %s: the subcommand is stuck, "+
			"not slow", strings.Join(args, " "), promptly)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close the output file: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read the output back: %v", err)
	}
	return string(raw), runErr
}

// ok runs one subcommand and fails the test if it did not come back cleanly.
func ok(t *testing.T, args ...string) string {
	t.Helper()
	out, err := shell(t, args...)
	if err != nil {
		t.Fatalf("zaiqing %s: %v", strings.Join(args, " "), err)
	}
	if strings.TrimSpace(out) == "" {
		t.Fatalf("zaiqing %s printed nothing", strings.Join(args, " "))
	}
	return out
}

// holds fails the test unless every piece of text is in the output.
func holds(t *testing.T, what, out string, want ...string) {
	t.Helper()
	for _, one := range want {
		if !strings.Contains(out, one) {
			t.Errorf("%s does not hold %q:\n%s", what, one, out)
		}
	}
}

func TestVersionAndUsage(t *testing.T) {
	out := ok(t, "version")
	if strings.TrimSpace(out) != "zaiqing 1.0.0" {
		t.Errorf("version printed %q", strings.TrimSpace(out))
	}
	help := ok(t, "help")
	holds(t, "the usage", help,
		"用法: zaiqing", "overview", "counties", "events", "reports", "hazards",
		"warnings", "shelters", "gaps", "checks", "sweep", "audit", "card", "fold",
		"roll", "work", "supplies", "serve", "version")
	// No subcommand at all prints the same thing and is not a failure.
	none, err := shell(t)
	if err != nil {
		t.Errorf("zaiqing with no subcommand returned %v", err)
	}
	holds(t, "the usage with no subcommand", none, "用法: zaiqing")
}

func TestOverviewCommand(t *testing.T) {
	out := ok(t, "overview")
	holds(t, "the overview", out,
		"口径 全域 2026-07-18~2026-08-17",
		"区县 14 个，事件 7 起（在办 5 起），上报 19 条",
		"有报 12 个区县，无报 2 个区县",
		"受灾 269700 人，转移 61050 人，死亡失踪 29 人，倒房 1505 间",
		"农作物受灾 7026.00公顷，直接经济损失 47924.00万元",
		"预警 13 条，在效 5 条，最高 红色",
		"安置点 11 处，床位 38300 张，在住 32990 人，占用率 86.1%",
		"核查 4 个区县（有灾情 3，无灾情 1），未核查 10 个",
		"床位不足 9 个区县，不合规上报 1 条、1 类")
}

func TestOverviewNarrowedByFlags(t *testing.T) {
	county := ok(t, "overview", "-county", "C-101")
	holds(t, "the overview of one county", county,
		"口径 C-101 2026-07-18~2026-08-17",
		"上报 2 条",
		"受灾 51000 人，转移 11800 人",
		"直接经济损失 8174.00万元")
	event := ok(t, "overview", "-event", "E-2601")
	holds(t, "the overview of one event", event,
		"口径 全域 E-2601 2026-07-18~2026-08-17",
		"上报 5 条",
		"直接经济损失 13479.00万元")
	long := ok(t, "overview", "-days", "60")
	holds(t, "the overview over sixty days", long, "口径 全域 2026-06-18~2026-08-17")
}

func TestCountiesCommandIsWorstFirst(t *testing.T) {
	out := ok(t, "counties")
	holds(t, "the county board", out,
		"C-201  海丰县", "10302.00万元", "21.4%",
		"共 12 个区县有报，合计 47924.00万元")
	first := strings.Index(out, "C-201")
	second := strings.Index(out, "C-101")
	last := strings.Index(out, "C-104")
	if first < 0 || second < 0 || last < 0 {
		t.Fatalf("the board does not list the counties:\n%s", out)
	}
	if !(first < second && second < last) {
		t.Errorf("the board reads C-201 at %d, C-101 at %d and C-104 at %d, "+
			"which is not worst first:\n%s", first, second, last, out)
	}
}

func TestEventsAndHazardsCommands(t *testing.T) {
	events := ok(t, "events")
	holds(t, "the event board", events,
		"E-2602", "台风“海棠”", "16381.00万元",
		"共 7 起事件，在办 5 起，合计 47924.00万元")
	if strings.Index(events, "E-2602") > strings.Index(events, "E-2603") {
		t.Errorf("the event board is not worst first:\n%s", events)
	}

	hazards := ok(t, "hazards")
	holds(t, "the hazard board", hazards,
		"台风", "34.1%", "洪涝", "30.9%", "滑坡",
		"共 6 类灾种，合计 47924.00万元")
	if strings.Index(hazards, "台风") > strings.Index(hazards, "滑坡") {
		t.Errorf("the hazard board is not worst first:\n%s", hazards)
	}
}

func TestReportsCommand(t *testing.T) {
	out := ok(t, "reports")
	holds(t, "the report list", out, "R-0015", "R-0001", "共 19 条上报")
	one := ok(t, "reports", "-county", "C-101")
	holds(t, "the report list of one county", one, "R-0002", "R-0001", "共 2 条上报")
	if strings.Contains(one, "R-0006") {
		t.Errorf("the report list of C-101 holds another county's report:\n%s", one)
	}
}

func TestWarningsCommand(t *testing.T) {
	out := ok(t, "warnings")
	holds(t, "the warning roll", out,
		"W-0004", "红色",
		"在效 5 条（共 13 条），撤销 1 条，有报 10 条，空响 3 条",
		"命中率 76.9%",
		"空响 W-0012", "空响 W-0013", "空响 W-0003")
	if strings.Index(out, "W-0004") > strings.Index(out, "W-0006") {
		t.Errorf("the warning roll is not worst first:\n%s", out)
	}
}

func TestSheltersAndGapsCommands(t *testing.T) {
	shelters := ok(t, "shelters")
	holds(t, "the shelter board", shelters,
		"S-0011", "97.6%",
		"共 12 处（在用 11 处），床位 38300 张，在住 32990 人，余位 5310，占用率 86.1%，紧张 5 处")
	if strings.Index(shelters, "S-0011") > strings.Index(shelters, "S-0005") {
		t.Errorf("the shelter board is not fullest first:\n%s", shelters)
	}

	gaps := ok(t, "gaps")
	holds(t, "the gap board", gaps,
		"C-201  海丰县", "5700", "共 14 个区县，床位不足 9 个")
	if strings.Index(gaps, "C-201") > strings.Index(gaps, "C-104") {
		t.Errorf("the gap board is not worst first:\n%s", gaps)
	}
}

// TestChecksCommand covers the three answers the survey book gives, including the
// county that was checked and had nothing to report.
func TestChecksCommand(t *testing.T) {
	out := ok(t, "checks")
	holds(t, "the survey board", out,
		"C-103  云岭县  已核查有灾情", "V-0001", "山区道路中断，逐村核查",
		"C-402  岩坪县  已核查有灾情", "V-0002",
		"C-304  沙湾县  已核查无灾情",
		"C-403  河湾县  未核查",
		"共 14 个区县，已核查 4 个（有灾情 3，无灾情 1），未核查 10 个",
		"核查覆盖率 28.5%，受灾户合计 4810 户")
	// The county with a place in the book and nothing in it must not be listed
	// among the counties nobody has been to.
	if strings.Contains(out, "未核查 C-304") {
		t.Errorf("C-304 was checked and is listed as unvisited:\n%s", out)
	}
	holds(t, "the unvisited list", out, "未核查 C-403 河湾县")
}

func TestSweepCommand(t *testing.T) {
	out := ok(t, "sweep")
	holds(t, "the sweep", out,
		"C-101  临江县", "C-304  沙湾县", "C-403  河湾县",
		"共 14 个区县，有报 12 个，无报 2 个，每片都报到 是",
		"合计上报 19 条，受灾 269700 人，转移 61050 人，死亡失踪 29 人，损失 47924.00万元",
		"无报且未核查 C-403 河湾县")
	// Both quiet counties have to come back from the sweep, so both are listed.
	for _, id := range []string{"C-304", "C-403"} {
		if !strings.Contains(out, id) {
			t.Errorf("the sweep lost the quiet county %s:\n%s", id, out)
		}
	}
}

func TestAuditCommand(t *testing.T) {
	out := ok(t, "audit")
	holds(t, "the audit", out,
		"R-0018", "STALE",
		"came in 25 day(s) after event E-2606 began, the limit is 10",
		"看了 19 条上报，合规 18 条，不合规 1 条、1 类",
		"按类别 STALE 1")
	// The reason has to reach the command line, so no formatting complaint from
	// the wrapping verb may appear in its place.
	if strings.Contains(out, "%!w") {
		t.Errorf("the audit prints a formatting complaint instead of the reason:\n%s", out)
	}
}

func TestCardCommand(t *testing.T) {
	out := ok(t, "card", "-county", "C-101")
	holds(t, "the card of C-101", out,
		"区县 C-101 临江县，常住 428000 人，耕地 3160.00公顷",
		"上报 2 条，受灾 51000 人（占常住 11.9%），转移 11800 人",
		"死亡 4 人，失踪 1 人，倒房 280 间",
		"农作物受灾 550.00公顷（占耕地 17.4%），直接经济损失 8174.00万元",
		"人均损失 1603元，单条均损 4087.00万元",
		"核查 未核查，受灾户 0 户")

	// C-304 was checked and had nothing to report, so its card says checked.
	clear := ok(t, "card", "-county", "C-304")
	holds(t, "the card of C-304", clear,
		"区县 C-304 沙湾县", "上报 0 条", "核查 已核查，受灾户 0 户")

	// C-403 nobody has been to.
	away := ok(t, "card", "-county", "C-403")
	holds(t, "the card of C-403", away,
		"区县 C-403 河湾县", "上报 0 条", "核查 未核查，受灾户 0 户")
}

func TestFoldCommand(t *testing.T) {
	out := ok(t, "fold", "-event", "E-2601")
	holds(t, "the fold of E-2601", out,
		"事件 E-2601 折算 5 条上报，覆盖 4 个区县",
		"受灾 86500 人，转移 21450 人，死亡 6 人，失踪 3 人，倒房 532 间",
		"农作物受灾 939.00公顷，直接经济损失 13479.00万元")

	// E-2606 holds the late filing, so the fold stops and says why, and the
	// reason has to survive all the way out to the command line.
	_, err := shell(t, "fold", "-event", "E-2606")
	if err == nil {
		t.Fatalf("folding E-2606 came back, and it holds a report that does not fit")
	}
	if errs.ExitOf(err) != 7 {
		t.Errorf("folding E-2606 leaves with %d, want 7", errs.ExitOf(err))
	}
	if got := errs.CodeOf(errs.Deepest(err)); got != errs.CodeStale {
		t.Errorf("the bottom of the chain reads as %s, want STALE", got)
	}
	if !strings.Contains(err.Error(), "came in 25 day(s) after event E-2606 began") {
		t.Errorf("the failure reads %q, and does not say why the fold stopped",
			err.Error())
	}
	if strings.Contains(err.Error(), "%!w") {
		t.Errorf("the failure reads %q, which is a formatting complaint rather "+
			"than a reason", err.Error())
	}
}

func TestRollCommand(t *testing.T) {
	out := ok(t, "roll")
	holds(t, "the roll", out,
		"C-101  临江县  未核查",
		"C-103  云岭县  已核查有灾情",
		"C-304  沙湾县  已核查无灾情",
		"C-403  河湾县  未核查",
		"出卡 14 个区县，合计 47924.00万元")
}

func TestWorkCommand(t *testing.T) {
	out := ok(t, "work")
	holds(t, "the work board", out,
		"开工 8 件，收工 8 件，在办 0 件，峰值 2 件，上限 8 件",
		"空闲 是，收支平衡 是",
		"最久 sweep",
		"未收工 无")
}

func TestSuppliesCommand(t *testing.T) {
	out := ok(t, "supplies")
	holds(t, "the supply board", out,
		"P-01  折叠床", "18000", "61050", "13200", "47850",
		"P-06  发电机",
		"转移 61050 人，4 种物资有缺口")
}

func TestRefusalsLeaveWithTheRightStatus(t *testing.T) {
	cases := []struct {
		args []string
		exit int
		code errs.Code
	}{
		{[]string{"card", "-county", "C-999"}, 3, errs.CodeNotFound},
		{[]string{"fold", "-event", "E-9999"}, 3, errs.CodeNotFound},
		{[]string{"nonsense"}, 2, errs.CodeBadRequest},
		{[]string{"card"}, 2, errs.CodeBadRequest},
		{[]string{"fold"}, 2, errs.CodeBadRequest},
		{[]string{"overview", "-days", "0"}, 2, errs.CodeBadRequest},
	}
	for _, one := range cases {
		_, err := shell(t, one.args...)
		if err == nil {
			t.Errorf("zaiqing %s came back", strings.Join(one.args, " "))
			continue
		}
		if got := errs.ExitOf(err); got != one.exit {
			t.Errorf("zaiqing %s leaves with %d, want %d (%v)",
				strings.Join(one.args, " "), got, one.exit, err)
		}
		if got := errs.CodeOf(err); got != one.code {
			t.Errorf("zaiqing %s reads as %s, want %s",
				strings.Join(one.args, " "), got, one.code)
		}
	}
}
