package htmltext

import (
	"strings"

	xhtml "golang.org/x/net/html"
)

// writeAttachmentMarkdown 将行内附件胶囊序列化为 Markdown 链接：`[附件：文件名](/uploads/uuid.ext)`。
func writeAttachmentMarkdown(w *mdWriter, n *xhtml.Node) bool {
	if getAttr(n, "data-type") != "attachment" {
		return false
	}
	src := strings.TrimSpace(getAttr(n, "data-attachment-src"))
	if src == "" {
		return false
	}
	name := strings.TrimSpace(getAttr(n, "data-attachment-name"))
	if name == "" {
		name = strings.TrimSpace(innerText(n))
	}
	if name == "" {
		name = src
	}
	name = strings.NewReplacer("[", `\[`, "]", `\]`).Replace(name)
	w.write("[附件：" + name + "](" + src + ")")
	return true
}
