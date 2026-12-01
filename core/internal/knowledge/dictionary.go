package knowledge

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"strings"
)

//go:embed switch_manual_zh.json
var commands []byte

//go:embed switch_syslog_zh.json
var logs []byte

type ManualEntry struct {
	ID       string   `json:"id"`
	Vendor   string   `json:"vendor"`
	Title    string   `json:"title"`
	Keywords []string `json:"keywords"`
	Commands []string `json:"commands"`
	Notes    string   `json:"notes"`
}

var catalog = func() []ManualEntry {
	var entries []ManualEntry
	if e := json.Unmarshal(commands, &entries); e != nil {
		panic(e)
	}
	return entries
}()

func SearchManual(vendor, keyword string) []ManualEntry {
	result := []ManualEntry{}
	terms := strings.Fields(strings.ToLower(keyword))
	for _, entry := range catalog {
		if vendor != "" && vendor != entry.Vendor {
			continue
		}
		hay := strings.ToLower(strings.Join([]string{entry.Title, entry.Notes, strings.Join(entry.Keywords, " "), strings.Join(entry.Commands, " ")}, " "))
		ok := true
		for _, q := range terms {
			if !strings.Contains(hay, q) {
				ok = false
				break
			}
		}
		if ok {
			entry.Commands = append([]string(nil), entry.Commands...)
			entry.Keywords = append([]string(nil), entry.Keywords...)
			result = append(result, entry)
		}
	}
	return result
}

type LogTranslation struct {
	Matched bool   `json:"matched"`
	Vendor  string `json:"vendor"`
	Title   string `json:"title"`
	Action  string `json:"action"`
}
type logRule struct {
	Vendor, Pattern, Title, Action string
	re                             *regexp.Regexp
}

var logRules = func() []logRule {
	var rules []logRule
	if err := json.Unmarshal(logs, &rules); err != nil {
		panic(err)
	}
	for i := range rules {
		rules[i].re = regexp.MustCompile("(?i)" + rules[i].Pattern)
	}
	return rules
}()

func TranslateLog(line string) LogTranslation {
	if len(line) > 8192 {
		line = line[:8192]
	}
	for _, r := range logRules {
		if r.re.MatchString(line) {
			return LogTranslation{true, r.Vendor, r.Title, r.Action}
		}
	}
	return LogTranslation{}
}
