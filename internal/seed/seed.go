// Package seed builds the demonstration ledger, so every subcommand and every
// route has something to show without anybody preparing data.
//
// Everything is pinned to one instant, so the numbers are the same on every run.
package seed

import (
	"time"

	"zaiqing/internal/model"
	"zaiqing/internal/store"
)

// Now is the instant the demonstration ledger is pinned to.
func Now() time.Time {
	return model.At(2026, time.August, 16, 18, 0)
}

// at builds an instant in August 2026.
func at(day, hour, minute int) time.Time {
	return model.At(2026, time.August, day, hour, minute)
}

// day builds midnight of a day in 2026.
func day(month time.Month, d int) time.Time {
	return model.Day(2026, month, d)
}

// Load builds the demonstration ledger.
func Load() (*store.Store, error) {
	st := store.New(Now())

	for _, one := range []model.County{
		{ID: "C-101", Name: "临江县", Prefecture: "东川", People: 428000, Farmland: 316000, Hilly: false},
		{ID: "C-102", Name: "白沙县", Prefecture: "东川", People: 262000, Farmland: 194000, Hilly: false},
		{ID: "C-103", Name: "云岭县", Prefecture: "东川", People: 173000, Farmland: 88000, Hilly: true},
		{ID: "C-104", Name: "石门县", Prefecture: "东川", People: 96000, Farmland: 42000, Hilly: true},
		{ID: "C-201", Name: "海丰县", Prefecture: "南屏", People: 511000, Farmland: 228000, Hilly: false},
		{ID: "C-202", Name: "潮安县", Prefecture: "南屏", People: 344000, Farmland: 156000, Hilly: false},
		{ID: "C-203", Name: "青屏县", Prefecture: "南屏", People: 208000, Farmland: 74000, Hilly: true},
		{ID: "C-301", Name: "陇右县", Prefecture: "北原", People: 145000, Farmland: 402000, Hilly: false},
		{ID: "C-302", Name: "长塬县", Prefecture: "北原", People: 118000, Farmland: 356000, Hilly: false},
		{ID: "C-303", Name: "黑石县", Prefecture: "北原", People: 67000, Farmland: 121000, Hilly: true},
		{ID: "C-304", Name: "沙湾县", Prefecture: "北原", People: 82000, Farmland: 173000, Hilly: false},
		{ID: "C-401", Name: "松溪县", Prefecture: "西岭", People: 89000, Farmland: 51000, Hilly: true},
		{ID: "C-402", Name: "岩坪县", Prefecture: "西岭", People: 54000, Farmland: 29000, Hilly: true},
		{ID: "C-403", Name: "河湾县", Prefecture: "西岭", People: 46000, Farmland: 24000, Hilly: true},
	} {
		if err := st.PutCounty(one); err != nil {
			return nil, err
		}
	}

	for _, one := range []model.Event{
		{
			ID: "E-2601", Hazard: model.HazardFlood, Name: "东川八月洪涝",
			OnsetAt:  at(9, 6, 0),
			Counties: []string{"C-101", "C-102", "C-103", "C-104"},
		},
		{
			ID: "E-2602", Hazard: model.HazardTyphoon, Name: "台风“海棠”",
			OnsetAt:  at(11, 20, 0),
			Counties: []string{"C-201", "C-202", "C-203"},
		},
		{
			ID: "E-2603", Hazard: model.HazardLandslide, Name: "云岭滑坡",
			OnsetAt:  at(12, 3, 30),
			Counties: []string{"C-103", "C-401"},
		},
		{
			ID: "E-2604", Hazard: model.HazardHail, Name: "北原冰雹",
			OnsetAt: at(13, 15, 0), ClosedAt: at(15, 9, 0),
			Counties: []string{"C-301", "C-302"},
		},
		{
			ID: "E-2605", Hazard: model.HazardQuake, Name: "岩坪4.6级地震",
			OnsetAt:  at(15, 4, 12),
			Counties: []string{"C-402", "C-401"},
		},
		{
			ID: "E-2606", Hazard: model.HazardDrought, Name: "北原夏旱",
			OnsetAt:  day(time.July, 20),
			Counties: []string{"C-301", "C-302", "C-303"},
		},
		{
			ID: "E-2607", Hazard: model.HazardFlood, Name: "白沙七月洪涝",
			OnsetAt: day(time.July, 24), ClosedAt: day(time.August, 2),
			Counties: []string{"C-102"},
		},
	} {
		if err := st.PutEvent(one); err != nil {
			return nil, err
		}
	}

	for _, one := range []model.Report{
		// E-2601, the flood in 东川.
		{ID: "R-0001", EventID: "E-2601", CountyID: "C-101", FiledAt: at(9, 14, 20), Actor: "临江应急",
			Affected: 38600, Moved: 9200, Dead: 3, Missing: 1, HousesDown: 214,
			CropArea: 41200, LossYuan: 62480000},
		{ID: "R-0002", EventID: "E-2601", CountyID: "C-101", FiledAt: at(10, 9, 10), Actor: "临江应急",
			Affected: 12400, Moved: 2600, Dead: 1, Missing: 0, HousesDown: 66,
			CropArea: 13800, LossYuan: 19260000},
		{ID: "R-0003", EventID: "E-2601", CountyID: "C-102", FiledAt: at(9, 17, 45), Actor: "白沙应急",
			Affected: 21500, Moved: 5100, Dead: 0, Missing: 2, HousesDown: 128,
			CropArea: 26400, LossYuan: 33150000},
		{ID: "R-0004", EventID: "E-2601", CountyID: "C-103", FiledAt: at(10, 11, 5), Actor: "云岭应急",
			Affected: 9800, Moved: 3400, Dead: 2, Missing: 0, HousesDown: 91,
			CropArea: 8600, LossYuan: 14720000},
		{ID: "R-0005", EventID: "E-2601", CountyID: "C-104", FiledAt: at(11, 8, 30), Actor: "石门应急",
			Affected: 4200, Moved: 1150, Dead: 0, Missing: 0, HousesDown: 33,
			CropArea: 3900, LossYuan: 5180000},

		// E-2602, the typhoon in 南屏.
		{ID: "R-0006", EventID: "E-2602", CountyID: "C-201", FiledAt: at(12, 7, 40), Actor: "海丰应急",
			Affected: 54800, Moved: 16300, Dead: 4, Missing: 1, HousesDown: 302,
			CropArea: 38700, LossYuan: 91640000},
		{ID: "R-0007", EventID: "E-2602", CountyID: "C-202", FiledAt: at(12, 10, 15), Actor: "潮安应急",
			Affected: 29300, Moved: 8700, Dead: 1, Missing: 0, HousesDown: 176,
			CropArea: 22100, LossYuan: 44280000},
		{ID: "R-0008", EventID: "E-2602", CountyID: "C-203", FiledAt: at(13, 9, 0), Actor: "青屏应急",
			Affected: 11700, Moved: 3900, Dead: 0, Missing: 1, HousesDown: 74,
			CropArea: 9300, LossYuan: 16510000},
		{ID: "R-0009", EventID: "E-2602", CountyID: "C-201", FiledAt: at(14, 16, 30), Actor: "海丰应急",
			Affected: 8100, Moved: 1900, Dead: 0, Missing: 0, HousesDown: 41,
			CropArea: 6200, LossYuan: 11380000},

		// E-2603, the landslide.
		{ID: "R-0010", EventID: "E-2603", CountyID: "C-103", FiledAt: at(12, 8, 50), Actor: "云岭应急",
			Affected: 1600, Moved: 780, Dead: 6, Missing: 3, HousesDown: 58,
			CropArea: 1100, LossYuan: 8940000},
		{ID: "R-0011", EventID: "E-2603", CountyID: "C-401", FiledAt: at(13, 11, 20), Actor: "松溪应急",
			Affected: 900, Moved: 420, Dead: 1, Missing: 0, HousesDown: 22,
			CropArea: 700, LossYuan: 3260000},

		// E-2604, the hail, now closed out.
		{ID: "R-0012", EventID: "E-2604", CountyID: "C-301", FiledAt: at(13, 19, 0), Actor: "陇右应急",
			Affected: 7400, Moved: 0, Dead: 0, Missing: 0, HousesDown: 12,
			CropArea: 96400, LossYuan: 28710000},
		{ID: "R-0013", EventID: "E-2604", CountyID: "C-302", FiledAt: at(14, 10, 40), Actor: "长塬应急",
			Affected: 5100, Moved: 0, Dead: 0, Missing: 0, HousesDown: 8,
			CropArea: 71800, LossYuan: 21460000},

		// E-2605, the quake.
		{ID: "R-0014", EventID: "E-2605", CountyID: "C-402", FiledAt: at(15, 6, 5), Actor: "岩坪应急",
			Affected: 12800, Moved: 4600, Dead: 2, Missing: 1, HousesDown: 187,
			CropArea: 2400, LossYuan: 24930000},
		{ID: "R-0015", EventID: "E-2605", CountyID: "C-401", FiledAt: at(15, 13, 25), Actor: "松溪应急",
			Affected: 3300, Moved: 900, Dead: 0, Missing: 0, HousesDown: 46,
			CropArea: 800, LossYuan: 6120000},

		// E-2606, the drought. The last of these came in far too late, on purpose.
		{ID: "R-0016", EventID: "E-2606", CountyID: "C-301", FiledAt: day(time.July, 26), Actor: "陇右应急",
			Affected: 18600, Moved: 0, Dead: 0, Missing: 0, HousesDown: 0,
			CropArea: 158000, LossYuan: 34180000},
		{ID: "R-0017", EventID: "E-2606", CountyID: "C-302", FiledAt: day(time.July, 28), Actor: "长塬应急",
			Affected: 14200, Moved: 0, Dead: 0, Missing: 0, HousesDown: 0,
			CropArea: 132000, LossYuan: 27640000},
		{ID: "R-0018", EventID: "E-2606", CountyID: "C-303", FiledAt: at(14, 9, 30), Actor: "黑石应急",
			Affected: 6800, Moved: 0, Dead: 0, Missing: 0, HousesDown: 0,
			CropArea: 58000, LossYuan: 11920000},

		// E-2607, closed out in early August.
		{ID: "R-0019", EventID: "E-2607", CountyID: "C-102", FiledAt: day(time.July, 27), Actor: "白沙应急",
			Affected: 8600, Moved: 2100, Dead: 0, Missing: 0, HousesDown: 47,
			CropArea: 11200, LossYuan: 13480000},
	} {
		if err := st.PutReport(one); err != nil {
			return nil, err
		}
	}

	for _, one := range []model.Warning{
		{ID: "W-0001", EventID: "E-2601", CountyID: "C-101", Level: model.LevelOrange,
			IssuedAt: at(9, 4, 0), UntilAt: at(11, 4, 0)},
		{ID: "W-0002", EventID: "E-2601", CountyID: "C-102", Level: model.LevelYellow,
			IssuedAt: at(9, 4, 0), UntilAt: at(11, 4, 0)},
		{ID: "W-0003", EventID: "E-2601", CountyID: "C-104", Level: model.LevelBlue,
			IssuedAt: at(9, 5, 30), UntilAt: at(10, 5, 30)},
		{ID: "W-0004", EventID: "E-2602", CountyID: "C-201", Level: model.LevelRed,
			IssuedAt: at(11, 18, 0), UntilAt: at(17, 18, 0)},
		{ID: "W-0005", EventID: "E-2602", CountyID: "C-202", Level: model.LevelOrange,
			IssuedAt: at(11, 18, 0), UntilAt: at(17, 6, 0)},
		{ID: "W-0006", EventID: "E-2602", CountyID: "C-203", Level: model.LevelYellow,
			IssuedAt: at(11, 19, 0), UntilAt: at(16, 19, 0)},
		{ID: "W-0007", EventID: "E-2603", CountyID: "C-103", Level: model.LevelRed,
			IssuedAt: at(12, 2, 0), UntilAt: at(18, 2, 0)},
		{ID: "W-0008", EventID: "E-2603", CountyID: "C-401", Level: model.LevelOrange,
			IssuedAt: at(12, 2, 0), UntilAt: at(15, 2, 0), Lifted: true},
		{ID: "W-0009", EventID: "E-2604", CountyID: "C-301", Level: model.LevelYellow,
			IssuedAt: at(13, 12, 0), UntilAt: at(14, 12, 0)},
		{ID: "W-0010", EventID: "E-2604", CountyID: "C-302", Level: model.LevelBlue,
			IssuedAt: at(13, 12, 0), UntilAt: at(14, 12, 0)},
		{ID: "W-0011", EventID: "E-2605", CountyID: "C-402", Level: model.LevelOrange,
			IssuedAt: at(15, 5, 0), UntilAt: at(19, 5, 0)},
		{ID: "W-0012", EventID: "E-2606", CountyID: "C-303", Level: model.LevelBlue,
			IssuedAt: at(10, 8, 0), UntilAt: at(13, 8, 0)},
		{ID: "W-0013", EventID: "E-2602", CountyID: "C-202", Level: model.LevelBlue,
			IssuedAt: at(10, 6, 0), UntilAt: at(11, 6, 0)},
	} {
		if err := st.PutWarning(one); err != nil {
			return nil, err
		}
	}

	for _, one := range []model.Shelter{
		{ID: "S-0001", CountyID: "C-101", Name: "临江一中", Beds: 4200, Staying: 3980,
			OpenedAt: at(9, 8, 0)},
		{ID: "S-0002", CountyID: "C-101", Name: "临江体育馆", Beds: 6000, Staying: 4120,
			OpenedAt: at(9, 9, 0)},
		{ID: "S-0003", CountyID: "C-102", Name: "白沙职校", Beds: 3000, Staying: 2880,
			OpenedAt: at(9, 12, 0)},
		{ID: "S-0004", CountyID: "C-103", Name: "云岭小学", Beds: 1200, Staying: 1140,
			OpenedAt: at(10, 7, 0)},
		{ID: "S-0005", CountyID: "C-104", Name: "石门文化站", Beds: 800, Staying: 260,
			OpenedAt: at(11, 6, 0)},
		{ID: "S-0006", CountyID: "C-201", Name: "海丰会展中心", Beds: 9000, Staying: 8460,
			OpenedAt: at(12, 4, 0)},
		{ID: "S-0007", CountyID: "C-201", Name: "海丰三中", Beds: 3500, Staying: 3010,
			OpenedAt: at(12, 5, 0)},
		{ID: "S-0008", CountyID: "C-202", Name: "潮安体育场", Beds: 5000, Staying: 4300,
			OpenedAt: at(12, 6, 0)},
		{ID: "S-0009", CountyID: "C-203", Name: "青屏中学", Beds: 2400, Staying: 1880,
			OpenedAt: at(13, 7, 0)},
		{ID: "S-0010", CountyID: "C-401", Name: "松溪村委", Beds: 600, Staying: 420,
			OpenedAt: at(13, 9, 0)},
		{ID: "S-0011", CountyID: "C-402", Name: "岩坪广场帐篷区", Beds: 2600, Staying: 2540,
			OpenedAt: at(15, 7, 0)},
		{ID: "S-0012", CountyID: "C-102", Name: "白沙旧仓库", Beds: 1000, Staying: 0,
			OpenedAt: day(time.July, 25), Closed: true},
	} {
		if err := st.PutShelter(one); err != nil {
			return nil, err
		}
	}

	for _, one := range []model.Supply{
		{ID: "P-01", Name: "折叠床", Unit: "张", Stock: 18000, PerHead: 1},
		{ID: "P-02", Name: "棉被", Unit: "条", Stock: 24000, PerHead: 1},
		{ID: "P-03", Name: "帐篷", Unit: "顶", Stock: 2600, PerHead: 0},
		{ID: "P-04", Name: "饮用水", Unit: "箱", Stock: 41000, PerHead: 2},
		{ID: "P-05", Name: "方便食品", Unit: "箱", Stock: 33000, PerHead: 2},
		{ID: "P-06", Name: "发电机", Unit: "台", Stock: 180, PerHead: 0},
	} {
		if err := st.PutSupply(one); err != nil {
			return nil, err
		}
	}

	for _, one := range []model.Move{
		{ID: "M-0001", SupplyID: "P-01", CountyID: "C-101", SentAt: at(9, 16, 0), Count: 3600},
		{ID: "M-0002", SupplyID: "P-02", CountyID: "C-101", SentAt: at(9, 16, 0), Count: 4200},
		{ID: "M-0003", SupplyID: "P-04", CountyID: "C-101", SentAt: at(10, 8, 0), Count: 9000},
		{ID: "M-0004", SupplyID: "P-01", CountyID: "C-102", SentAt: at(9, 20, 0), Count: 2400},
		{ID: "M-0005", SupplyID: "P-05", CountyID: "C-102", SentAt: at(10, 9, 0), Count: 4800},
		{ID: "M-0006", SupplyID: "P-01", CountyID: "C-201", SentAt: at(12, 9, 0), Count: 7200},
		{ID: "M-0007", SupplyID: "P-02", CountyID: "C-201", SentAt: at(12, 9, 0), Count: 8400},
		{ID: "M-0008", SupplyID: "P-04", CountyID: "C-201", SentAt: at(12, 14, 0), Count: 14000},
		{ID: "M-0009", SupplyID: "P-03", CountyID: "C-402", SentAt: at(15, 9, 0), Count: 620},
		{ID: "M-0010", SupplyID: "P-06", CountyID: "C-402", SentAt: at(15, 9, 0), Count: 24},
		{ID: "M-0011", SupplyID: "P-05", CountyID: "C-202", SentAt: at(13, 8, 0), Count: 3600},
		{ID: "M-0012", SupplyID: "P-04", CountyID: "C-103", SentAt: at(12, 12, 0), Count: 2200},
	} {
		if err := st.PutMove(one); err != nil {
			return nil, err
		}
	}

	// Surveys: three counties were checked and something was found, two were
	// checked and there was nothing to report, and the rest have not been
	// visited at all.
	for _, one := range []model.Survey{
		{ID: "V-0001", CountyID: "C-103", CheckedAt: at(13, 10, 0), Actor: "省核查组",
			Households: 1240, Note: "山区道路中断，逐村核查"},
		{ID: "V-0002", CountyID: "C-402", CheckedAt: at(16, 8, 30), Actor: "省核查组",
			Households: 3160, Note: "砖木结构受损集中在老城"},
		{ID: "V-0003", CountyID: "C-104", CheckedAt: at(12, 15, 0), Actor: "市核查组",
			Households: 410, Note: "沿河两个乡镇"},
	} {
		if err := st.PutSurvey(one); err != nil {
			return nil, err
		}
	}
	// 沙湾县 was checked and there was nothing to report, so it has a place in the
	// survey book with nothing in it. 河湾县 has not been visited at all, so it has
	// no place. Those two are different answers and the ledger keeps them apart.
	if err := st.MarkChecked("C-304"); err != nil {
		return nil, err
	}

	return st, nil
}
