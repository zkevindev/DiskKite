//go:build !darwin

package main

import "context"

func scanXcode(_ context.Context, _ string, days int) (XcodeReport, []xcodeTicket, error) {
	return XcodeReport{ReadOnly: true, Days: days, Items: []XcodeItem{}}, nil, nil
}
