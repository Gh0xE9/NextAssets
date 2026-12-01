package node

import (
	"strings"

	"github.com/Gh0xE9/NextAssets/backend/biz/scanengine"
)

// applyBundledScanOptions keeps the first-class POC / brute flags in sync
// with fscan_opts. POC scanning uses only the bundled fscan check set; this
// does not add or expose payloads.
func applyBundledScanOptions(req *TaskRequest) {
	if req == nil {
		return
	}
	usesFscan := false
	if joined, list, err := scanengine.Normalize(req.Engine, req.Engines); err == nil {
		req.Engine = joined
		req.Engines = list
		for _, e := range list {
			if e == "fscan" {
				usesFscan = true
			}
		}
	} else if strings.Contains(strings.ToLower(req.Engine), "fscan") {
		usesFscan = true
	}
	if !usesFscan {
		return
	}
	if req.FscanOpts == nil {
		req.FscanOpts = map[string]string{}
	}
	if req.POC || truthyOpt(req.FscanOpts, "enable_poc", "-poc") {
		req.POC = true
		req.FscanOpts["enable_poc"] = "true"
		delete(req.FscanOpts, "disable_poc")
		delete(req.FscanOpts, "-nopoc")
	} else {
		req.FscanOpts["-nopoc"] = "true"
		delete(req.FscanOpts, "enable_poc")
		delete(req.FscanOpts, "-poc")
	}
	if req.Brute && !truthyOpt(req.FscanOpts, "disable_brute", "-nobr") {
		delete(req.FscanOpts, "disable_brute")
		delete(req.FscanOpts, "-nobr")
	}
}

func truthyOpt(opts map[string]string, keys ...string) bool {
	for _, k := range keys {
		v := strings.ToLower(strings.TrimSpace(opts[k]))
		if v == "true" || v == "1" || v == "yes" || v == "on" {
			return true
		}
	}
	return false
}
