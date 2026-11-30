package report

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
)

// PDF 需要一个包含中文字形的 TrueType 字体。查找顺序:
// 环境变量 NEXTASSETS_PDF_FONT(.ttf 或 .ttc)→ 常见系统字体路径。
// Docker 镜像安装了 font-wqy-zenhei。CFF 轮廓的 OTF(如 Noto CJK)不受支持。
var fontCandidates = []string{
	"/usr/share/fonts/wqy-zenhei/wqy-zenhei.ttc",
	"/usr/share/fonts/truetype/wqy/wqy-zenhei.ttc",
	"/usr/share/fonts/truetype/wqy/wqy-microhei.ttc",
	"/usr/share/fonts/wqy-microhei/wqy-microhei.ttc",
	"/usr/share/fonts/truetype/droid/DroidSansFallbackFull.ttf",
	"/usr/share/fonts/droid/DroidSansFallback.ttf",
	"/usr/share/fonts/truetype/arphic/uming.ttc",
	"C:\\Windows\\Fonts\\simhei.ttf",
	"/System/Library/Fonts/Supplemental/Arial Unicode.ttf",
}

var (
	fontOnce sync.Once
	fontData []byte
	fontPath string
	fontErr  error
)

// LoadCJKFont 返回 TTF 字体数据(TTC 时抽取第一个字体)
func LoadCJKFont() ([]byte, string, error) {
	fontOnce.Do(func() {
		var tried []string
		list := fontCandidates
		if p := strings.TrimSpace(os.Getenv("NEXTASSETS_PDF_FONT")); p != "" {
			list = append([]string{p}, list...)
		}
		for _, p := range list {
			b, err := os.ReadFile(p)
			if err != nil {
				continue
			}
			ttf, err := toTTF(b)
			if err != nil {
				tried = append(tried, p+": "+err.Error())
				continue
			}
			fontData, fontPath = ttf, p
			return
		}
		msg := "no usable CJK TrueType font found; install wqy-zenhei or point NEXTASSETS_PDF_FONT to a .ttf/.ttc file"
		if len(tried) > 0 {
			msg += "(" + strings.Join(tried, "; ") + ")"
		}
		fontErr = errors.New(msg)
	})
	return fontData, fontPath, fontErr
}

// toTTF 校验 TrueType 轮廓;TTC 抽取第 0 个字体为独立 TTF
func toTTF(b []byte) ([]byte, error) {
	if len(b) < 12 {
		return nil, errors.New("file too small")
	}
	off := uint32(0)
	if string(b[:4]) == "ttcf" {
		if binary.BigEndian.Uint32(b[8:12]) == 0 || len(b) < 16 {
			return nil, errors.New("empty TTC")
		}
		off = binary.BigEndian.Uint32(b[12:16])
	}
	if int(off)+12 > len(b) {
		return nil, errors.New("font header out of range")
	}
	ver := binary.BigEndian.Uint32(b[off : off+4])
	if ver != 0x00010000 && string(b[off:off+4]) != "true" {
		return nil, errors.New("not TrueType outlines (probably CFF/OTF)")
	}
	n := int(binary.BigEndian.Uint16(b[off+4 : off+6]))
	type rec struct {
		tag            string
		sum, pos, size uint32
	}
	recs := make([]rec, 0, n)
	hasGlyf := false
	for i := 0; i < n; i++ {
		p := int(off) + 12 + i*16
		if p+16 > len(b) {
			return nil, errors.New("table directory out of range")
		}
		r := rec{string(b[p : p+4]), binary.BigEndian.Uint32(b[p+4:]), binary.BigEndian.Uint32(b[p+8:]), binary.BigEndian.Uint32(b[p+12:])}
		if int(r.pos)+int(r.size) > len(b) {
			return nil, fmt.Errorf("table %s out of range", r.tag)
		}
		if r.tag == "glyf" {
			hasGlyf = true
		}
		recs = append(recs, r)
	}
	if !hasGlyf {
		return nil, errors.New("missing glyf table")
	}
	if off == 0 {
		return b, nil
	}
	sort.Slice(recs, func(i, j int) bool { return recs[i].tag < recs[j].tag })
	head := 12 + 16*n
	out := make([]byte, head)
	copy(out[:12], b[off:off+12])
	for i, r := range recs {
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
		p := 12 + i*16
		copy(out[p:p+4], r.tag)
		binary.BigEndian.PutUint32(out[p+4:], r.sum)
		binary.BigEndian.PutUint32(out[p+8:], uint32(len(out)))
		binary.BigEndian.PutUint32(out[p+12:], r.size)
		out = append(out, b[r.pos:r.pos+r.size]...)
	}
	for len(out)%4 != 0 {
		out = append(out, 0)
	}
	return out, nil
}
