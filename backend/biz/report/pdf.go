package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/signintech/gopdf"
)

const (
	pageW   = 841.89 // A4 横向
	pageH   = 595.28
	margin  = 32.0
	lineH   = 11.0
	fontSz  = 8.0
	maxLine = 4
)

type pdfw struct {
	pdf  *gopdf.GoPdf
	page int
	lang string
}

func (p *pdfw) font(size float64) { _ = p.pdf.SetFont("cjk", "", size) }

func (p *pdfw) newPage() {
	p.pdf.AddPage()
	p.page++
	p.pdf.SetY(margin)
}

func (p *pdfw) ensure(h float64) bool {
	if p.pdf.GetY()+h > pageH-margin-14 {
		p.newPage()
		return true
	}
	return false
}

// wrap 按宽度折行,最多 maxLine 行
func (p *pdfw) wrap(s string, w float64) []string {
	var lines []string
	for _, para := range strings.Split(s, "\n") {
		cur := ""
		for _, r := range para {
			next := cur + string(r)
			if tw, _ := p.pdf.MeasureTextWidth(next); tw > w && cur != "" {
				lines = append(lines, cur)
				cur = string(r)
			} else {
				cur = next
			}
		}
		lines = append(lines, cur)
	}
	if len(lines) > maxLine {
		lines = lines[:maxLine]
		lines[maxLine-1] = strings.TrimRight(lines[maxLine-1], " ") + "…"
	}
	return lines
}

func (p *pdfw) text(x, y float64, s string) {
	p.pdf.SetXY(x, y)
	_ = p.pdf.Cell(nil, s)
}

func (p *pdfw) kvBlock(kvs []KV) {
	p.font(9)
	keyW := 70.0
	valW := pageW - 2*margin - keyW
	for _, kv := range kvs {
		lines := p.wrap(kv.V, valW-8)
		h := float64(len(lines))*12 + 4
		p.ensure(h)
		y := p.pdf.GetY()
		p.pdf.SetFillColor(243, 244, 246)
		p.pdf.RectFromUpperLeftWithStyle(margin, y, keyW, h, "F")
		p.pdf.SetTextColor(55, 65, 81)
		p.text(margin+4, y+3, kv.K)
		p.pdf.SetTextColor(17, 24, 39)
		for i, l := range lines {
			p.text(margin+keyW+6, y+3+float64(i)*12, l)
		}
		p.pdf.SetStrokeColor(229, 231, 235)
		p.pdf.Line(margin, y+h, pageW-margin, y+h)
		p.pdf.SetY(y + h)
	}
}

func (p *pdfw) table(t Table) {
	p.ensure(100)
	p.font(12)
	p.pdf.SetTextColor(17, 24, 39)
	p.text(margin, p.pdf.GetY()+6, fmt.Sprintf("%s(%d)", t.Title, len(t.Rows)))
	p.pdf.SetY(p.pdf.GetY() + 24)
	total := 0.0
	for _, w := range t.Widths {
		total += w
	}
	avail := pageW - 2*margin
	ws := make([]float64, len(t.Headers))
	for i := range ws {
		ws[i] = avail / float64(len(ws))
		if total > 0 && i < len(t.Widths) {
			ws[i] = avail * t.Widths[i] / total
		}
	}
	header := func() {
		p.font(fontSz)
		y := p.pdf.GetY()
		p.pdf.SetFillColor(22, 119, 255)
		p.pdf.RectFromUpperLeftWithStyle(margin, y, avail, 16, "F")
		p.pdf.SetTextColor(255, 255, 255)
		x := margin
		for i, h := range t.Headers {
			p.text(x+3, y+4, h)
			x += ws[i]
		}
		p.pdf.SetY(y + 16)
	}
	header()
	if len(t.Rows) == 0 {
		p.font(fontSz)
		p.pdf.SetTextColor(107, 114, 128)
		p.text(margin+3, p.pdf.GetY()+4, tr(p.lang, "无数据"))
		p.pdf.SetY(p.pdf.GetY() + 20)
		return
	}
	for ri, row := range t.Rows {
		p.font(fontSz)
		cells := make([][]string, len(row))
		n := 1
		for i, v := range row {
			if i >= len(ws) {
				break
			}
			cells[i] = p.wrap(v, ws[i]-6)
			if len(cells[i]) > n {
				n = len(cells[i])
			}
		}
		h := float64(n)*lineH + 5
		if p.ensure(h) {
			header()
			p.font(fontSz)
		}
		y := p.pdf.GetY()
		if ri%2 == 1 {
			p.pdf.SetFillColor(249, 250, 251)
			p.pdf.RectFromUpperLeftWithStyle(margin, y, avail, h, "F")
		}
		p.pdf.SetTextColor(31, 41, 55)
		x := margin
		for i := range ws {
			for li, l := range cells[i] {
				p.text(x+3, y+3+float64(li)*lineH, l)
			}
			x += ws[i]
		}
		p.pdf.SetStrokeColor(229, 231, 235)
		p.pdf.Line(margin, y+h, pageW-margin, y+h)
		p.pdf.SetY(y + h)
	}
	p.pdf.SetY(p.pdf.GetY() + 14)
}

// WritePDF A4 横向 PDF 报告
func WritePDF(r *Report, w io.Writer) error {
	font, _, err := LoadCJKFont()
	if err != nil {
		return err
	}
	pdf := &gopdf.GoPdf{}
	pdf.Start(gopdf.Config{PageSize: gopdf.Rect{W: pageW, H: pageH}, Unit: gopdf.UnitPT})
	pdf.SetInfo(gopdf.PdfInfo{Title: r.Title, Creator: "NextAssets", Producer: "NextAssets", CreationDate: r.GeneratedAt})
	if err := pdf.AddTTFFontData("cjk", font); err != nil {
		return fmt.Errorf("failed to load the font: %v", err)
	}
	p := &pdfw{pdf: pdf, lang: r.Lang}
	p.newPage()
	p.font(18)
	pdf.SetTextColor(17, 24, 39)
	p.text(margin, margin, r.Title)
	y := margin + 26
	if r.Subtitle != "" {
		p.font(10)
		pdf.SetTextColor(107, 114, 128)
		p.text(margin, y, r.Subtitle)
		y += 18
	}
	pdf.SetStrokeColor(22, 119, 255)
	pdf.SetLineWidth(1.5)
	pdf.Line(margin, y+2, pageW-margin, y+2)
	pdf.SetLineWidth(0.5)
	pdf.SetY(y + 12)
	p.kvBlock(r.Meta)
	pdf.SetY(pdf.GetY() + 12)
	p.font(12)
	pdf.SetTextColor(17, 24, 39)
	p.text(margin, pdf.GetY(), tr(r.Lang, "统计概览"))
	pdf.SetY(pdf.GetY() + 20)
	p.kvBlock(r.Stats)
	pdf.SetY(pdf.GetY() + 16)
	for _, t := range r.Tables {
		p.table(t)
	}
	// 页脚:第 i / N 页
	for i := 1; i <= p.page; i++ {
		if err := pdf.SetPage(i); err != nil {
			break
		}
		_ = pdf.SetFont("cjk", "", 7)
		pdf.SetTextColor(156, 163, 175)
		pdf.SetXY(margin, pageH-margin+6)
		_ = pdf.Cell(nil, fmt.Sprintf(tr(r.Lang, "NextAssets · %s · 生成于 %s · 第 %d / %d 页"), r.Title, r.GeneratedAt.Format("2006-01-02 15:04"), i, p.page))
	}
	_, err = pdf.WriteTo(w)
	return err
}
