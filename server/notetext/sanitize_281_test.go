package notetext

import (
	"strings"
	"testing"
)

// TestSanitizeTableWidthAndCellBgColor281 回归 v2.8.1-2 真机反馈：
// 表格整体百分比宽度（table style="width: 35%/50%/75%/100%"）与单元格背景色
// （th/td style="background-color: #hex / rgb() / rgba()"）必须穿过后端 bluemonday 消毒并持久化，
// 同时恶意 CSS 注入（url()/expression()/超范围像素）必须被严格剥除。
func TestSanitizeTableWidthAndCellBgColor281(t *testing.T) {
	in := `<table style="width: 75%"><colgroup><col style="width: 40%"><col style="width: 60%"></colgroup>` +
		`<tbody><tr>` +
		`<th style="background-color: #dbeafe"><p>表头1</p></th>` +
		`<th style="background-color: rgb(255, 192, 0)"><p>表头2</p></th>` +
		`</tr><tr>` +
		`<td style="background-color: rgba(0, 176, 80, 0.5)"><p>数据1</p></td>` +
		`<td style="background-color: url(javascript:alert(1))"><p>恶意值</p></td>` +
		`</tr></tbody></table>` +
		`<table style="width: 9999px"><tbody><tr><td>超宽像素</td></tr></tbody></table>`

	out := Content(in)

	mustKeep := []string{
		`width: 75%`,
		`background-color: #dbeafe`,
		`background-color: rgb(255, 192, 0)`,
		`background-color: rgba(0, 176, 80, 0.5)`,
	}
	for _, s := range mustKeep {
		if !strings.Contains(out, s) {
			t.Errorf("expected sanitized HTML to preserve %q, got:\n%s", s, out)
		}
	}

	mustStrip := []string{
		`javascript:`,
		`url(`,
		`9999px`,
	}
	for _, s := range mustStrip {
		if strings.Contains(out, s) {
			t.Errorf("expected sanitized HTML to strip %q, got:\n%s", s, out)
		}
	}
}
