package main

import "regexp"

var raidWork = regexp.MustCompile(`(?m)\b(resync|recovery|reshape|check|repair)\s*=\s*[0-9.]+%`)

// raidBusy reports whether /proc/mdstat shows a rebuild, a check or an expansion under way.
func raidBusy(mdstat string) bool { return raidWork.MatchString(mdstat) }
