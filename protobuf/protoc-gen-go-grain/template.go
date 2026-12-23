package main

import (
	"bytes"
	_ "embed"
	"strings"
	"sync"
	"text/template"

	"github.com/asynkron/protoactor-go/protobuf/protoc-gen-go-grain/options"
)

//go:embed templates/grain.tmpl
var grainTemplate string

//go:embed templates/error.tmpl
var errorTemplate string

// Parsed templates are immutable after construction. Each execution below owns
// its buffer, so concurrent renders cannot mix output or retain another input.
var parsedGrainTemplate = sync.OnceValue(func() *template.Template {
	return template.Must(template.New("grain").Parse(strings.TrimSpace(grainTemplate)))
})

var parsedErrorTemplate = sync.OnceValue(func() *template.Template {
	return template.Must(template.New("error").Parse(strings.TrimSpace(errorTemplate)))
})

type serviceDesc struct {
	Name    string // Greeter
	Methods []*methodDesc
}

type methodDesc struct {
	Name    string
	Input   string
	Output  string
	Index   int
	Options *options.MethodOptions
}

type errorDesc struct {
	Name       string
	Value      string
	CamelValue string
	Comment    string
	HasComment bool
}

type errorsWrapper struct {
	Errors []*errorDesc
}

func (es *errorsWrapper) execute() string {
	buf := new(bytes.Buffer)
	if err := parsedErrorTemplate().Execute(buf, es); err != nil {
		panic(err)
	}

	return strings.Trim(buf.String(), "\r\n")
}

func (s *serviceDesc) execute() string {
	buf := new(bytes.Buffer)
	if err := parsedGrainTemplate().Execute(buf, s); err != nil {
		panic(err)
	}

	return strings.Trim(buf.String(), "\r\n")
}
