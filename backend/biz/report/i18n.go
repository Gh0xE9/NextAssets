package report

// Report labels are written in Chinese in the source; enText holds the English versions.

// tr returns the label in the report language ("en" or "zh"; default zh)
func tr(lang, zh string) string {
	if lang == "en" {
		if v, ok := enText[zh]; ok {
			return v
		}
	}
	return zh
}

// NormLang maps any language tag to "en" or "zh"
func NormLang(l string) string {
	if len(l) >= 2 && (l[:2] == "en" || l[:2] == "EN") {
		return "en"
	}
	return "zh"
}

var enText = map[string]string{
	"无数据":  "No data",
	"统计概览": "Summary",
	"概览":   "Overview",
	"NextAssets · %s · 生成于 %s · 第 %d / %d 页": "NextAssets · %s · generated %s · page %d / %d",
	"待执行":                 "Pending",
	"已下发":                 "Dispatched",
	"运行中":                 "Running",
	"已暂停":                 "Paused",
	"已中断":                 "Interrupted",
	"等待重试":                "Waiting to retry",
	"已完成":                 "Completed",
	"失败":                  "Failed",
	"已取消":                 "Cancelled",
	"已验证":                 "Verified",
	"验证中":                 "Verifying",
	"验证失败":                "Verification failed",
	"资产清单":                "Assets",
	"端口":                  "Port",
	"域名":                  "Domain",
	"服务":                  "Service",
	"标题":                  "Title",
	"指纹":                  "Fingerprint",
	"状态":                  "Status",
	"首次发现":                "First seen",
	"最近更新":                "Last updated",
	"在线":                  "Online",
	"离线":                  "Offline",
	"漏洞清单":                "Vulnerabilities",
	"等级":                  "Severity",
	"名称":                  "Name",
	"描述":                  "Description",
	"未知":                  "Unknown",
	" 等 %d 个":             " and %d more",
	"自动分配":                "Automatic",
	"项目不存在":               "Project not found",
	"扫描任务":                "Scan tasks",
	"来源":                  "Source",
	"引擎":                  "Engine",
	"节点":                  "Node",
	"目标":                  "Targets",
	"创建时间":                "Created",
	"完成时间":                "Finished",
	"结果":                  "Result",
	"手动":                  "Manual",
	"定时复扫":                "Scheduled rescan",
	"重新扫描":                "Rescan",
	"资产变化记录":              "Asset changes",
	"时间":                  "Time",
	"类型":                  "Type",
	"资产":                  "Asset",
	"原值":                  "Old value",
	"新值":                  "New value",
	"任务":                  "Task",
	"未开启":                 "Off",
	"每 %d 分钟,端口 %s,下次 %s": "Every %d min, ports %s, next %s",
	"项目扫描报告 · ":           "Project scan report \u00b7 ",
	"NextAssets_项目_%s_%s": "NextAssets_project_%s_%s",
	"项目":                  "Project",
	"项目 ID":               "Project ID",
	"生成时间":                "Generated",
	"%d(%s)":              "%d (%s)",
	"%d(在线 %d,离线 %d)":     "%d (online %d, offline %d)",
	"服务分布":                "Services",
	"漏洞":                  "Vulnerabilities",
	"资产变化":                "Asset changes",
	"任务不存在":               "Task not found",
	"默认":                  "Default",
	"本次发现的资产变化":           "Asset changes found by this task",
	"任务扫描报告 · #%d %s":     "Task scan report \u00b7 #%d %s",
	"所属项目:":               "Project: ",
	"NextAssets_任务%d_%s":  "NextAssets_task%d_%s",
	"所属项目":                "Project",
	"执行次数":                "Attempts",
	"开始时间":                "Started",
	"耗时":                  "Duration",
	"结果摘要":                "Result summary",
	"%d(在线 %d)":           "%d (online %d)",
}
