package main

import (
	"bytes"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"reflect"
	"testing"

	"github.com/asynkron/protoactor-go/protobuf/protoc-gen-go-grain/options"
)

func TestServiceRendering(t *testing.T) {
	tests := []struct {
		service    serviceDesc
		signatures map[string]string
		indexes    map[string][]string
	}{
		{
			service: serviceDesc{Name: "Greeter", Methods: []*methodDesc{
				{Name: "Hello", Input: "HelloRequest", Output: "HelloResponse", Index: 0, Options: &options.MethodOptions{}},
			}},
			signatures: map[string]string{
				"Greeter.Hello":             "func(*HelloRequest, cluster.GrainContext) (*HelloResponse, error)",
				"*GreeterGrainClient.Hello": "func(*HelloRequest, ...cluster.GrainCallOption) (*HelloResponse, error)",
			},
			indexes: map[string][]string{"*GreeterGrainClient.Hello": {"0"}},
		},
		{
			service: serviceDesc{Name: "Worker", Methods: []*methodDesc{
				{Name: "Run", Input: "WorkRequest", Output: "WorkResponse", Index: 2, Options: &options.MethodOptions{Reenterable: true, Future: true}},
			}},
			signatures: map[string]string{
				"Worker.Run":                   "func(*WorkRequest, func(*WorkResponse), func(error), cluster.GrainContext) error",
				"*WorkerGrainClient.Run":       "func(*WorkRequest, ...cluster.GrainCallOption) (*WorkResponse, error)",
				"*WorkerGrainClient.RunFuture": "func(*WorkRequest, ...cluster.GrainCallOption) (actor.Future, error)",
			},
			indexes: map[string][]string{"*WorkerGrainClient.Run": {"2"}, "*WorkerGrainClient.RunFuture": {"2"}},
		},
	}
	for _, test := range tests {
		t.Run(test.service.Name, func(t *testing.T) {
			t.Parallel()
			// Check each render against a fixed public contract, including absence
			// of the other service and options. No expected output is generated.
			file := parseRendered(t, test.service.execute())
			signatures := make(map[string]string)
			indexes := make(map[string][]string)
			for _, decl := range file.Decls {
				switch decl := decl.(type) {
				case *ast.GenDecl:
					for _, spec := range decl.Specs {
						typ, ok := spec.(*ast.TypeSpec)
						if !ok {
							continue
						}
						iface, ok := typ.Type.(*ast.InterfaceType)
						if !ok {
							continue
						}
						for _, method := range iface.Methods.List {
							name := method.Names[0].Name
							if name != "Init" && name != "Terminate" && name != "ReceiveDefault" {
								signatures[typ.Name.Name+"."+name] = formatSignature(t, method.Type.(*ast.FuncType))
							}
						}
					}
				case *ast.FuncDecl:
					if decl.Recv == nil {
						continue
					}
					name := formatNode(t, decl.Recv.List[0].Type) + "." + decl.Name.Name
					if decl.Name.Name == "Receive" || decl.Name.Name == "onError" {
						continue
					}
					signatures[name] = formatSignature(t, decl.Type)
					ast.Inspect(decl.Body, func(node ast.Node) bool {
						field, ok := node.(*ast.KeyValueExpr)
						if ok && formatNode(t, field.Key) == "MethodIndex" {
							indexes[name] = append(indexes[name], formatNode(t, field.Value))
						}
						return true
					})
				}
			}
			if !reflect.DeepEqual(signatures, test.signatures) {
				t.Fatalf("generated API = %v, want %v", signatures, test.signatures)
			}
			if !reflect.DeepEqual(indexes, test.indexes) {
				t.Fatalf("request method indexes = %v, want %v", indexes, test.indexes)
			}
		})
	}
}

func TestErrorRendering(t *testing.T) {
	for _, test := range []struct {
		value string
		camel string
	}{
		{value: "USER_NOT_FOUND", camel: "UserNotFound"},
		{value: "CONTENT_MISSING", camel: "ContentMissing"},
	} {
		t.Run(test.value, func(t *testing.T) {
			t.Parallel()
			errors := errorsWrapper{Errors: []*errorDesc{{Name: "ErrorReason", Value: test.value, CamelValue: test.camel}}}
			file := parseRendered(t, errors.execute())
			signatures := make(map[string]string)
			reasons := make(map[string]string)
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok {
					continue
				}
				signatures[fn.Name.Name] = formatSignature(t, fn.Type)
				ast.Inspect(fn.Body, func(node ast.Node) bool {
					call, ok := node.(*ast.CallExpr)
					if !ok {
						return true
					}
					selector, ok := call.Fun.(*ast.SelectorExpr)
					if ok && selector.Sel.Name == "String" {
						reasons[fn.Name.Name] = formatNode(t, selector.X)
					}
					return true
				})
			}
			wantSignatures := map[string]string{
				"Err" + test.camel: "func(string, ...interface{}) *cluster.GrainErrorResponse",
				"Is" + test.camel:  "func(error) bool",
			}
			wantReasons := map[string]string{"Err" + test.camel: "ErrorReason_" + test.value, "Is" + test.camel: "ErrorReason_" + test.value}
			if !reflect.DeepEqual(signatures, wantSignatures) || !reflect.DeepEqual(reasons, wantReasons) {
				t.Fatalf("generated errors = %v / %v, want %v / %v", signatures, reasons, wantSignatures, wantReasons)
			}
		})
	}
}

func formatSignature(t *testing.T, signature *ast.FuncType) string {
	t.Helper()
	// Parameter names are implementation details, not Go type compatibility.
	for _, fields := range []*ast.FieldList{signature.Params, signature.Results} {
		if fields != nil {
			for _, field := range fields.List {
				field.Names = nil
			}
		}
	}
	return formatNode(t, signature)
}

func parseRendered(t *testing.T, source string) *ast.File {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "grain.go", "package generated\n"+source, 0)
	if err != nil {
		t.Fatal(err)
	}
	return file
}

func formatNode(t *testing.T, node ast.Node) string {
	t.Helper()
	var output bytes.Buffer
	if err := format.Node(&output, token.NewFileSet(), node); err != nil {
		t.Fatal(err)
	}
	return output.String()
}
