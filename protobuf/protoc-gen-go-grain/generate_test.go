package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"testing"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

func TestGenerateFileMethodIdentity(t *testing.T) {
	// The skipped streaming method must not renumber unary wire identities.
	file := &descriptorpb.FileDescriptorProto{
		Name: proto.String("identity.proto"), Package: proto.String("identity"), Syntax: proto.String("proto3"),
		Options:     &descriptorpb.FileOptions{GoPackage: proto.String("example.com/identity")},
		MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Request")}, {Name: proto.String("Response")}},
		Service: []*descriptorpb.ServiceDescriptorProto{
			{Name: proto.String("Greeter"), Method: []*descriptorpb.MethodDescriptorProto{
				{Name: proto.String("Stream"), InputType: proto.String(".identity.Request"), OutputType: proto.String(".identity.Response"), ServerStreaming: proto.Bool(true)},
				{Name: proto.String("Hello"), InputType: proto.String(".identity.Request"), OutputType: proto.String(".identity.Response")},
			}},
			{Name: proto.String("Worker"), Method: []*descriptorpb.MethodDescriptorProto{
				{Name: proto.String("Run"), InputType: proto.String(".identity.Request"), OutputType: proto.String(".identity.Response")},
			}},
		},
	}
	gen, err := (protogen.Options{}).New(&pluginpb.CodeGeneratorRequest{ProtoFile: []*descriptorpb.FileDescriptorProto{file}, FileToGenerate: []string{"identity.proto"}})
	if err != nil {
		t.Fatal(err)
	}
	generateFile(gen, gen.Files[0])
	response := gen.Response()
	if response.GetError() != "" || len(response.File) != 1 {
		t.Fatalf("generation failed: %v", response)
	}
	generated, err := parser.ParseFile(token.NewFileSet(), "identity_grain.pb.go", response.File[0].GetContent(), 0)
	if err != nil {
		t.Fatal(err)
	}
	var requests, dispatch, kinds []string
	ast.Inspect(generated, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.KeyValueExpr:
			if key, ok := node.Key.(*ast.Ident); ok && key.Name == "MethodIndex" {
				requests = append(requests, formatNode(t, node.Value))
			}
		case *ast.SwitchStmt:
			if tag, ok := node.Tag.(*ast.SelectorExpr); ok && tag.Sel.Name == "MethodIndex" {
				for _, stmt := range node.Body.List {
					for _, index := range stmt.(*ast.CaseClause).List {
						dispatch = append(dispatch, formatNode(t, index))
					}
				}
			}
		case *ast.CallExpr:
			if fn, ok := node.Fun.(*ast.SelectorExpr); ok && formatNode(t, fn) == "cluster.NewKind" {
				kinds = append(kinds, formatNode(t, node.Args[0]))
			}
		}
		return true
	})
	if want := []string{"1", "0"}; !reflect.DeepEqual(requests, want) || !reflect.DeepEqual(dispatch, want) {
		t.Fatalf("client/server method indexes = %v / %v, want %v", requests, dispatch, want)
	}
	if want := []string{`"Greeter"`, `"Greeter"`, `"Worker"`, `"Worker"`}; !reflect.DeepEqual(kinds, want) {
		t.Fatalf("kind identities = %v, want %v", kinds, want)
	}
}

func Test_toCamel(t *testing.T) {
	type args struct {
		s string
	}
	tests := []struct {
		name string
		args args
		want string
	}{
		{
			name: "snake1",
			args: args{"SYSTEM_ERROR"},
			want: "SystemError",
		},
		{
			name: "snake2",
			args: args{"System_Error"},
			want: "SystemError",
		},
		{
			name: "snake3",
			args: args{"system_error"},
			want: "SystemError",
		},
		{
			name: "snake4",
			args: args{"System_error"},
			want: "SystemError",
		},
		{
			name: "upper1",
			args: args{"UNKNOWN"},
			want: "Unknown",
		},
		{
			name: "camel1",
			args: args{"SystemError"},
			want: "SystemError",
		},
		{
			name: "camel2",
			args: args{"systemError"},
			want: "SystemError",
		},
		{
			name: "lower1",
			args: args{"system"},
			want: "System",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := toCamel(tt.args.s); got != tt.want {
				t.Errorf("toCamel() = %v, want %v", got, tt.want)
			}
		})
	}
}
