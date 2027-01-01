package main

import (
	"github.com/go-git/go-billy/v5/osfs"
	nfs "github.com/willscott/go-nfs"
	helper "github.com/willscott/go-nfs/helpers"
	"net"
	"os"
)

func main() {
	l, err := net.Listen("tcp", "127.0.0.1:"+os.Args[1])
	if err != nil {
		panic(err)
	}
	root, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	fs := osfs.New(root, osfs.WithBoundOS())
	handler := helper.NewNullAuthHandler(fs)
	panic(nfs.Serve(l, helper.NewCachingHandler(handler, 32)))
}
