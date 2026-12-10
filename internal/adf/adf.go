package adf

import (
	"bytes"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
)

type Node struct {
	Type    string         `json:"type"`
	Text    string         `json:"text"`
	Attrs   map[string]any `json:"attrs"`
	Marks   []Mark         `json:"marks"`
	Content []Node         `json:"content"`
}

type Mark struct {
	Type  string         `json:"type"`
	Attrs map[string]any `json:"attrs"`
}

var inlineTypes = []string{"text", "hardBreak", "mention", "emoji", "inlineCard", "date", "status", "mediaInline", "placeholder", "inlineExtension"}

func Parse(data []byte) (Node, error) {
	var root Node

	if err := json.Unmarshal(data, &root); err != nil {
		return Node{}, err
	}

	return root, nil
}

func PlainText(doc json.RawMessage) string {
	root, err := Parse(bytes.TrimSpace(doc))

	if err != nil {
		return ""
	}

	return strings.Join(strings.Fields(plainText(root)), " ")
}

func isInline(nodeType string) bool {
	return slices.Contains(inlineTypes, nodeType)
}

func (n Node) attrString(key string) string {
	switch value := n.Attrs[key].(type) {
	case string:
		return value
	case float64:
		return strconv.FormatFloat(value, 'f', -1, 64)
	}

	return ""
}

func (n Node) attrInt(key string) (int, bool) {
	switch value := n.Attrs[key].(type) {
	case float64:
		return int(value), true
	case string:
		parsed, err := strconv.Atoi(value)

		return parsed, err == nil
	}

	return 0, false
}

func linkHref(marks []Mark) string {
	for _, mark := range marks {
		if mark.Type != "link" {
			continue
		}

		href, _ := mark.Attrs["href"].(string)

		return href
	}

	return ""
}

func plainText(node Node) string {
	if node.Text != "" {
		return node.Text
	}

	if len(node.Content) == 0 {
		return node.attrString("text")
	}

	var text strings.Builder

	for _, child := range node.Content {
		part := plainText(child)

		if part == "" {
			continue
		}

		if text.Len() > 0 && !isInline(child.Type) {
			text.WriteString(" ")
		}

		text.WriteString(part)
	}

	return text.String()
}
