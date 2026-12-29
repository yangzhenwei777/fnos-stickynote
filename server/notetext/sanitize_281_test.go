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

// TestSanitizeTableRowHeight283 回归 v2.8.3-3 表格高度调节：
// 放行 tr 的 28px ~ 400px 显式高度，同时严格剥除越界像素、恶意样式与非 tr 元素的 height 样式。
func TestSanitizeTableRowHeight283(t *testing.T) {
	in := `<table><tbody>` +
		`<tr style="height: 28px"><th><p>最紧凑</p></th></tr>` +
		`<tr style="height: 64px"><td><p>常规</p></td></tr>` +
		`<tr style="height: 400px"><td><p>最大</p></td></tr>` +
		`<tr><td><p>默认无属性</p></td></tr>` +
		`<tr style="height: 27px"><td><p>低于下限</p></td></tr>` +
		`<tr style="height: 401px"><td><p>超出上限</p></td></tr>` +
		`<tr style="height: 9999px"><td><p>超大注入</p></td></tr>` +
		`<tr style="height: expression(alert(1))"><td><p>恶意表达式</p></td></tr>` +
		`</tbody></table>` +
		`<div style="height: 120px">非表格行</div>`

	out := Content(in)

	mustKeep := []string{
		`height: 28px`,
		`height: 64px`,
		`height: 400px`,
		`<tr><td><p>默认无属性</p></td></tr>`,
	}
	for _, s := range mustKeep {
		if !strings.Contains(out, s) {
			t.Errorf("expected sanitized HTML to preserve %q, got:\n%s", s, out)
		}
	}

	mustStrip := []string{
		`27px`,
		`401px`,
		`9999px`,
		`expression(`,
		`120px`,
	}
	for _, s := range mustStrip {
		if strings.Contains(out, s) {
			t.Errorf("expected sanitized HTML to strip %q, got:\n%s", s, out)
		}
	}
}
