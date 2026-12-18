package backend

import (
	"fmt"
	"strings"
)

func ExportMarkdown(conv M) string {
	id := str(conv["platform"])
	name := platformName(id)
	if platforms[id] == nil {
		name = platformName("custom")
	}
	title := str(conv["title"])
	lines := []string{"---", `title: "` + strings.ReplaceAll(title, `"`, `\"`) + `"`, "platform: " + name + " (" + id + ")", "id: " + str(conv["id"]),
		"created_at: " + str(conv["createdAt"]), "updated_at: " + str(conv["updatedAt"])}
	for _, pair := range [][2]string{{"model", "model"}, {"url", "url"}, {"workspaceCwd", "workspace"}} {
		if v := str(conv[pair[0]]); v != "" {
			lines = append(lines, pair[1]+": "+v)
		}
	}
	if tags := texts(conv["tags"]); len(tags) > 0 {
		lines = append(lines, "tags: ["+strings.Join(tags, ", ")+"]")
	}
	lines = append(lines, "---", "", "# "+title, "")
	for _, msg := range maps(conv["messages"]) {
		label := "System"
		switch msg["role"] {
		case "user":
			label = "User"
		case "assistant":
			label = name
		}
		lines = append(lines, "## "+label+" ("+str(msg["createdAt"])+")", "")
		if thought := str(msg["thinking"]); thought != "" {
			lines = append(lines, "<details><summary>思考过程</summary>", "", thought, "", "</details>", "")
		}
		lines = append(lines, str(msg["content"]), "")
		if files := maps(msg["attachments"]); len(files) > 0 {
			lines = append(lines, "**附件**：")
			for _, file := range files {
				lines = append(lines, fmt.Sprintf("- %s (%s)", str(file["filename"]), str(file["mimeType"])))
			}
			lines = append(lines, "")
		}
		lines = append(lines, "---", "")
	}
	return strings.Join(lines, "\n")
}
