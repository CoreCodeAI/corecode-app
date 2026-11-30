package service

import (
	"encoding/csv"
	"fmt"
	"math"
	"os"
	"strconv"
	"testing"
	"time"
)

// TestDemandBacktest replays the smart forecast over hourly use exported from
// production and prints its error by horizon and by the Beijing weekday the
// forecast was made on, then the next week's forecast made at noon each day.
// Skipped without DEMAND_BACKTEST_CSV, a file of created_at,quota rows, one
// per hour with Claude use:
//
//	printf "select created_at, sum(quota) as quota from quota_data where model_name like 'claude-%%' group by created_at order by created_at;\n" |
//	  scripts/relay-sql.sh newapi --csv > hourly.csv   # from corecode-infra
//	DEMAND_BACKTEST_CSV=hourly.csv go test ./service -run TestDemandBacktest -v
//
// DEMAND_BACKTEST_FROM, a unix second, drops earlier origins; origins start
// two weeks after the first use either way.
func TestDemandBacktest(t *testing.T) {
	path := os.Getenv("DEMAND_BACKTEST_CSV")
	if path == "" {
		t.Skip("DEMAND_BACKTEST_CSV not set")
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(file).ReadAll()
	file.Close()
	if err != nil {
		t.Fatal(err)
	}
	used := map[int64]float64{}
	var first, last int64
	for _, row := range rows[1:] {
		at, _ := strconv.ParseInt(row[0], 10, 64)
		quota, _ := strconv.ParseFloat(row[1], 64)
		if quota <= 0 {
			continue
		}
		used[at] = quota
		if first == 0 || at < first {
			first = at
		}
		last = max(last, at)
	}
	// The latest hour may still be filling.
	end := last
	from, _ := strconv.ParseInt(os.Getenv("DEMAND_BACKTEST_FROM"), 10, 64)
	beijing := time.FixedZone("CST", 8*3600)

	type tally struct {
		n          int
		abs, bias  float64
		byDay      [7]float64
		byDayCount [7]int
	}
	horizons := []int{24, 72, 168}
	tallies := make([]tally, len(horizons))
	var noon []string
	for origin := max(from, first+14*86400); origin < end; origin += 3600 {
		history := origin - demandHistory*3600
		series := make([]float64, demandHistory)
		for i := range series {
			series[i] = used[history+int64(i)*3600]
		}
		demand := outlookDemand{burn: mean(series[len(series)-24:]), profile: buildDemandProfile(series, history)}
		smart := demand.models(origin * 1000)[4]
		total := func(hours int) (forecast, actual float64) {
			for k := range hours {
				at := origin + int64(k)*3600
				forecast += smart.rate(at * 1000)
				actual += used[at]
			}
			return forecast, actual
		}
		day := time.Unix(origin, 0).In(beijing).Weekday()
		for h, horizon := range horizons {
			if origin+int64(horizon)*3600 > end {
				continue
			}
			forecast, actual := total(horizon)
			if forecast <= 0 || actual <= 0 {
				continue
			}
			e := math.Log(actual / forecast)
			tl := &tallies[h]
			tl.n++
			tl.abs += math.Abs(e)
			tl.bias += e
			tl.byDay[day] += e
			tl.byDayCount[day]++
		}
		if (origin+8*3600)%86400 == 12*3600 {
			forecast, actual := total(168)
			line := fmt.Sprintf("%s next 7 days %8.0f", time.Unix(origin, 0).In(beijing).Format("01-02 Mon"), forecast/5e5)
			if origin+168*3600 <= end {
				line += fmt.Sprintf(", used %8.0f", actual/5e5)
			}
			noon = append(noon, line)
		}
	}
	for h, horizon := range horizons {
		tl := tallies[h]
		if tl.n == 0 {
			continue
		}
		line := fmt.Sprintf("%3dh n=%d MALE=%.3f bias=%+.3f |", horizon, tl.n, tl.abs/float64(tl.n), tl.bias/float64(tl.n))
		lo, hi := math.Inf(1), math.Inf(-1)
		for d := range 7 {
			if tl.byDayCount[d] == 0 {
				continue
			}
			b := tl.byDay[d] / float64(tl.byDayCount[d])
			lo, hi = min(lo, b), max(hi, b)
			line += fmt.Sprintf(" %s %+.2f", time.Weekday(d).String()[:3], b)
		}
		t.Log(line + fmt.Sprintf(" | weekday spread %.3f", hi-lo))
	}
	for _, line := range noon {
		t.Log(line)
	}
}
