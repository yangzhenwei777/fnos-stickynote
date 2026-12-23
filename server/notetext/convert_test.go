// notetext 包单测：锁定「文件 → (标题, 消毒 HTML)」这一条**双宿主共用**管线的对外契约。
//
// 为什么必须单独测：本包是服务端在线导入（handler.ImportFile）与桌面离线导入
// （desktop.LocalService.ImportNote）的**唯一**转换实现。包内函数只有薄封装被
// handler 既有测试覆盖，而 Convert / SizeLimitForConfig 是本轮新增的对外契约，
// 没有测试就会成为"改了没人拦"的盲区。
package notetext

import (
	"errors"
	"strings"
	"testing"
)

func TestAllowedExtAndExtOf(t *testing.T) {
	for _, c := range []struct {
		file string
		want bool
	}{
		{"a.md", true}, {"A.MD", true}, {"a.txt", true},
		{"a.html", true}, {"a.htm", true}, {"a.HTML", true},
		{"a.pdf", false}, {"a.md.bak", false}, {"noext", false}, {"", false},
	} {
		if got := AllowedExt(ExtOf(c.file)); got != c.want {
			t.Errorf("AllowedExt(ExtOf(%q)) = %v, want %v", c.file, got, c.want)
		}
	}
}

func TestConvertUnsupportedExt(t *testing.T) {
	if _, _, err := Convert("x.pdf", []byte("hi")); !errors.Is(err, ErrUnsupportedExt) {
		t.Fatalf("err = %v, want ErrUnsupportedExt", err)
	}
}

func TestConvertMarkdownTitleAndSanitize(t *testing.T) {
	// v2.7.7-1：导入标题默认取文件名（去扩展名），不再提取正文首个 # 一级标题覆盖文件名
	title, content, err := Convert("我的笔记.md", []byte("# 主标题\n\n正文 **粗体**\n"))
	if err != nil {
		t.Fatalf("Convert err = %v", err)
	}
	if title != "我的笔记" {
		t.Errorf("title = %q, want 我的笔记", title)
	}
	if !strings.Contains(content, "主标题") || !strings.Contains(content, "<strong>粗体</strong>") {
		t.Errorf("content 缺正文渲染: %q", content)
	}
}

func TestConvertTitleAlwaysUsesFilename(t *testing.T) {
	cases := []struct {
		name     string
		filename string
		body     string
		want     string
	}{
		{
			name:     "全文仅二级标题",
			filename: "未被识别的费用或订单Unrecognized Charges or Orders.md",
			body:     "## 账单上未识别的费用与订单\n\n正文",
			want:     "未被识别的费用或订单Unrecognized Charges or Orders",
		},
		{
			name:     "中段出现英文一级标题且文件名含&",
			filename: "隐私政策与数据安全声明Privacy Policy & Data Security Statement.md",
			body:     "## 隐私政策\n\n# Privacy Policy & Data Security Statement\n\nbody",
			want:     "隐私政策与数据安全声明Privacy Policy & Data Security Statement",
		},
		{
			name:     "首行即一级标题且有多章节",
			filename: "页面翻译.md",
			body:     "# 关于我们About Us\n\n# 产品相关\n",
			want:     "页面翻译",
		},
		{
			name:     "多点号文件名仅去最后扩展名",
			filename: "report.v2.md",
			body:     "# 标题",
			want:     "report.v2",
		},
		{
			name:     "纯文本首行含井号注释不被误抓",
			filename: "脚本备忘.txt",
			body:     "# 这是注释\nhello",
			want:     "脚本备忘",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			title, _, err := Convert(c.filename, []byte(c.body))
			if err != nil {
				t.Fatalf("Convert err = %v", err)
			}
			if title != c.want {
				t.Errorf("title = %q, want %q", title, c.want)
			}
		})
	}
}

func TestConvertTitleControlCharsStrippedAndTruncated(t *testing.T) {
	// 标题（来自文件名）含 NUL 与换行：NUL 剥除、换行折叠为空格（v21.105 口径）
	title, _, err := Convert("A\x00B\nC.md", []byte("正文\n"))
	if err != nil {
		t.Fatalf("Convert err = %v", err)
	}
	if strings.ContainsRune(title, 0) || strings.ContainsRune(title, '\n') {
		t.Errorf("title 仍含控制字符: %q", title)
	}
	if title != "AB C" {
		t.Errorf("title = %q, want %q", title, "AB C")
	}

	// 超 200 字符截断（MaxTitleRunes）
	longName := strings.Repeat("字", 300) + ".md"
	title, _, err = Convert(longName, []byte("正文\n"))
	if err != nil {
		t.Fatalf("Convert err = %v", err)
	}
	if n := len([]rune(title)); n != MaxTitleRunes {
		t.Errorf("title runes = %d, want %d", n, MaxTitleRunes)
	}
}

func TestConvertEmptyTitleFallsBack(t *testing.T) {
	// 全空白内容 + 无扩展名的隐形标题 → 兜底标题
	title, _, err := Convert("  .md", []byte("   "))
	if err != nil {
		t.Fatalf("Convert err = %v", err)
	}
	if strings.TrimSpace(title) == "" {
		t.Errorf("title 不应为空，got %q", title)
	}
}

func TestConvertHTMLSanitized(t *testing.T) {
	_, content, err := Convert("x.html", []byte(`<p>安全</p><script>alert(1)</script>`))
	if err != nil {
		t.Fatalf("Convert err = %v", err)
	}
	if strings.Contains(content, "<script") || strings.Contains(content, "alert(1)") {
		t.Errorf("消毒未生效: %q", content)
	}
	if !strings.Contains(content, "安全") {
		t.Errorf("正文丢失: %q", content)
	}
}

func TestConvertTxtEscapesTags(t *testing.T) {
	_, content, err := Convert("x.txt", []byte("第一行\n第二行 <script>alert(1)</script>"))
	if err != nil {
		t.Fatalf("Convert err = %v", err)
	}
	if strings.Contains(content, "<script") {
		t.Errorf("txt 分支未转义: %q", content)
	}
	if !strings.Contains(content, "<p>第一行</p>") || !strings.Contains(content, "<p>第二行") {
		t.Errorf("txt 分支应逐行独立成段: %q", content)
	}
}

func TestTextToHTMLPerLineParagraphs(t *testing.T) {
	// v2.2.1（用户反馈 2a）契约锁定：每行一个 <p>、空行保留空段落、CRLF 兼容。
	// 旧实现段内 <br> 连接导致连续行共享一个 <p>，块级格式命令作用整段。
	got := TextToHTML("第一行\n第二行\n\n第三行\r\n")
	want := "<p>第一行</p>\n<p>第二行</p>\n<p></p>\n<p>第三行</p>"
	if got != want {
		t.Errorf("TextToHTML = %q, want %q", got, want)
	}
	if TextToHTML("") != "<p></p>" {
		t.Errorf("空文本应 <p></p>")
	}
}

func TestConvertMarkdownTaskListLoop(t *testing.T) {
	// 导出↔导入任务清单回环：v3 序列化形态（ul[data-type=taskList] + li[data-type=taskItem]）
	_, content, err := Convert("t.md", []byte("- [x] 已完成\n- [ ] 未完成\n"))
	if err != nil {
		t.Fatalf("Convert err = %v", err)
	}
	if !strings.Contains(content, `data-type="taskList"`) {
		t.Errorf("缺 taskList 标记: %q", content)
	}
	if !strings.Contains(content, `data-type="taskItem"`) {
		t.Errorf("缺 taskItem 标记: %q", content)
	}
	if !strings.Contains(content, `data-checked="true"`) {
		t.Errorf("缺勾选态: %q", content)
	}
}

func TestSizeLimitForConfig(t *testing.T) {
	cases := []struct {
		kb   int
		want int64
	}{
		{0, 100 << 20},           // 0=不限 → 100MB 兜底
		{-1, 100 << 20},          // 负数按不限处理
		{1024, 16 << 20},         // 1MB 低于下限 → 抬到 16MB
		{2048, 16 << 20},         // 2MB 同样抬到下限
		{64 * 1024, 64 << 20},    // 区间内直通
		{1024 * 1024, 128 << 20}, // 1GB 超上限 → 压到 128MB
	}
	for _, c := range cases {
		if got := SizeLimitForConfig(c.kb); got != c.want {
			t.Errorf("SizeLimitForConfig(%d) = %d, want %d", c.kb, got, c.want)
		}
	}
}
