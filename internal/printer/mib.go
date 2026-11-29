package printer

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

const mib = "1.3.6.1.2.1.43."

var printerColumns = []string{mib + "8.2.1.10", mib + "8.2.1.18", mib + "11.1.1.5", mib + "11.1.1.6", mib + "11.1.1.8", mib + "11.1.1.9", mib + "18.1.1.7"}

func decodeMIB(c map[string]map[string]string) []string {
	out := []string{}
	for k, s := range c[printerColumns[0]] {
		v, e := strconv.Atoi(s)
		if e != nil || v < 0 {
			continue
		}
		name := c[printerColumns[1]][k]
		if name == "" {
			name = k
		}
		out = append(out, fmt.Sprintf("纸盒 %s · 余量读数 %d（设备单位）", name, v))
	}
	for k, s := range c[printerColumns[5]] {
		val, e := strconv.Atoi(s)
		max, me := strconv.Atoi(c[printerColumns[4]][k])
		if e != nil || val < 0 {
			continue
		}
		name := strings.TrimSpace(c[printerColumns[3]][k])
		if name == "" {
			name = "耗材 " + k
		}
		if c[printerColumns[2]][k] == "3" {
			name = "碳粉 " + name
		}
		if me == nil && max > 0 && val <= max {
			out = append(out, fmt.Sprintf("%s · %.0f%%", name, 100*float64(val)/float64(max)))
		} else {
			out = append(out, fmt.Sprintf("%s · 余量读数 %d（设备单位）", name, val))
		}
	}
	for _, v := range c[printerColumns[6]] {
		if v == "8" {
			out = append(out, "设备正在报卡纸，请查看面板指示的位置")
			break
		}
	}
	sort.Strings(out)
	return out
}
