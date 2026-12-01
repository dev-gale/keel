package api_test

import (
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const entryFile = "openapi.yaml"

func TestOpenAPI(t *testing.T) {
	fsys := os.DirFS(".")
	fragments, err := fs.Glob(fsys, "modules/*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	files := append([]string{entryFile}, fragments...)
	docs := make(documents, len(files))
	for _, file := range files {
		node, err := openDocument(fsys, file)
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		docs[file] = node
	}
	for _, file := range files {
		docs.checkYAML(t, file, docs[file])
	}
	if t.Failed() {
		t.FailNow() // Do not interpret ambiguous documents with duplicate keys.
	}

	paths := field(docs[entryFile], "paths")
	if !isMap(paths) || len(paths.Content) == 0 {
		t.Fatal("entry must declare a nonempty paths mapping")
	}
	indexed := make(map[string]location)
	shapes := make(map[string]string)
	for i := 0; i < len(paths.Content); i += 2 {
		route, item := paths.Content[i].Value, paths.Content[i+1]
		if !isMap(item) || len(item.Content) != 2 || field(item, "$ref") == nil {
			t.Errorf("%s: entry path must be a single Path Item $ref", route)
			continue
		}
		target, err := docs.resolve(entryFile, field(item, "$ref"))
		if err != nil {
			t.Errorf("%s: %v", route, err)
			continue
		}
		if target.file == entryFile || target.Node != field(field(docs[target.file], "paths"), route) {
			t.Errorf("%s: $ref must point to the same path in a module, not %s:%d", route, target.file, target.Line)
			continue
		}
		indexed[route] = target
		shape := pathVariable.ReplaceAllString(route, "{}")
		if previous, ok := shapes[shape]; ok {
			t.Errorf("ambiguous entry paths %q and %q differ only in parameter names", previous, route)
		}
		shapes[shape] = route
		docs.checkPathItem(t, route, target)
	}
	for _, file := range fragments {
		paths := field(docs[file], "paths")
		if paths == nil {
			continue // A shared component file need not define paths.
		}
		if !isMap(paths) {
			t.Errorf("%s: paths must be a mapping", file)
			continue
		}
		for i := 0; i < len(paths.Content); i += 2 {
			route := paths.Content[i].Value
			if indexed[route] != (location{file, paths.Content[i+1]}) {
				t.Errorf("%s: module path %q is not indexed exactly once by %s", file, route, entryFile)
			}
		}
	}
}

func (docs documents) checkPathItem(t *testing.T, route string, item location) {
	t.Helper()
	vars, err := pathVariables(route)
	if err != nil {
		t.Errorf("%s: %v", route, err)
		return
	}
	if !isMap(item.Node) {
		t.Errorf("%s: Path Item must be a mapping", route)
		return
	}
	common := docs.checkPathParameters(t, route, item.file, field(item.Node, "parameters"), vars)
	operations := 0
	for i := 0; i < len(item.Content); i += 2 {
		method, op := item.Content[i].Value, item.Content[i+1]
		switch method {
		case "summary", "description", "servers", "parameters":
			continue
		case "get", "put", "post", "delete", "options", "head", "patch", "trace":
			operations++
		default:
			if !isExtension(method) {
				t.Errorf("%s: invalid Path Item field or HTTP method %q", route, method)
			}
			continue
		}
		label := method + " " + route
		if !isMap(op) {
			t.Errorf("%s: Operation must be a mapping", label)
			continue
		}
		if responses := field(op, "responses"); !isMap(responses) || len(responses.Content) == 0 {
			t.Errorf("%s: Operation must declare responses", label)
		}
		local := docs.checkPathParameters(t, label, item.file, field(op, "parameters"), vars)
		for name := range vars {
			if !common[name] && !local[name] {
				t.Errorf("%s: missing required path parameter %q", label, name)
			}
		}
	}
	if operations == 0 {
		t.Errorf("%s: Path Item has no operations", route)
	}
}

func (docs documents) checkPathParameters(t *testing.T, label, file string, list *yaml.Node, vars map[string]bool) map[string]bool {
	t.Helper()
	names := make(map[string]bool)
	if list == nil {
		return names
	}
	if list.Kind != yaml.SequenceNode {
		t.Errorf("%s: parameters must be a sequence", label)
		return names
	}
	for _, node := range list.Content {
		param, err := docs.dereference(location{file, node})
		if err != nil || !isMap(param.Node) {
			t.Errorf("%s: invalid Parameter Object at %s:%d (%v)", label, file, node.Line, err)
			continue
		}
		if scalar(field(param.Node, "in")) != "path" {
			continue
		}
		name := scalar(field(param.Node, "name"))
		if names[name] {
			t.Errorf("%s: duplicate path parameter %q", label, name)
		}
		names[name] = true
		if !vars[name] {
			t.Errorf("%s: path parameter %q has no matching template", label, name)
		}
		required := field(param.Node, "required")
		if required == nil || required.Tag != "!!bool" || required.Value != "true" {
			t.Errorf("%s: path parameter %q must set required: true", label, name)
		}
	}
	return names
}

var pathVariable = regexp.MustCompile(`\{([^{}\s/?#]+)\}`)

func pathVariables(route string) (map[string]bool, error) {
	if !strings.HasPrefix(route, "/") || strings.ContainsAny(route, "?#\\ \t\r\n") {
		return nil, fmt.Errorf("expected an absolute path template without query or fragment")
	}
	if strings.ContainsAny(pathVariable.ReplaceAllString(route, ""), "{}") {
		return nil, fmt.Errorf("malformed path template")
	}
	vars := make(map[string]bool)
	for _, match := range pathVariable.FindAllStringSubmatch(route, -1) {
		if vars[match[1]] {
			return nil, fmt.Errorf("repeated path template parameter %q", match[1])
		}
		vars[match[1]] = true
	}
	return vars, nil
}

func isExtension(key string) bool {
	return strings.HasPrefix(key, "x-")
}
