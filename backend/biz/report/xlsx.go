package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/xuri/excelize/v2"
)

func WriteXLSX(r *Report, w io.Writer) error {
	f := excelize.NewFile()
	defer f.Close()
	title, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Size: 16, Color: "1F2937"}})
	keyStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Color: "374151"}, Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"F3F4F6"}},
		Alignment: &excelize.Alignment{Vertical: "top"}})
	wrap, _ := f.NewStyle(&excelize.Style{Alignment: &excelize.Alignment{WrapText: true, Vertical: "top"}})
	head, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Color: "FFFFFF"}, Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"1677FF"}},
		Alignment: &excelize.Alignment{Vertical: "center"}})

	used := map[string]int{}
	sh := uniqueSheetName(used, tr(r.Lang, "概览"))
	f.SetSheetName("Sheet1", sh)
	f.SetCellValue(sh, "A1", r.Title)
	f.SetCellStyle(sh, "A1", "A1", title)
	row := 2
	if r.Subtitle != "" {
		f.SetCellValue(sh, "A2", r.Subtitle)
		row = 3
	}
	row++
	put := func(kvs []KV) {
		for _, kv := range kvs {
			a, _ := excelize.CoordinatesToCellName(1, row)
			b, _ := excelize.CoordinatesToCellName(2, row)
			f.SetCellValue(sh, a, kv.K)
			f.SetCellValue(sh, b, kv.V)
			f.SetCellStyle(sh, a, a, keyStyle)
			f.SetCellStyle(sh, b, b, wrap)
			row++
		}
	}
	put(r.Meta)
	row++
	put(r.Stats)
	f.SetColWidth(sh, "A", "A", 16)
	f.SetColWidth(sh, "B", "B", 100)

	for _, t := range r.Tables {
		name := uniqueSheetName(used, t.Title)
		if _, err := f.NewSheet(name); err != nil {
			return err
		}
		for i, h := range t.Headers {
			c, _ := excelize.CoordinatesToCellName(i+1, 1)
			f.SetCellValue(name, c, h)
			col, _ := excelize.ColumnNumberToName(i + 1)
			wd := 14.0
			if i < len(t.Widths) {
				wd = t.Widths[i] * 14
			}
			if wd > 80 {
				wd = 80
			}
			f.SetColWidth(name, col, col, wd)
		}
		last, _ := excelize.CoordinatesToCellName(len(t.Headers), 1)
		f.SetCellStyle(name, "A1", last, head)
		for ri, rowv := range t.Rows {
			vals := make([]any, len(rowv))
			for i, v := range rowv {
				vals[i] = v
			}
			c, _ := excelize.CoordinatesToCellName(1, ri+2)
			f.SetSheetRow(name, c, &vals)
		}
		if len(t.Rows) > 0 {
			end, _ := excelize.CoordinatesToCellName(len(t.Headers), len(t.Rows)+1)
			f.SetCellStyle(name, "A2", end, wrap)
			f.AutoFilter(name, "A1:"+end, nil)
		}
		f.SetPanes(name, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})
	}
	f.SetActiveSheet(0)
	return f.Write(w)
}

func sheetName(s string) string {
	s = strings.NewReplacer(":", " ", "\\", " ", "/", " ", "?", " ", "*", " ", "[", "(", "]", ")").Replace(s)
	s = strings.TrimSpace(s)
	if s == "" {
		s = "Sheet"
	}
	r := []rune(s)
	if len(r) > 31 {
		return string(r[:31])
	}
	return s
}

func uniqueSheetName(used map[string]int, title string) string {
	base := sheetName(title)
	if used[base] == 0 {
		used[base] = 1
		return base
	}
	used[base]++
	n := used[base]
	suffix := fmt.Sprintf(" (%d)", n)
	limit := 31 - len([]rune(suffix))
	if limit < 1 {
		limit = 1
	}
	r := []rune(base)
	if len(r) > limit {
		base = string(r[:limit])
	}
	name := base + suffix
	used[name] = 1
	return name
}
