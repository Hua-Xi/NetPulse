package main

import (
	"encoding/json"
	"errors"
	"flag"
	"io"

	"netpulse/internal/switchcli"
)

func manualCLI(args []string, out, errout io.Writer) error {
	f := flag.NewFlagSet("switch manual", flag.ContinueOnError)
	f.SetOutput(errout)
	vendor := f.String("vendor", "", "huawei/h3c/ruijie/cisco/tplink/zte；留空查所有厂商")
	query := f.String("q", "", "命令、用途或故障关键词，如 VLAN 或光衰")
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if f.NArg() > 0 {
		return errors.New("请用 -q 指定查找词")
	}
	return json.NewEncoder(out).Encode(switchcli.SearchManual(*vendor, *query))
}
