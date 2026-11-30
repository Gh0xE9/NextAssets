package report

import (
	"io"

	"github.com/xuri/excelize/v2"
)

// WriteXLSX 概览 + 每张表一个工作表
func WriteXLSX(r *Report, w io.Writer) error {
	f := excelize.NewFile()
	defer f.Close()
	title, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Size: 16, Color: "1F2937"}})
	keyStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Color: "374151"}, Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"F3F4F6"}},
		Alignment: &excelize.Alignment{Vertical: "top"}})
	wrap, _ := f.NewStyle(&excelize.Style{Alignment: &excelize.Alignment{WrapText: true, Vertical: "top"}})
	head, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Color: "FFFFFF"}, Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"1677FF"}},
		Alignment: &excelize.Alignment{Vertical: "center"}})

	sh := tr(r.Lang, "概览")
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
		name := t.Title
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
