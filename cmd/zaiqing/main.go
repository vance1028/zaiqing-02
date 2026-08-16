// Command zaiqing is the natural disaster situation ledger.
//
// It prints its boards on the command line and can also put them behind HTTP. The
// exit status says what kind of failure came up, so a script can tell them apart:
// 0 success, 2 the call did not make sense, 3 something is not on the books, 4 the
// query had no usable terms, 5 something was too old to act on, 6 there were no
// rows to answer with, 7 the books could not take the change, 1 anything else.
package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"zaiqing/internal/api"
	"zaiqing/internal/errs"
	"zaiqing/internal/model"
	"zaiqing/internal/report"
	"zaiqing/internal/scope"
	"zaiqing/internal/seed"
	"zaiqing/internal/shelter"
	"zaiqing/internal/store"
	"zaiqing/internal/survey"
)

// version is what the ledger calls itself.
const version = "zaiqing 1.0.0"

// defaultAddr is where serve listens when nobody says otherwise.
const defaultAddr = "127.0.0.1:8850"

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "zaiqing: %s\n", err.Error())
		os.Exit(errs.ExitOf(err))
	}
}

// deps is everything a subcommand works through.
type deps struct {
	store   *store.Store
	report  *report.Service
	survey  *survey.Service
	shelter *shelter.Service
}

// build loads the demonstration ledger.
func build() (deps, error) {
	st, err := seed.Load()
	if err != nil {
		return deps{}, err
	}
	return deps{
		store:   st,
		report:  report.New(st),
		survey:  survey.New(st),
		shelter: shelter.New(st),
	}, nil
}

// run works one subcommand out.
func run(args []string, out *os.File) error {
	if len(args) == 0 {
		usage(out)
		return nil
	}
	switch args[0] {
	case "version":
		fmt.Fprintln(out, version)
		return nil
	case "help", "-h", "--help":
		usage(out)
		return nil
	case "serve":
		return serve(args[1:])
	}

	d, err := build()
	if err != nil {
		return err
	}

	switch args[0] {
	case "overview":
		return overview(d, args[1:], out)
	case "counties":
		return counties(d, args[1:], out)
	case "events":
		return events(d, args[1:], out)
	case "reports":
		return reports(d, args[1:], out)
	case "hazards":
		return hazards(d, args[1:], out)
	case "warnings":
		return warnings(d, args[1:], out)
	case "shelters":
		return shelters(d, args[1:], out)
	case "gaps":
		return gaps(d, args[1:], out)
	case "checks":
		return checks(d, args[1:], out)
	case "sweep":
		return sweep(d, args[1:], out)
	case "audit":
		return audit(d, args[1:], out)
	case "card":
		return card(d, args[1:], out)
	case "fold":
		return fold(d, args[1:], out)
	case "roll":
		return roll(d, args[1:], out)
	case "work":
		return work(d, args[1:], out)
	case "supplies":
		return supplies(d, args[1:], out)
	default:
		return errs.New(errs.CodeBadRequest, "%q is not a zaiqing subcommand", args[0])
	}
}

// usage prints the subcommand list.
func usage(out *os.File) {
	fmt.Fprintln(out, version)
	fmt.Fprintln(out, "用法: zaiqing <子命令> [参数]")
	fmt.Fprintln(out, "")
	rows := [][]string{
		{"overview", "全域总览"},
		{"counties", "分区县直接经济损失"},
		{"events", "灾害事件台账"},
		{"reports", "上报记录"},
		{"hazards", "分灾种直接经济损失"},
		{"warnings", "预警台账与命中率"},
		{"shelters", "安置点占用"},
		{"gaps", "床位缺口"},
		{"checks", "核查台账"},
		{"sweep", "逐区县并发汇总"},
		{"audit", "不合规上报普查"},
		{"card -county <编号>", "一个区县的灾情卡"},
		{"fold -event <编号>", "一个事件的上报折算"},
		{"roll", "逐区县出卡"},
		{"work", "作业板：在办、已办、峰值"},
		{"supplies", "救灾物资与缺口"},
		{"serve", "起 HTTP 服务"},
		{"version", "版本"},
	}
	fmt.Fprintln(out, model.Table([]string{"子命令", "做什么"}, rows))
}

// flags builds a flag set that every board-shaped subcommand shares.
func flags(name string) (*flag.FlagSet, *string, *string, *int) {
	set := flag.NewFlagSet(name, flag.ContinueOnError)
	set.SetOutput(os.Stderr)
	county := set.String("county", "", "只看一个区县")
	event := set.String("event", "", "只看一个事件")
	days := set.Int("days", 30, "回看天数")
	return set, county, event, days
}

// parse reads the shared flags and builds a context carrying the query's terms.
func parse(d deps, name string, args []string) (context.Context, context.CancelFunc, error) {
	set, county, event, days := flags(name)
	if err := set.Parse(args); err != nil {
		return nil, nil, errs.Wrap(err, errs.CodeBadRequest, "reading the arguments of %s", name)
	}
	if *days < 1 {
		return nil, nil, errs.New(errs.CodeBadRequest, "-days %d", *days)
	}
	if *county != "" {
		if _, err := d.store.County(*county); err != nil {
			return nil, nil, err
		}
	}
	if *event != "" {
		if _, err := d.store.Event(*event); err != nil {
			return nil, nil, err
		}
	}
	span := scope.Back(d.store.Now(), *days)
	return scope.Of(context.Background(), *county, *event, span, "cli", true)
}

// overview prints the whole ledger at a glance.
func overview(d deps, args []string, out *os.File) error {
	ctx, done, err := parse(d, "overview", args)
	if err != nil {
		return err
	}
	defer done()
	one, err := d.report.Overview(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "口径 %s\n", one.Label)
	fmt.Fprintf(out, "区县 %d 个，事件 %d 起（在办 %d 起），上报 %d 条\n",
		one.Counties, one.Events, one.OpenEvents, one.Reports)
	fmt.Fprintf(out, "有报 %d 个区县，无报 %d 个区县\n", one.Reporting, one.Quiet)
	fmt.Fprintf(out, "受灾 %d 人，转移 %d 人，死亡失踪 %d 人，倒房 %d 间\n",
		one.Affected, one.Moved, one.Toll, one.HousesDown)
	fmt.Fprintf(out, "农作物受灾 %s，直接经济损失 %s\n",
		model.Hectares(one.CropArea), model.WanYuan(one.LossYuan))
	worst := one.WorstLevel
	if worst == "" {
		worst = "无"
	}
	fmt.Fprintf(out, "预警 %d 条，在效 %d 条，最高 %s\n",
		one.Warnings, one.LiveWarnings, worst)
	fmt.Fprintf(out, "安置点 %d 处，床位 %d 张，在住 %d 人，占用率 %s\n",
		one.Shelters, one.Beds, one.Staying, model.Percent(one.ShelterFillPermille))
	fmt.Fprintf(out, "核查 %d 个区县（有灾情 %d，无灾情 %d），未核查 %d 个\n",
		one.Checked, one.Hit, one.Clear, one.Unvisited)
	fmt.Fprintf(out, "床位不足 %d 个区县，不合规上报 %d 条、%d 类\n",
		one.Short, one.Refusals, one.RefusalKinds)
	return nil
}

// counties prints the loss broken down by county.
func counties(d deps, args []string, out *os.File) error {
	ctx, done, err := parse(d, "counties", args)
	if err != nil {
		return err
	}
	defer done()
	board, err := d.report.Counties(ctx)
	if err != nil {
		return err
	}
	rows := make([][]string, 0, len(board.Shares))
	for _, one := range board.Shares {
		rows = append(rows, []string{
			one.Key, one.Name, fmt.Sprint(one.Reports), fmt.Sprint(one.Affected),
			model.WanYuan(one.LossYuan), model.Percent(one.SharePermille),
		})
	}
	fmt.Fprintln(out, model.Table(
		[]string{"区县", "名称", "上报", "受灾", "损失", "占比"}, rows))
	fmt.Fprintf(out, "共 %d 个区县有报，合计 %s\n",
		len(board.Shares), model.WanYuan(board.LossYuan))
	return nil
}

// events prints the event board.
func events(d deps, args []string, out *os.File) error {
	ctx, done, err := parse(d, "events", args)
	if err != nil {
		return err
	}
	defer done()
	board, err := d.report.Events(ctx)
	if err != nil {
		return err
	}
	rows := make([][]string, 0, len(board.Lines))
	for _, one := range board.Worst() {
		state := "在办"
		if !one.Open {
			state = "已结"
		}
		rows = append(rows, []string{
			one.EventID, one.Hazard, one.Name, one.OnsetAt, fmt.Sprint(one.Days) + "天",
			state, fmt.Sprint(one.Counties), fmt.Sprint(one.Reports),
			fmt.Sprint(one.Affected), fmt.Sprint(one.Toll),
			model.WanYuan(one.LossYuan), fmt.Sprint(one.Warnings),
		})
	}
	fmt.Fprintln(out, model.Table([]string{
		"事件", "灾种", "名称", "起始", "历时", "状态", "区县", "上报", "受灾", "死失", "损失", "预警",
	}, rows))
	fmt.Fprintf(out, "共 %d 起事件，在办 %d 起，合计 %s\n",
		board.Events, board.Open, model.WanYuan(board.LossYuan))
	return nil
}

// reports prints the report list.
func reports(d deps, args []string, out *os.File) error {
	ctx, done, err := parse(d, "reports", args)
	if err != nil {
		return err
	}
	defer done()
	terms, err := scope.Read(ctx)
	if err != nil {
		return err
	}
	rows := d.store.ListReports(store.ReportFilter{
		EventID:  terms.EventID,
		CountyID: terms.CountyID,
		From:     terms.Span.From,
		To:       terms.Span.To,
	})
	lines := make([][]string, 0, len(rows))
	for _, one := range rows {
		lines = append(lines, []string{
			one.ID, one.EventID, one.CountyID, model.Clock(one.FiledAt), one.Actor,
			fmt.Sprint(one.Affected), fmt.Sprint(one.Moved), fmt.Sprint(one.Toll()),
			fmt.Sprint(one.HousesDown), model.Hectares(one.CropArea),
			model.WanYuan(one.LossYuan),
		})
	}
	fmt.Fprintln(out, model.Table([]string{
		"单号", "事件", "区县", "报送时间", "报送人", "受灾", "转移", "死失", "倒房", "农作物", "损失",
	}, lines))
	fmt.Fprintf(out, "共 %d 条上报\n", len(rows))
	return nil
}

// hazards prints the loss broken down by hazard.
func hazards(d deps, args []string, out *os.File) error {
	ctx, done, err := parse(d, "hazards", args)
	if err != nil {
		return err
	}
	defer done()
	board, err := d.report.Hazards(ctx)
	if err != nil {
		return err
	}
	rows := make([][]string, 0, len(board.Shares))
	for _, one := range board.Shares {
		rows = append(rows, []string{
			one.Name, fmt.Sprint(one.Reports), fmt.Sprint(one.Affected),
			model.WanYuan(one.LossYuan), model.Percent(one.SharePermille),
		})
	}
	fmt.Fprintln(out, model.Table([]string{"灾种", "上报", "受灾", "损失", "占比"}, rows))
	fmt.Fprintf(out, "共 %d 类灾种，合计 %s\n", board.Kinds, model.WanYuan(board.LossYuan))
	return nil
}

// warnings prints the warning book.
func warnings(d deps, args []string, out *os.File) error {
	ctx, done, err := parse(d, "warnings", args)
	if err != nil {
		return err
	}
	defer done()
	roll, err := d.report.Warnings(ctx)
	if err != nil {
		return err
	}
	rows := make([][]string, 0, len(roll.Lines))
	for _, one := range roll.Severe() {
		rows = append(rows, []string{
			one.WarningID, one.EventID, one.CountyID, model.Level(one.Level).Name(),
			one.IssuedAt, one.UntilAt, fmt.Sprint(one.Hours) + "小时",
			yesNo(one.Backed),
		})
	}
	fmt.Fprintln(out, model.Table([]string{
		"预警", "事件", "区县", "级别", "发布", "截至", "时长", "有报",
	}, rows))
	fmt.Fprintf(out, "在效 %d 条（共 %d 条），撤销 %d 条，有报 %d 条，空响 %d 条\n",
		roll.Live, roll.Warnings, roll.Lifted, roll.Backed, roll.Empty)
	fmt.Fprintf(out, "命中率 %s\n", model.Percent(roll.HitPermille))
	levels := make([][]string, 0, len(roll.ByLevel))
	for _, one := range roll.ByLevel {
		levels = append(levels, []string{one.Name, fmt.Sprint(one.N), fmt.Sprint(one.Live)})
	}
	fmt.Fprintln(out, model.Table([]string{"级别", "条数", "在效"}, levels))
	for _, one := range roll.Unbacked() {
		fmt.Fprintf(out, "空响 %s %s %s\n", one.WarningID, one.CountyID,
			model.Level(one.Level).Name())
	}
	return nil
}

// shelters prints the shelter book.
func shelters(d deps, args []string, out *os.File) error {
	ctx, done, err := parse(d, "shelters", args)
	if err != nil {
		return err
	}
	defer done()
	board, err := d.report.Shelters(ctx)
	if err != nil {
		return err
	}
	rows := make([][]string, 0, len(board.Lines))
	for _, one := range board.Fullest() {
		rows = append(rows, []string{
			one.ShelterID, one.CountyID, one.Name, fmt.Sprint(one.Beds),
			fmt.Sprint(one.Staying), fmt.Sprint(one.Free),
			model.Percent(one.FillPermille), yesNo(one.Tight),
		})
	}
	fmt.Fprintln(out, model.Table([]string{
		"安置点", "区县", "名称", "床位", "在住", "余位", "占用率", "紧张",
	}, rows))
	fmt.Fprintf(out, "共 %d 处（在用 %d 处），床位 %d 张，在住 %d 人，余位 %d，占用率 %s，紧张 %d 处\n",
		board.Shelters, board.Open, board.Beds, board.Staying, board.Free,
		model.Percent(board.FillPermille), board.Tight)
	return nil
}

// gaps prints the bed shortfall board.
func gaps(d deps, args []string, out *os.File) error {
	ctx, done, err := parse(d, "gaps", args)
	if err != nil {
		return err
	}
	defer done()
	rows, err := d.report.Gaps(ctx)
	if err != nil {
		return err
	}
	lines := make([][]string, 0, len(rows))
	short := 0
	for _, one := range rows {
		if !one.Covered {
			short++
		}
		lines = append(lines, []string{
			one.CountyID, one.Name, fmt.Sprint(one.Moved), fmt.Sprint(one.Beds),
			fmt.Sprint(one.Staying), fmt.Sprint(one.Short), yesNo(one.Covered),
		})
	}
	fmt.Fprintln(out, model.Table([]string{
		"区县", "名称", "转移", "床位", "在住", "缺口", "够用",
	}, lines))
	fmt.Fprintf(out, "共 %d 个区县，床位不足 %d 个\n", len(rows), short)
	return nil
}

// checks prints the survey book.
func checks(d deps, args []string, out *os.File) error {
	ctx, done, err := parse(d, "checks", args)
	if err != nil {
		return err
	}
	defer done()
	board, err := d.report.Surveys(ctx)
	if err != nil {
		return err
	}
	rows := make([][]string, 0, len(board.Lines))
	for _, one := range board.Lines {
		id := one.SurveyID
		if id == "" {
			id = "-"
		}
		when := one.CheckedAt
		if when == "" {
			when = "-"
		}
		who := one.Actor
		if who == "" {
			who = "-"
		}
		note := one.Note
		if note == "" {
			note = "-"
		}
		rows = append(rows, []string{
			one.CountyID, one.Name, one.StateName, id, when, who,
			fmt.Sprint(one.Households), note,
		})
	}
	fmt.Fprintln(out, model.Table([]string{
		"区县", "名称", "状态", "单号", "核查时间", "核查人", "受灾户", "备注",
	}, rows))
	fmt.Fprintf(out, "共 %d 个区县，已核查 %d 个（有灾情 %d，无灾情 %d），未核查 %d 个\n",
		board.Counties, board.Checked, board.Hit, board.Clear, board.Unvisited)
	fmt.Fprintf(out, "核查覆盖率 %s，受灾户合计 %d 户\n",
		model.Percent(board.CoverPermille), board.Households)
	for _, one := range board.Missing() {
		fmt.Fprintf(out, "未核查 %s %s\n", one.CountyID, one.Name)
	}
	return nil
}

// sweep prints the county-by-county sweep.
func sweep(d deps, args []string, out *os.File) error {
	ctx, done, err := parse(d, "sweep", args)
	if err != nil {
		return err
	}
	defer done()
	one, err := d.report.Sweep(ctx)
	if err != nil {
		return err
	}
	rows := make([][]string, 0, len(one.Pieces))
	for _, piece := range one.Pieces {
		rows = append(rows, []string{
			piece.CountyID, piece.Name, fmt.Sprint(piece.Reports),
			fmt.Sprint(piece.Affected), fmt.Sprint(piece.Moved), fmt.Sprint(piece.Toll),
			model.WanYuan(piece.LossYuan), fmt.Sprint(piece.Warnings),
			yesNo(piece.Live), yesNo(piece.Checked), yesNo(piece.Quiet),
		})
	}
	fmt.Fprintln(out, model.Table([]string{
		"区县", "名称", "上报", "受灾", "转移", "死失", "损失", "预警", "在效", "已核查", "无报",
	}, rows))
	fmt.Fprintf(out, "共 %d 个区县，有报 %d 个，无报 %d 个，每片都报到 %s\n",
		one.Counties, one.Reporting, one.Quiet, yesNo(one.Named))
	fmt.Fprintf(out, "合计上报 %d 条，受灾 %d 人，转移 %d 人，死亡失踪 %d 人，损失 %s\n",
		one.Reports, one.Affected, one.Moved, one.Toll, model.WanYuan(one.LossYuan))
	for _, piece := range one.Unchecked() {
		fmt.Fprintf(out, "无报且未核查 %s %s\n", piece.CountyID, piece.Name)
	}
	return nil
}

// audit prints the board of reports that do not fit.
func audit(d deps, args []string, out *os.File) error {
	ctx, done, err := parse(d, "audit", args)
	if err != nil {
		return err
	}
	defer done()
	one, err := d.report.Audit(ctx)
	if err != nil {
		return err
	}
	rows := make([][]string, 0, len(one.Refusals))
	for _, bad := range one.Refusals {
		rows = append(rows, []string{
			bad.ReportID, bad.EventID, bad.CountyID, bad.Code,
			fmt.Sprint(bad.Depth), bad.Why,
		})
	}
	fmt.Fprintln(out, model.Table([]string{
		"单号", "事件", "区县", "类别", "链长", "原因",
	}, rows))
	fmt.Fprintf(out, "看了 %d 条上报，合规 %d 条，不合规 %d 条、%d 类\n",
		one.Reports, one.Fit, len(one.Refusals), one.Kinds)
	parts := make([]string, 0, len(one.ByCode))
	for _, count := range one.ByCode {
		parts = append(parts, fmt.Sprintf("%s %d", count.Code, count.N))
	}
	if len(parts) > 0 {
		fmt.Fprintf(out, "按类别 %s\n", strings.Join(parts, "，"))
	}
	return nil
}

// card prints one county's card.
func card(d deps, args []string, out *os.File) error {
	set, county, event, days := flags("card")
	if err := set.Parse(args); err != nil {
		return errs.Wrap(err, errs.CodeBadRequest, "reading the arguments of card")
	}
	if *county == "" {
		return errs.New(errs.CodeBadRequest, "card needs -county")
	}
	if *days < 1 {
		return errs.New(errs.CodeBadRequest, "-days %d", *days)
	}
	span := scope.Back(d.store.Now(), *days)
	ctx, done, err := scope.Of(context.Background(), "", *event, span, "cli", true)
	if err != nil {
		return err
	}
	defer done()
	one, err := d.report.Card(ctx, *county)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "区县 %s %s，常住 %d 人，耕地 %s\n",
		one.CountyID, one.Name, one.People, model.Hectares(one.Farmland))
	fmt.Fprintf(out, "上报 %d 条，受灾 %d 人（占常住 %s），转移 %d 人\n",
		one.Sum.Reports, one.Sum.Affected, model.Percent(one.ReachPermille), one.Sum.Moved)
	fmt.Fprintf(out, "死亡 %d 人，失踪 %d 人，倒房 %d 间\n",
		one.Sum.Dead, one.Sum.Missing, one.Sum.HousesDown)
	fmt.Fprintf(out, "农作物受灾 %s（占耕地 %s），直接经济损失 %s\n",
		model.Hectares(one.Sum.CropArea), model.Percent(one.CropPermille),
		model.WanYuan(one.Sum.LossYuan))
	fmt.Fprintf(out, "人均损失 %s元，单条均损 %s\n",
		fmt.Sprint(one.Sum.PerAffected()), model.WanYuan(one.Sum.PerReport()))
	state := "未核查"
	if one.Checked {
		state = "已核查"
	}
	fmt.Fprintf(out, "核查 %s，受灾户 %d 户\n", state, one.Households)
	if one.Note != "" {
		fmt.Fprintf(out, "备注 %s\n", one.Note)
	}
	return nil
}

// fold prints one event's folded summary.
func fold(d deps, args []string, out *os.File) error {
	set, county, event, days := flags("fold")
	if err := set.Parse(args); err != nil {
		return errs.Wrap(err, errs.CodeBadRequest, "reading the arguments of fold")
	}
	if *event == "" {
		return errs.New(errs.CodeBadRequest, "fold needs -event")
	}
	if *days < 1 {
		return errs.New(errs.CodeBadRequest, "-days %d", *days)
	}
	span := scope.Back(d.store.Now(), *days)
	ctx, done, err := scope.Of(context.Background(), *county, "", span, "cli", true)
	if err != nil {
		return err
	}
	defer done()
	sum, err := d.report.Fold(ctx, *event)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "事件 %s 折算 %d 条上报，覆盖 %d 个区县\n",
		*event, sum.Reports, sum.Counties)
	fmt.Fprintf(out, "受灾 %d 人，转移 %d 人，死亡 %d 人，失踪 %d 人，倒房 %d 间\n",
		sum.Affected, sum.Moved, sum.Dead, sum.Missing, sum.HousesDown)
	fmt.Fprintf(out, "农作物受灾 %s，直接经济损失 %s\n",
		model.Hectares(sum.CropArea), model.WanYuan(sum.LossYuan))
	return nil
}

// roll prints one card per county.
func roll(d deps, args []string, out *os.File) error {
	ctx, done, err := parse(d, "roll", args)
	if err != nil {
		return err
	}
	defer done()
	one, err := d.report.Roll(ctx)
	if err != nil {
		return err
	}
	rows := make([][]string, 0, len(one.Lines))
	for _, line := range one.Lines {
		rows = append(rows, []string{
			line.CountyID, line.Name, line.State, fmt.Sprint(line.Reports),
			fmt.Sprint(line.Affected), model.WanYuan(line.LossYuan),
		})
	}
	fmt.Fprintln(out, model.Table([]string{
		"区县", "名称", "核查", "上报", "受灾", "损失",
	}, rows))
	fmt.Fprintf(out, "出卡 %d 个区县，合计 %s\n", one.Counties, model.WanYuan(one.LossYuan))
	return nil
}

// work prints what the work board has to say after a full pass.
func work(d deps, args []string, out *os.File) error {
	ctx, done, err := parse(d, "work", args)
	if err != nil {
		return err
	}
	defer done()
	if _, err := d.report.Overview(ctx); err != nil {
		return err
	}
	if _, err := d.report.Sweep(ctx); err != nil {
		return err
	}
	one := d.report.Work()
	fmt.Fprintf(out, "开工 %d 件，收工 %d 件，在办 %d 件，峰值 %d 件，上限 %d 件\n",
		one.Begun, one.Done, one.Live, one.Peak, one.Limit)
	fmt.Fprintf(out, "空闲 %s，收支平衡 %s\n", yesNo(one.Idle), yesNo(one.Balanced))
	if one.Longest != "" {
		fmt.Fprintf(out, "最久 %s，%d 拍\n", one.Longest, one.LongestTicks)
	} else {
		fmt.Fprintln(out, "最久 无")
	}
	if len(one.Open) == 0 {
		fmt.Fprintln(out, "未收工 无")
		return nil
	}
	rows := make([][]string, 0, len(one.Open))
	for _, span := range one.Open {
		rows = append(rows, []string{
			fmt.Sprint(span.Order), span.What, fmt.Sprint(span.Begun),
		})
	}
	fmt.Fprintln(out, model.Table([]string{"序", "作业", "开工拍"}, rows))
	fmt.Fprintf(out, "未收工 %d 件\n", len(one.Open))
	return nil
}

// supplies prints the relief material list and what it would take to cover
// everybody who was moved out.
func supplies(d deps, args []string, out *os.File) error {
	ctx, done, err := parse(d, "supplies", args)
	if err != nil {
		return err
	}
	defer done()
	terms, err := scope.Read(ctx)
	if err != nil {
		return err
	}
	moved := 0
	for _, one := range d.store.ListReports(store.ReportFilter{
		EventID:  terms.EventID,
		CountyID: terms.CountyID,
		From:     terms.Span.From,
		To:       terms.Span.To,
	}) {
		moved += one.Moved
	}
	sent := map[string]int{}
	for _, one := range d.store.ListMoves(terms.CountyID) {
		sent[one.SupplyID] += one.Count
	}
	rows := make([][]string, 0)
	short := 0
	for _, one := range d.store.ListSupplies() {
		need := one.PerHead * moved
		gap := need - sent[one.ID]
		if gap < 0 {
			gap = 0
		}
		if gap > 0 {
			short++
		}
		rows = append(rows, []string{
			one.ID, one.Name, one.Unit, fmt.Sprint(one.Stock),
			fmt.Sprint(one.PerHead), fmt.Sprint(need), fmt.Sprint(sent[one.ID]),
			fmt.Sprint(gap), yesNo(gap == 0),
		})
	}
	fmt.Fprintln(out, model.Table([]string{
		"编号", "名称", "单位", "库存", "人均", "需求", "已发", "缺口", "够用",
	}, rows))
	fmt.Fprintf(out, "转移 %d 人，%d 种物资有缺口\n", moved, short)
	return nil
}

// serve puts the ledger behind HTTP.
func serve(args []string) error {
	set := flag.NewFlagSet("serve", flag.ContinueOnError)
	set.SetOutput(os.Stderr)
	addr := set.String("addr", defaultAddr, "监听地址")
	if err := set.Parse(args); err != nil {
		return errs.Wrap(err, errs.CodeBadRequest, "reading the arguments of serve")
	}
	d, err := build()
	if err != nil {
		return err
	}
	server := api.New(api.Deps{
		Store:   d.store,
		Report:  d.report,
		Survey:  d.survey,
		Shelter: d.shelter,
		Now:     d.store.Now,
	})
	fmt.Printf("zaiqing listening on %s\n", *addr)
	srv := &http.Server{
		Addr:              *addr,
		Handler:           server,
		ReadHeaderTimeout: 5 * time.Second,
	}
	if err := srv.ListenAndServe(); err != nil {
		return errs.Wrap(err, errs.CodeInternal, "serving on %s", *addr)
	}
	return nil
}

// yesNo prints a truth as the ledger prints it.
func yesNo(v bool) string {
	if v {
		return "是"
	}
	return "否"
}
