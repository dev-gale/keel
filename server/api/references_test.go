package api_test

import (
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"gopkg.in/yaml.v3"
)

type location struct {
	file string
	*yaml.Node
}

type documents map[string]*yaml.Node

func TestReferenceResolution(t *testing.T) {
	const fragment = "modules/sample.yaml"
	const source = `paths:
  /things/{id}:
    get: true
nested:
  a~b/c:
    - value
  ~1: literal
`
	node, err := openDocument(fstest.MapFS{fragment: {Data: []byte(source)}}, fragment)
	if err != nil {
		t.Fatal(err)
	}
	docs := documents{fragment: node}
	tests := []struct {
		from, ref, want string
	}{
		{entryFile, "./modules/sample.yaml#/paths/~1things~1%7Bid%7D/get", "true"},
		{fragment, "#/nested/a~0b~1c/0", "value"},
		{fragment, "#/nested/~01", "literal"},
		{entryFile, "./modules/missing.yaml#/paths", ""},
		{entryFile, "./modules/sample.yaml#/path/absent", ""},
		{fragment, "#/nested/a~2b", ""},
		{fragment, "#/nested/a~0b~1c/00", ""},
		{fragment, "#/nested/a~0b~1c/1", ""},
		{fragment, "#nested", ""},
		{fragment, "https://example.com/sample.yaml#/nested", ""},
		{fragment, "../../sample.yaml#/nested", ""},
	}
	for _, tc := range tests {
		t.Run(tc.ref, func(t *testing.T) {
			target, err := docs.resolve(tc.from, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: tc.ref})
			if tc.want == "" {
				if err == nil {
					t.Fatal("invalid ref resolved unexpectedly")
				}
				return
			}
			if err != nil || scalar(target.Node) != tc.want {
				t.Fatalf("want %q, got %q (%v)", tc.want, scalar(target.Node), err)
			}
		})
	}
}

func openDocument(fsys fs.FS, name string) (*yaml.Node, error) {
	file, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	decoder := yaml.NewDecoder(file)
	var doc yaml.Node
	if err := decoder.Decode(&doc); err != nil {
		return nil, err
	}
	if err := decoder.Decode(new(yaml.Node)); err != io.EOF {
		return nil, fmt.Errorf("expected exactly one YAML document, trailing decode: %v", err)
	}
	if len(doc.Content) != 1 || !isMap(doc.Content[0]) {
		return nil, fmt.Errorf("expected a YAML mapping at the document root")
	}
	return doc.Content[0], nil
}

var invalidPointerEscape = regexp.MustCompile(`~(?:[^01]|$)`)
var pointerUnescape = strings.NewReplacer("~1", "/", "~0", "~")

// Resolve against the file that contains the reference, not against the entry.
// The published spec is self-contained: no absolute paths or remote documents.
func (docs documents) resolve(source string, ref *yaml.Node) (location, error) {
	if ref.Kind != yaml.ScalarNode || ref.Tag != "!!str" || ref.Value == "" {
		return location{}, fmt.Errorf("$ref must be a nonempty string")
	}
	u, err := url.Parse(ref.Value)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Opaque != "" ||
		u.RawQuery != "" || u.ForceQuery || strings.HasPrefix(u.Path, "/") {
		return location{}, fmt.Errorf("$ref %q must be a local relative URI", ref.Value)
	}
	file := source
	if u.Path != "" {
		file = path.Join(path.Dir(source), u.Path)
	}
	node := docs[file]
	if node == nil {
		return location{}, fmt.Errorf("$ref %q: target document %q does not exist in the spec", ref.Value, file)
	}

	// url.Parse has already percent-decoded the fragment; now apply RFC 6901.
	if u.Fragment == "" {
		return location{file, node}, nil
	}
	pointer, ok := strings.CutPrefix(u.Fragment, "/")
	if !ok {
		return location{}, fmt.Errorf("$ref %q: expected a JSON pointer", ref.Value)
	}
	for _, token := range strings.Split(pointer, "/") {
		if invalidPointerEscape.MatchString(token) {
			return location{}, fmt.Errorf("$ref %q: invalid JSON pointer escape in %q", ref.Value, token)
		}
		key := pointerUnescape.Replace(token)
		switch node.Kind {
		case yaml.MappingNode:
			node = field(node, key)
		case yaml.SequenceNode:
			index, err := strconv.Atoi(key)
			if err != nil || index < 0 || index >= len(node.Content) || strconv.Itoa(index) != key {
				return location{}, fmt.Errorf("$ref %q: invalid JSON pointer array index %q", ref.Value, key)
			}
			node = node.Content[index]
		default:
			node = nil
		}
		if node == nil {
			return location{}, fmt.Errorf("$ref %q: JSON pointer segment %q does not exist in %s", ref.Value, key, file)
		}
	}
	return location{file, node}, nil
}

// Follow Reference Objects where a concrete object is needed for a check.
func (docs documents) dereference(target location) (location, error) {
	seen := make(map[location]bool)
	for ref := field(target.Node, "$ref"); ref != nil; ref = field(target.Node, "$ref") {
		if seen[target] {
			return location{}, fmt.Errorf("cyclic Reference Object at %s:%d", target.file, target.Line)
		}
		seen[target] = true
		var err error
		target, err = docs.resolve(target.file, ref)
		if err != nil {
			return location{}, err
		}
	}
	return target, nil
}

// Walk every document independently rather than recursively expanding refs:
// schemas such as Menu legitimately refer to themselves.
func (docs documents) checkYAML(t *testing.T, file string, node *yaml.Node) {
	t.Helper()
	if node.Kind == yaml.ScalarNode && retiredTerms.MatchString(node.Value) {
		t.Errorf("%s:%d: retired tenant or configuration term: %q", file, node.Line, node.Value)
	}
	for _, comment := range []string{node.HeadComment, node.LineComment, node.FootComment} {
		if retiredTerms.MatchString(comment) {
			t.Errorf("%s:%d: retired tenant or configuration term in comment: %q", file, node.Line, comment)
		}
	}
	if node.Kind == yaml.MappingNode {
		seen := make(map[string]bool)
		for i := 0; i < len(node.Content); i += 2 {
			key, value := node.Content[i], node.Content[i+1]
			if key.Kind != yaml.ScalarNode || key.Tag != "!!str" {
				t.Errorf("%s:%d: expected a string mapping key", file, key.Line)
			}
			if seen[key.Value] {
				t.Errorf("%s:%d: duplicate YAML key %q", file, key.Line, key.Value)
			}
			seen[key.Value] = true
			if key.Value == "$ref" {
				if _, err := docs.resolve(file, value); err != nil {
					t.Errorf("%s:%d: %v", file, value.Line, err)
				}
			}
		}
	}
	if node.Kind == yaml.AliasNode {
		t.Errorf("%s:%d: use OpenAPI $ref instead of YAML aliases", file, node.Line)
	}
	for _, child := range node.Content {
		docs.checkYAML(t, file, child)
	}
}

var retiredTerms = regexp.MustCompile(`(?i)tenant|租户|切租|套餐|\brls\b|platform[_. -]?(session|super[_. -]?admin)|package[_. -]?id|(?:runtime|control)[_. -]?dsn|(?:auto[_. -]?migrate|migrate[_. -]?on[_. -]?start)`)

func isMap(node *yaml.Node) bool {
	return node != nil && node.Kind == yaml.MappingNode
}

func field(node *yaml.Node, name string) *yaml.Node {
	if isMap(node) {
		for i := 0; i < len(node.Content); i += 2 {
			if node.Content[i].Value == name {
				return node.Content[i+1]
			}
		}
	}
	return nil
}

func scalar(node *yaml.Node) string {
	if node != nil && node.Kind == yaml.ScalarNode {
		return node.Value
	}
	return ""
}
