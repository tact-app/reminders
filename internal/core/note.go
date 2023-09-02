package core

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

//go:embed Reminder.md
var template []byte

const footer = "[^template]: [[Reminder v1]]"
const maxNote = 1024 * 1024

var errOtherNote = errors.New("ordinary Markdown note")

type document struct {
	item   Item
	path   string
	meta   yaml.Node
	header string
	body   string
	eol    string
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func newDocument() (*document, error) {
	d := &document{eol: "\n"}
	raw := strings.SplitN(string(template), "---\n", 3)
	if err := yaml.Unmarshal([]byte(raw[1]), &d.meta); err != nil {
		return nil, err
	}
	d.item.ID = NewID()
	return d, nil
}

func parseNote(data []byte, name string, now time.Time, loc *time.Location) (*document, error) {
	eol := "\n"
	if bytes.HasPrefix(data, []byte("---\r\n")) {
		eol = "\r\n"
	}
	raw := strings.ReplaceAll(string(data), "\r\n", "\n")
	// Only Tact notes are candidates; other notes may contain arbitrary YAML.
	if !strings.Contains(raw, "\n"+footer) && !strings.Contains(raw, "type/reminder") {
		return nil, errOtherNote
	}
	raw, ok := strings.CutPrefix(raw, "---\n")
	if !ok {
		return nil, invalid("missing frontmatter")
	}
	head, body, ok := strings.Cut(raw, "\n---\n")
	if !ok {
		return nil, invalid("unclosed frontmatter")
	}
	d := &document{path: name, header: head + "\n", body: body, eol: eol}
	if err := yaml.Unmarshal([]byte(head), &d.meta); err != nil {
		return nil, invalid("invalid YAML: %v", err)
	}
	if len(d.meta.Content) != 1 || d.meta.Content[0].Kind != yaml.MappingNode {
		return nil, invalid("expected a frontmatter mapping")
	}
	fields := map[string]*yaml.Node{}
	content := d.meta.Content[0].Content
	for i := 0; i < len(content); i += 2 {
		key := content[i].Value
		if _, dup := fields[key]; dup {
			return nil, invalid("duplicate YAML key %q", key)
		}
		fields[key] = content[i+1]
	}
	trimmed := strings.TrimRight(body, "\n")
	if !strings.HasSuffix(trimmed, "\n"+footer) {
		// Related human notes may refer to Tact, without being managed by it.
		if !hasTag(fields["tags"], "type/reminder") {
			return nil, errOtherNote
		}
		return nil, invalid("expected final template footnote %s", footer)
	}
	withoutFooter := strings.TrimSuffix(trimmed, "\n"+footer)
	first, desc, _ := strings.Cut(strings.TrimLeft(withoutFooter, "\n"), "\n")
	title, ok := strings.CutPrefix(first, "# ")
	if !ok {
		return nil, invalid("expected an H1 title after frontmatter")
	}
	d.item.Title = strings.TrimSpace(title)
	d.item.Description = strings.TrimSuffix(strings.TrimPrefix(desc, "\n"), "\n")
	for _, f := range d.fields() {
		node := fields[f.key]
		if node != nil && node.Tag != "!!null" {
			if node.Kind != yaml.ScalarNode {
				return nil, invalid("%s must be a scalar", f.key)
			}
			*f.value = node.Value
		}
	}
	d.item.ID = strings.ToLower(d.item.ID)
	d.item.Revision = digest(data)
	if err := d.item.evaluate(now, loc); err != nil {
		return nil, err
	}
	return d, nil
}

func hasTag(n *yaml.Node, tag string) bool {
	if n == nil {
		return false
	}
	if n.Value == tag {
		return true
	}
	for _, v := range n.Content {
		if v.Value == tag {
			return true
		}
	}
	return false
}

type field struct {
	key   string
	value *string
}

func (d *document) fields() []field {
	r := &d.item
	return []field{{"uid", &r.ID}, {"start", &r.Start}, {"due", &r.Due}, {"deadline", &r.Deadline}, {"warn", &r.Warn}, {"completed at", &r.CompletedAt}, {"snoozed until", &r.SnoozedUntil}}
}

func (d *document) render(editBody bool) ([]byte, error) {
	root := d.meta.Content[0]
	headerChanged := d.header == ""
	for _, f := range d.fields() {
		var node *yaml.Node
		for i := 0; i < len(root.Content); i += 2 {
			if root.Content[i].Value == f.key {
				node = root.Content[i+1]
				break
			}
		}
		if node == nil {
			if *f.value == "" {
				continue
			}
			node = &yaml.Node{}
			root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: f.key}, node)
		} else if node.Value == *f.value || (node.Tag == "!!null" && *f.value == "") {
			continue
		}
		headerChanged = true
		node.Kind = yaml.ScalarNode
		node.Tag = "!!str"
		node.Value = *f.value
		node.Style = 0
		if *f.value == "" {
			node.Tag = "!!null"
		}
	}
	if headerChanged {
		var buf bytes.Buffer
		enc := yaml.NewEncoder(&buf)
		enc.SetIndent(2)
		if err := enc.Encode(&d.meta); err != nil {
			return nil, err
		}
		if err := enc.Close(); err != nil {
			return nil, err
		}
		d.header = buf.String()
	}
	if editBody {
		d.body = "\n# " + d.item.Title + "\n\n"
		if d.item.Description != "" {
			d.body += d.item.Description + "\n\n"
		}
		d.body += footer + "\n"
	}
	data := []byte(strings.ReplaceAll("---\n"+d.header+"---\n"+d.body, "\n", d.eol))
	if len(data) > maxNote {
		return nil, invalid("note exceeds %d bytes", maxNote)
	}
	return data, nil
}

func noteName(item Item) string {
	// Leave space for the full UUID and extension on filesystems with 255-byte names.
	var b strings.Builder
	for _, r := range item.Title {
		if b.Len() > 100 {
			break
		}
		if strings.ContainsRune("/\\:*?\"<>|#[]^", r) {
			b.WriteRune('-')
		} else {
			b.WriteRune(r)
		}
	}
	title := strings.Trim(b.String(), " .")
	if title == "" {
		title = "Reminder"
	}
	return fmt.Sprintf("%s %s.md", title, item.ID)
}
