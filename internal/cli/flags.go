package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// kind is how a parameter is written on the command line.
type kind int

const (
	kString  kind = iota
	kInt          // an integer
	kNumber       // any number
	kBool         // bare flag, or --flag=false
	kStrings      // repeatable
	kJSON         // an object or a list of objects, as JSON
	kAny          // JSON if it parses, otherwise a string
)

// param is one tool parameter and its flag.
type param struct {
	Name     string // as in the tool's input, such as start_line
	Kind     kind
	Desc     string
	Required bool
}

// tool is one MCP tool as a command.
type tool struct {
	Name        string
	Description string
	ReadOnly    bool
	InputSchema any
	params      []*param
	// positional are the required text parameters, in order: arguments
	// without a flag fill them.
	positional []*param
}

// schema is the part of JSON Schema the tools' inputs use. Nested schemas
// stay raw: one can be a bare true, and only the top two levels matter here.
type schema struct {
	Type        json.RawMessage            `json:"type"`
	Description string                     `json:"description"`
	Properties  map[string]json.RawMessage `json:"properties"`
	Required    []string                   `json:"required"`
	Items       json.RawMessage            `json:"items"`
}

// sub decodes a nested schema; a boolean schema has no type.
func sub(raw json.RawMessage) *schema {
	var s schema
	_ = json.Unmarshal(raw, &s)
	return &s
}

// typeName returns the schema's type, ignoring "null" in a list of types.
func (s *schema) typeName() string {
	var one string
	if json.Unmarshal(s.Type, &one) == nil {
		return one
	}
	var many []string
	_ = json.Unmarshal(s.Type, &many)
	for _, t := range many {
		if t != "null" {
			return t
		}
	}
	return ""
}

// reserved are the flags every command has; no parameter may use them.
var reserved = []string{"json", "help", "h"}

func newTool(mt *mcp.Tool) (*tool, error) {
	raw, err := json.Marshal(mt.InputSchema)
	if err != nil {
		return nil, err
	}
	var sc schema
	if err := json.Unmarshal(raw, &sc); err != nil {
		return nil, fmt.Errorf("tool %s: input schema: %w", mt.Name, err)
	}
	t := &tool{Name: mt.Name, Description: mt.Description, InputSchema: mt.InputSchema}
	t.ReadOnly = mt.Annotations != nil && mt.Annotations.ReadOnlyHint
	for name, rawProp := range sc.Properties {
		ps := sub(rawProp)
		if slices.Contains(reserved, name) {
			return nil, fmt.Errorf("tool %s: parameter %q clashes with a command flag", mt.Name, name)
		}
		p := &param{Name: name, Desc: ps.Description, Required: slices.Contains(sc.Required, name)}
		switch ps.typeName() {
		case "string":
			p.Kind = kString
		case "integer":
			p.Kind = kInt
		case "number":
			p.Kind = kNumber
		case "boolean":
			p.Kind = kBool
		case "array":
			p.Kind = kJSON
			if sub(ps.Items).typeName() == "string" {
				p.Kind = kStrings
			}
		case "":
			p.Kind = kAny
		default:
			p.Kind = kJSON
		}
		t.params = append(t.params, p)
	}
	// Required parameters first, in the schema's order; then the rest by
	// name, with the vault last.
	rank := func(p *param) int {
		switch {
		case p.Required:
			return slices.Index(sc.Required, p.Name)
		case p.Name == "vault":
			return len(sc.Required) + 1
		}
		return len(sc.Required)
	}
	slices.SortFunc(t.params, func(a, b *param) int {
		if d := rank(a) - rank(b); d != 0 {
			return d
		}
		return strings.Compare(a.Name, b.Name)
	})
	for _, p := range t.params {
		if p.Required && p.Kind == kString {
			t.positional = append(t.positional, p)
		}
	}
	return t, nil
}

func (t *tool) param(flag string) *param {
	name := toolName(flag)
	for _, p := range t.params {
		if p.Name == name {
			return p
		}
	}
	return nil
}

// flagWord matches -name, --name and --name=value.
var flagWord = regexp.MustCompile(`^--?[A-Za-z][A-Za-z0-9_-]*(=(?s:.*))?$`)

// parsed is a tool command line.
type parsed struct {
	input map[string]any
	json  bool
	help  bool
}

// parse reads a tool's arguments into its MCP input. A value of "-" is read
// from stdin.
func (t *tool) parse(args []string, stdin io.Reader) (*parsed, error) {
	p := &parsed{input: map[string]any{}}
	stdinUsed := false
	value := func(flag, v string) (string, error) {
		if v != "-" {
			return v, nil
		}
		if stdinUsed {
			return "", usagef("--%s: stdin (-) can be used for one value only", flag)
		}
		stdinUsed = true
		b, err := io.ReadAll(stdin)
		if err != nil {
			return "", fmt.Errorf("stdin: %w", err)
		}
		return string(b), nil
	}
	var positional []string
	flags := true
	for i := 0; i < len(args); i++ {
		a := args[i]
		// Only a flag-shaped word is a flag, so text such as "- item" or
		// "-5" is an argument.
		if !flags || (a != "--" && !flagWord.MatchString(a)) {
			positional = append(positional, a)
			continue
		}
		if a == "--" {
			flags = false
			continue
		}
		name, val, hasVal := strings.Cut(strings.TrimLeft(a, "-"), "=")
		switch name {
		case "help", "h":
			p.help = true
			continue
		case "json":
			p.json = true
			continue
		}
		pm := t.param(name)
		if pm == nil {
			return nil, usagef("%s has no flag %s; its flags are: %s", commandName(t.Name), a, t.flagList())
		}
		flag := commandName(pm.Name)
		if pm.Kind == kBool {
			b := true
			if hasVal {
				var err error
				if b, err = strconv.ParseBool(val); err != nil {
					return nil, usagef("--%s: %q is not true or false", flag, val)
				}
			}
			p.input[pm.Name] = b
			continue
		}
		if !hasVal {
			if i++; i == len(args) {
				return nil, usagef("--%s needs a value", flag)
			}
			val = args[i]
		}
		val, err := value(flag, val)
		if err != nil {
			return nil, err
		}
		if err := pm.set(p.input, val); err != nil {
			return nil, err
		}
	}
	// Arguments without a flag fill the required text parameters not
	// already given, in order.
	var open []*param
	for _, pm := range t.positional {
		if _, ok := p.input[pm.Name]; !ok {
			open = append(open, pm)
		}
	}
	if len(positional) > len(open) {
		return nil, usagef("unexpected argument %q\n%s", positional[len(open)], t.usage())
	}
	for i, a := range positional {
		val, err := value(commandName(open[i].Name), a)
		if err != nil {
			return nil, err
		}
		p.input[open[i].Name] = val
	}
	return p, nil
}

// set stores a flag's value in the tool input.
func (pm *param) set(input map[string]any, val string) error {
	flag := commandName(pm.Name)
	switch pm.Kind {
	case kString:
		input[pm.Name] = val
	case kInt:
		n, err := strconv.ParseInt(strings.TrimSpace(val), 10, 64)
		if err != nil {
			return usagef("--%s: %q is not a whole number", flag, val)
		}
		input[pm.Name] = n
	case kNumber:
		f, err := strconv.ParseFloat(strings.TrimSpace(val), 64)
		if err != nil {
			return usagef("--%s: %q is not a number", flag, val)
		}
		input[pm.Name] = f
	case kStrings:
		list, _ := input[pm.Name].([]string)
		input[pm.Name] = append(list, val)
	case kJSON:
		var v any
		if err := json.Unmarshal([]byte(val), &v); err != nil {
			return usagef("--%s takes JSON: %v", flag, err)
		}
		input[pm.Name] = v
	case kAny:
		var v any
		if json.Unmarshal([]byte(val), &v) != nil {
			v = val
		}
		input[pm.Name] = v
	}
	return nil
}

func (t *tool) flagList() string {
	names := make([]string, 0, len(t.params)+1)
	for _, p := range t.params {
		names = append(names, "--"+commandName(p.Name))
	}
	return strings.Join(append(names, "--json"), ", ")
}

func (t *tool) usage() string {
	var b strings.Builder
	b.WriteString("usage: obs-mcp " + commandName(t.Name))
	for _, p := range t.positional {
		b.WriteString(" " + strings.ToUpper(p.Name))
	}
	if len(t.params) > len(t.positional) {
		b.WriteString(" [flags]")
	}
	return b.String()
}

// help describes the command and its flags.
func (t *tool) help() string {
	var b strings.Builder
	b.WriteString(t.Description + "\n\n" + t.usage() + "\n\nFlags:\n")
	type row struct{ flag, desc string }
	rows := make([]row, 0, len(t.params)+1)
	for _, p := range t.params {
		f := "--" + commandName(p.Name)
		switch p.Kind {
		case kString, kAny:
			f += " TEXT"
		case kInt, kNumber:
			f += " N"
		case kStrings:
			f += " TEXT ..."
		case kJSON:
			f += " JSON"
		}
		d := p.Desc
		switch {
		case p.Required && slices.Contains(t.positional, p):
			d += " (required; or give it without the flag)"
		case p.Required:
			d += " (required)"
		case p.Kind == kStrings:
			d += " (repeat the flag for more)"
		}
		rows = append(rows, row{f, d})
	}
	rows = append(rows, row{"--json", "print the structured result as JSON"})
	width := 0
	for _, r := range rows {
		width = max(width, len(r.flag))
	}
	for _, r := range rows {
		fmt.Fprintf(&b, "  %-*s  %s\n", width, r.flag, r.desc)
	}
	b.WriteString("\nA value of - is read from stdin. obs-mcp call " + t.Name + " takes the same input as one JSON object.\n")
	return b.String()
}
