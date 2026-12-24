package notetext

import (
	"strings"
	"testing"
)

func TestAttachmentCapsuleSanitizeAndMarkdownExport(t *testing.T) {
	validHTML := `<p>请查收 <span data-type="attachment" data-attachment-src="/uploads/11111111-2222-3333-4444-555555555555.pdf" data-attachment-name="项目方案.pdf" data-attachment-size="24576" data-attachment-ext=".pdf" data-attachment-mime="application/pdf">项目方案.pdf</span> 谢谢</p>`
	sanitized := Content(validHTML)

	for _, want := range []string{
		`data-type="attachment"`,
		`data-attachment-src="/uploads/11111111-2222-3333-4444-555555555555.pdf"`,
		`data-attachment-name="项目方案.pdf"`,
		`data-attachment-size="24576"`,
		`data-attachment-ext=".pdf"`,
		`data-attachment-mime="application/pdf"`,
	} {
		if !strings.Contains(sanitized, want) {
			t.Fatalf("合法附件胶囊应保留 %s, got: %s", want, sanitized)
		}
	}

	// Markdown 导出应序列化为 [附件：文件名](/uploads/uuid.ext)
	md := NoteToMarkdown("测试笔记", "", validHTML, nil)
	wantMD := "[附件：项目方案.pdf](/uploads/11111111-2222-3333-4444-555555555555.pdf)"
	if !strings.Contains(md, wantMD) {
		t.Fatalf("Markdown 导出应含 %q, got:\n%s", wantMD, md)
	}
}

func TestAttachmentCapsuleSanitizeStripsUnsafeAttrs(t *testing.T) {
	cases := []struct {
		name  string
		input string
		strip string
	}{
		{
			name:  "reject external URL",
			input: `<p><span data-type="attachment" data-attachment-src="https://evil.example/a.pdf" data-attachment-name="a.pdf" data-attachment-size="10" data-attachment-ext=".pdf" data-attachment-mime="application/pdf">a.pdf</span></p>`,
			strip: `data-attachment-src=`,
		},
		{
			name:  "reject svg ext",
			input: `<p><span data-type="attachment" data-attachment-src="/uploads/11111111-2222-3333-4444-555555555555.svg" data-attachment-ext=".svg">x.svg</span></p>`,
			strip: `data-attachment-src=`,
		},
		{
			name:  "reject path traversal",
			input: `<p><span data-type="attachment" data-attachment-src="/uploads/../../etc/passwd.txt">x</span></p>`,
			strip: `data-attachment-src=`,
		},
		{
			name:  "reject non-digit size",
			input: `<p><span data-type="attachment" data-attachment-size="10px;alert(1)">x</span></p>`,
			strip: `data-attachment-size=`,
		},
		{
			name:  "reject event handler XSS",
			input: `<p><span data-type="attachment" onclick="alert(1)" data-attachment-src="/uploads/11111111-2222-3333-4444-555555555555.txt">x.txt</span></p>`,
			strip: `onclick`,
		},
		{
			name:  "reject invalid display value",
			input: `<p><span data-type="attachment" data-attachment-display="evil" data-attachment-src="/uploads/11111111-2222-3333-4444-555555555555.mp4">v.mp4</span></p>`,
			strip: `data-attachment-display=`,
		},
		{
			name:  "reject xss width",
			input: `<p><span data-type="attachment" data-attachment-width="10px;alert(1)" data-attachment-src="/uploads/11111111-2222-3333-4444-555555555555.mp4">v.mp4</span></p>`,
			strip: `data-attachment-width=`,
		},
		{
			name:  "reject below min width 50",
			input: `<p><span data-type="attachment" data-attachment-width="50" data-attachment-src="/uploads/11111111-2222-3333-4444-555555555555.mp4">v.mp4</span></p>`,
			strip: `data-attachment-width=`,
		},
		{
			name:  "reject below min width boundary 179",
			input: `<p><span data-type="attachment" data-attachment-width="179" data-attachment-src="/uploads/11111111-2222-3333-4444-555555555555.mp4">v.mp4</span></p>`,
			strip: `data-attachment-width=`,
		},
		{
			name:  "reject above max width boundary 2401",
			input: `<p><span data-type="attachment" data-attachment-width="2401" data-attachment-src="/uploads/11111111-2222-3333-4444-555555555555.mp4">v.mp4</span></p>`,
			strip: `data-attachment-width=`,
		},
		{
			name:  "reject above max width 9999",
			input: `<p><span data-type="attachment" data-attachment-width="9999" data-attachment-src="/uploads/11111111-2222-3333-4444-555555555555.mp4">v.mp4</span></p>`,
			strip: `data-attachment-width=`,
		},
	}
	for _, tc := range cases {
		out := Content(tc.input)
		if strings.Contains(out, tc.strip) {
			t.Errorf("%s: 不安全属性 %q 应被剥除, got: %s", tc.name, tc.strip, out)
		}
	}
}

func TestAttachmentDisplayAndWidthSanitizePreserved(t *testing.T) {
	cases := []struct {
		display string
		width   string
	}{
		{"block", "560"},
		{"inline", "180"},
		{"block", "2400"},
	}
	for _, tc := range cases {
		in := `<p><span data-type="attachment" data-attachment-src="/uploads/11111111-2222-3333-4444-555555555555.mp4" data-attachment-name="演示视频.mp4" data-attachment-size="1048576" data-attachment-ext=".mp4" data-attachment-mime="video/mp4" data-attachment-display="` + tc.display + `" data-attachment-width="` + tc.width + `">演示视频.mp4</span></p>`
		out := Content(in)
		if !strings.Contains(out, `data-attachment-display="`+tc.display+`"`) {
			t.Fatalf("应保留 data-attachment-display=%q, got: %s", tc.display, out)
		}
		if !strings.Contains(out, `data-attachment-width="`+tc.width+`"`) {
			t.Fatalf("应保留 data-attachment-width=%q, got: %s", tc.width, out)
		}
		md := NoteToMarkdown("视频笔记", "", in, nil)
		wantMD := "[附件：演示视频.mp4](/uploads/11111111-2222-3333-4444-555555555555.mp4)"
		if !strings.Contains(md, wantMD) {
			t.Fatalf("平铺视频 Markdown 导出应含 %q, got:\n%s", wantMD, md)
		}
	}
}
