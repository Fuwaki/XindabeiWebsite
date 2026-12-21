package race

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// All arithmetic is in milliseconds, including the preview's precision boundary.
type adjustment struct {
	Raw                       string
	Driver, Parking, Obstacle bool
	Loops, Crossings          int
}

func (a adjustment) delta() int64 {
	d := 30 * (int64(a.Loops) + int64(a.Crossings))
	if a.Driver {
		d -= 5
	}
	if a.Parking {
		d += 20
	}
	if a.Obstacle {
		d += 40
	}
	return d
}

func (a adjustment) Summary() string {
	if a.Raw == "" {
		return ""
	}
	parts := []string{"原始 " + a.Raw + " 秒"}
	if a.Driver {
		parts = append(parts, "自制驱动 −5")
	}
	if a.Parking {
		parts = append(parts, "停车 +20")
	}
	if a.Loops > 0 {
		parts = append(parts, fmt.Sprintf("漏环岛 %d 次 +%d", a.Loops, a.Loops*30))
	}
	if a.Crossings > 0 {
		parts = append(parts, fmt.Sprintf("十字错误 %d 次 +%d", a.Crossings, a.Crossings*30))
	}
	if a.Obstacle {
		parts = append(parts, "移障 +40")
	}
	return strings.Join(parts, " · ")
}

func xindaScore(track string, f url.Values) (adjustment, string, error) {
	var a adjustment
	fail := func(s string) (adjustment, string, error) { return adjustment{}, "", raceProblem(s) }
	if track != "光电组" && track != "电磁组" && track != "镜头组" {
		return fail("赛道不支持信达杯计分")
	}
	if f.Has("score") || len(f["raw_seconds"]) != 1 {
		return fail("请刷新后提交原始用时")
	}
	a.Raw = strings.TrimSpace(f.Get("raw_seconds"))
	if !raceNumber.MatchString(a.Raw) || strings.HasPrefix(a.Raw, "-") {
		return fail("请输入有效的原始用时，最多保留三位小数")
	}
	whole, frac, _ := strings.Cut(a.Raw, ".")
	raw, _ := strconv.ParseInt(whole+(frac + "000")[:3], 10, 64)
	if raw <= 0 {
		return fail("原始用时必须大于 0 秒")
	}
	for _, k := range []string{"own_driver", "parking_fault", "obstacle_removed", "missed", "wrong", "consent"} {
		if f.Has(k) && (len(f[k]) != 1 || f.Get(k) != "on") {
			return fail("请核对计分选项")
		}
	}
	a.Driver = f.Has("own_driver")
	a.Parking = f.Has("parking_fault")
	a.Obstacle = f.Has("obstacle_removed")
	if a.Driver && track != "光电组" || a.Obstacle && track != "电磁组" {
		return fail("该组别不适用此加减秒项")
	}
	for _, item := range []struct {
		check, key string
		value      *int
	}{
		{"missed", "missed_loops", &a.Loops}, {"wrong", "wrong_crossings", &a.Crossings},
	} {
		if !f.Has(item.check) {
			if f.Has(item.key) {
				return fail("请先勾选对应的判罚项")
			}
			continue
		}
		n, err := strconv.ParseUint(f.Get(item.key), 10, 26)
		if err != nil || n == 0 || len(f[item.key]) != 1 {
			return fail("请为勾选的判罚项填写正整数次数")
		}
		*item.value = int(n)
	}
	final := raw + a.delta()*1000
	if final <= 0 || final > 999999999999 {
		return fail("最终成绩需大于 0 且不超过 999999999.999 秒，请核对用时及判罚")
	}
	return a, fmt.Sprintf("%d.%03d", final/1000, final%1000), nil
}
