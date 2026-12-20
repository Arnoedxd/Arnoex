// arnoex-verify independently verifies a full-ledger ARNOEX audit export.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/Arnoedxd/Arnoex/internal/auditverify"
)

func main() {
	input := flag.String("input", "", "path to audit export JSON (use - for stdin)")
	keyFile := flag.String("key-file", "", "optional path to audit.key for checkpoint signature verification")
	flag.Parse()
	if *input == "" {
		fmt.Fprintln(os.Stderr, "usage: arnoex-verify -input <export.json|-> [-key-file audit.key]")
		os.Exit(2)
	}
	var data []byte
	var err error
	if *input == "-" {
		data, err = io.ReadAll(os.Stdin)
	} else {
		data, err = os.ReadFile(*input)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "read input:", err)
		os.Exit(2)
	}
	var key []byte
	if *keyFile != "" {
		key, err = os.ReadFile(*keyFile)
		if err != nil {
			fmt.Fprintln(os.Stderr, "read key:", err)
			os.Exit(2)
		}
	}
	var report *auditverify.Report
	if len(data) >= 4 && data[0] == 'P' && data[1] == 'K' && data[2] == 3 && data[3] == 4 {
		report, err = auditverify.VerifyZip(data, key)
	} else {
		report, err = auditverify.Verify(data, key)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "verify:", err)
		os.Exit(2)
	}
	out, _ := json.MarshalIndent(report, "", "  ")
	fmt.Println(string(out))
	if !report.Verified {
		os.Exit(1)
	}
}
