package report

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

func sample() *Report {
	rows := [][]string{}
	for i := 0; i < 120; i++ {
		rows = append(rows, []string{"127.0.0.21", "8081", "", "http", "=cmd|' /C calc'!A0 标题很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长很长", "http://127.0.0.21:8081", "Python", "在线", "2026-11-30 13:00:00", "2026-11-30 13:00:00"})
	}
	return &Report{Title: "项目扫描报告 · 测试", Subtitle: "说明", FileBase: "t", GeneratedAt: time.Now(),
		Meta:  []KV{{"项目", "测试"}},
		Stats: []KV{{"资产", "120"}},
		Tables: []Table{{Title: "资产清单", Headers: []string{"IP", "端口", "域名", "服务", "标题", "URL", "指纹", "状态", "首次发现", "最近更新"},
			Widths: []float64{1, 1, 1, 1, 2, 2, 1, 1, 1, 1}, Rows: rows}, {Title: "漏洞清单", Headers: []string{"等级", "名称"}}}}
}

func TestXLSX(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteXLSX(sample(), &buf); err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if got := f.GetSheetList(); strings.Join(got, ",") != "概览,资产清单,漏洞清单" {
		t.Fatalf("sheets: %v", got)
	}

	if fm, _ := f.GetCellFormula("资产清单", "E2"); fm != "" {
		t.Fatalf("cell stored as formula: %q", fm)
	}
	if v, _ := f.GetCellValue("资产清单", "A121"); v != "127.0.0.21" {
		t.Fatalf("rows: %q", v)
	}
}

func TestTTCExtractAndPDF(t *testing.T) {
	if _, _, err := LoadCJKFont(); err != nil {
		t.Skip("no CJK font on this machine: ", err)
	}
	var buf bytes.Buffer
	if err := WritePDF(sample(), &buf); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(buf.Bytes(), []byte("%PDF")) || buf.Len() < 5000 {
		t.Fatalf("bad pdf: %d bytes", buf.Len())
	}
	if b, err := os.ReadFile("/usr/share/fonts/truetype/wqy/wqy-zenhei.ttc"); err == nil {
		ttf, err := toTTF(b)
		if err != nil || string(ttf[:4]) == "ttcf" {
			t.Fatalf("ttc extract: %v", err)
		}
	}
	if _, err := toTTF([]byte("OTTO0000000000000000")); err == nil {
		t.Fatal("CFF font should be rejected")
	}
}

func TestSheetNameLimit(t *testing.T) {
	long := "Asset changes found by this task"
	if len(long) <= 31 {
		t.Fatalf("fixture should exceed 31 chars, got %d", len(long))
	}
	var buf bytes.Buffer
	r := sample()
	r.Lang = "en"
	r.Tables = append(r.Tables, Table{Title: long, Headers: []string{"A"}, Rows: [][]string{{"1"}}})
	r.Tables = append(r.Tables, Table{Title: long, Headers: []string{"A"}, Rows: [][]string{{"2"}}})
	if err := WriteXLSX(r, &buf); err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(&buf)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range f.GetSheetList() {
		if len([]rune(name)) > 31 {
			t.Fatalf("sheet name too long: %q (%d)", name, len([]rune(name)))
		}
	}
}
