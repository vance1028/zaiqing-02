package loss_test

import (
	"testing"

	"zaiqing/internal/loss"
	"zaiqing/internal/model"
	"zaiqing/internal/scope"
	"zaiqing/internal/seed"
	"zaiqing/internal/store"
)

// books builds the demonstration ledger, so the numbers checked here are the
// numbers the command line prints.
func books(t *testing.T) *store.Store {
	t.Helper()
	st, err := seed.Load()
	if err != nil {
		t.Fatalf("build the demonstration ledger: %v", err)
	}
	return st
}

// whole is the terms of a query over the whole area and the default stretch.
func whole() scope.Terms {
	return scope.Terms{Span: scope.Back(seed.Now(), 30), Actor: "test", Raw: true}
}

func TestFoldAddsEveryColumnUp(t *testing.T) {
	rows := []model.Report{
		{Affected: 100, Moved: 40, Dead: 2, Missing: 1, HousesDown: 5,
			CropArea: 300, LossYuan: 700},
		{Affected: 50, Moved: 10, Dead: 0, Missing: 3, HousesDown: 2,
			CropArea: 100, LossYuan: 300},
	}
	sum := loss.Fold(rows)
	if sum.Reports != 2 {
		t.Errorf("folding two reports gave %d, want 2", sum.Reports)
	}
	if sum.Affected != 150 || sum.Moved != 50 {
		t.Errorf("the fold reached %d and moved %d, want 150 and 50",
			sum.Affected, sum.Moved)
	}
	if sum.Dead != 2 || sum.Missing != 4 {
		t.Errorf("the fold holds %d dead and %d missing, want 2 and 4",
			sum.Dead, sum.Missing)
	}
	if sum.Toll() != 6 {
		t.Errorf("the toll is %d, want 6", sum.Toll())
	}
	if sum.HousesDown != 7 || sum.CropArea != 400 || sum.LossYuan != 1000 {
		t.Errorf("the fold holds %d house(s), %d are and %d yuan, want 7, 400 and 1000",
			sum.HousesDown, sum.CropArea, sum.LossYuan)
	}
	if got := sum.PerReport(); got != 500 {
		t.Errorf("the loss per report is %d, want 500", got)
	}
	// 1000 yuan over 150 people is 6.67, and the figure is rounded rather than
	// truncated, so it comes back as 7.
	if got := sum.PerAffected(); got != 7 {
		t.Errorf("the loss per person reached is %d, want 7", got)
	}
}

func TestFoldOfNothing(t *testing.T) {
	sum := loss.Fold(nil)
	if sum.Reports != 0 || sum.LossYuan != 0 {
		t.Errorf("folding nothing gave %+v", sum)
	}
	if got := sum.PerReport(); got != 0 {
		t.Errorf("the loss per report of nothing is %d, want 0", got)
	}
	if got := sum.PerAffected(); got != 0 {
		t.Errorf("the loss per person of nothing is %d, want 0", got)
	}
}

func TestOverTheWholeArea(t *testing.T) {
	svc := loss.New(books(t))
	sum := svc.Over(whole())
	if sum.Reports != 19 {
		t.Errorf("the whole area folded %d report(s), want 19", sum.Reports)
	}
	if sum.Counties != 12 {
		t.Errorf("the fold covers %d county(s), want 12", sum.Counties)
	}
	if sum.Affected != 269700 {
		t.Errorf("the fold reached %d people, want 269700", sum.Affected)
	}
	if sum.Moved != 61050 {
		t.Errorf("the fold moved %d people, want 61050", sum.Moved)
	}
	if sum.Toll() != 29 {
		t.Errorf("the toll is %d, want 29", sum.Toll())
	}
	if sum.HousesDown != 1505 {
		t.Errorf("the fold holds %d house(s) down, want 1505", sum.HousesDown)
	}
	if sum.CropArea != 702600 {
		t.Errorf("the fold holds %d are of cropland, want 702600", sum.CropArea)
	}
	if sum.LossYuan != 479240000 {
		t.Errorf("the fold holds %d yuan, want 479240000", sum.LossYuan)
	}
	if got := model.WanYuan(sum.LossYuan); got != "47924.00万元" {
		t.Errorf("the loss prints as %q", got)
	}
}

func TestOverOneCounty(t *testing.T) {
	svc := loss.New(books(t))
	terms := whole()
	terms.CountyID = "C-101"
	sum := svc.Over(terms)
	if sum.Reports != 2 || sum.Counties != 1 {
		t.Errorf("C-101 folded %d report(s) over %d county(s), want 2 and 1",
			sum.Reports, sum.Counties)
	}
	if sum.Affected != 51000 || sum.LossYuan != 81740000 {
		t.Errorf("C-101 reached %d people and lost %d yuan, want 51000 and 81740000",
			sum.Affected, sum.LossYuan)
	}
}

func TestOverOneEvent(t *testing.T) {
	svc := loss.New(books(t))
	terms := whole()
	terms.EventID = "E-2601"
	sum := svc.Over(terms)
	if sum.Reports != 5 || sum.Counties != 4 {
		t.Errorf("E-2601 folded %d report(s) over %d county(s), want 5 and 4",
			sum.Reports, sum.Counties)
	}
	if sum.Affected != 86500 || sum.LossYuan != 134790000 {
		t.Errorf("E-2601 reached %d people and lost %d yuan, want 86500 and 134790000",
			sum.Affected, sum.LossYuan)
	}
	if sum.Dead != 6 || sum.Missing != 3 {
		t.Errorf("E-2601 holds %d dead and %d missing, want 6 and 3", sum.Dead, sum.Missing)
	}
}

func TestByHazardIsWorstFirstAndAddsToAThousand(t *testing.T) {
	svc := loss.New(books(t))
	shares := svc.ByHazard(whole())
	if len(shares) != 6 {
		t.Fatalf("the hazard board holds %d row(s), want 6", len(shares))
	}
	if shares[0].Key != string(model.HazardTyphoon) {
		t.Errorf("the worst hazard is %q, want typhoon: the board is worst first",
			shares[0].Key)
	}
	if shares[0].LossYuan != 163810000 {
		t.Errorf("the typhoon cost %d yuan, want 163810000", shares[0].LossYuan)
	}
	if shares[0].SharePermille != 341 {
		t.Errorf("the typhoon is %d per mille of the loss, want 341",
			shares[0].SharePermille)
	}
	if shares[len(shares)-1].Key != string(model.HazardLandslide) {
		t.Errorf("the mildest hazard is %q, want landslide", shares[len(shares)-1].Key)
	}
	var total int64
	for i, one := range shares {
		total += one.LossYuan
		if i > 0 && shares[i-1].LossYuan < one.LossYuan {
			t.Fatalf("row %d (%d) is milder than row %d (%d): the board is not worst first",
				i-1, shares[i-1].LossYuan, i, one.LossYuan)
		}
	}
	if total != 479240000 {
		t.Errorf("the hazards add up to %d yuan, want 479240000", total)
	}
}

func TestByCountyIsWorstFirst(t *testing.T) {
	svc := loss.New(books(t))
	shares := svc.ByCounty(whole())
	if len(shares) != 12 {
		t.Fatalf("the county board holds %d row(s), want 12: only counties that "+
			"reported are on it", len(shares))
	}
	if shares[0].Key != "C-201" {
		t.Errorf("the worst county is %q, want C-201", shares[0].Key)
	}
	if shares[0].Name != "海丰县" {
		t.Errorf("the worst county is named %q", shares[0].Name)
	}
	if shares[0].LossYuan != 103020000 || shares[0].SharePermille != 214 {
		t.Errorf("C-201 lost %d yuan (%d per mille), want 103020000 and 214",
			shares[0].LossYuan, shares[0].SharePermille)
	}
	if shares[1].Key != "C-101" {
		t.Errorf("the second worst county is %q, want C-101", shares[1].Key)
	}
	if last := shares[len(shares)-1]; last.Key != "C-104" {
		t.Errorf("the mildest reporting county is %q, want C-104", last.Key)
	}
	for i := 1; i < len(shares); i++ {
		if shares[i-1].LossYuan < shares[i].LossYuan {
			t.Fatalf("row %d (%d) is milder than row %d (%d)",
				i-1, shares[i-1].LossYuan, i, shares[i].LossYuan)
		}
	}
}

func TestCountyCard(t *testing.T) {
	svc := loss.New(books(t))
	card, err := svc.CountyCard(whole(), "C-101")
	if err != nil {
		t.Fatalf("the card of C-101: %v", err)
	}
	if card.Name != "临江县" || card.People != 428000 || card.Farmland != 316000 {
		t.Errorf("the card reads %s / %d people / %d are", card.Name, card.People, card.Farmland)
	}
	if card.Sum.Reports != 2 || card.Sum.LossYuan != 81740000 {
		t.Errorf("the card folded %d report(s) and %d yuan, want 2 and 81740000",
			card.Sum.Reports, card.Sum.LossYuan)
	}
	if card.ReachPermille != 119 {
		t.Errorf("the card reached %d per mille of the county, want 119", card.ReachPermille)
	}
	if card.CropPermille != 174 {
		t.Errorf("the card hit %d per mille of the cropland, want 174", card.CropPermille)
	}
	if card.Checked {
		t.Errorf("C-101 is reported checked")
	}
	if card.Households != 0 {
		t.Errorf("C-101's card holds %d household(s), want 0", card.Households)
	}
}

func TestCountyCardOfAQuietCounty(t *testing.T) {
	svc := loss.New(books(t))
	// C-304 was checked and had nothing to report, C-403 nobody has been to. Both
	// filed nothing, and both must still hand back a card.
	for _, id := range []string{"C-304", "C-403"} {
		card, err := svc.CountyCard(whole(), id)
		if err != nil {
			t.Fatalf("the card of %s: %v", id, err)
		}
		if card.Sum.Reports != 0 || card.Sum.LossYuan != 0 {
			t.Errorf("%s folded %d report(s) and %d yuan, want none",
				id, card.Sum.Reports, card.Sum.LossYuan)
		}
		if card.ReachPermille != 0 || card.CropPermille != 0 {
			t.Errorf("%s reached %d and hit %d per mille, want none",
				id, card.ReachPermille, card.CropPermille)
		}
	}
	clear, err := svc.CountyCard(whole(), "C-304")
	if err != nil {
		t.Fatalf("the card of C-304: %v", err)
	}
	if !clear.Checked {
		t.Errorf("C-304 was checked and had nothing to report, and reads as unchecked")
	}
	unvisited, err := svc.CountyCard(whole(), "C-403")
	if err != nil {
		t.Fatalf("the card of C-403: %v", err)
	}
	if unvisited.Checked {
		t.Errorf("C-403 has not been visited and reads as checked")
	}
}

func TestCountyCardRefusals(t *testing.T) {
	svc := loss.New(books(t))
	if _, err := svc.CountyCard(whole(), "C-999"); err == nil {
		t.Errorf("the card of a county that is not on the books came back")
	}
}

func TestHeaviest(t *testing.T) {
	svc := loss.New(books(t))
	top, err := svc.Heaviest(whole(), 3)
	if err != nil {
		t.Fatalf("the three heaviest counties: %v", err)
	}
	want := []string{"C-201", "C-101", "C-301"}
	if len(top) != len(want) {
		t.Fatalf("the three heaviest is %d row(s)", len(top))
	}
	for i := range want {
		if top[i].Key != want[i] {
			t.Fatalf("the three heaviest are %s, %s, %s, want %v",
				top[0].Key, top[1].Key, top[2].Key, want)
		}
	}
	all, err := svc.Heaviest(whole(), 99)
	if err != nil {
		t.Fatalf("asking for more counties than there are: %v", err)
	}
	if len(all) != 12 {
		t.Errorf("asking for 99 gave %d row(s), want 12", len(all))
	}
}
