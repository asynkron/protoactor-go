#!/bin/bash
protoc -I=. -I=../../../actor --go_out=. --go_opt=paths=source_relative --go-grpc_out=. --go-grpc_opt=paths=source_relative messages.proto
