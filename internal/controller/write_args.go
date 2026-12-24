package controller

import (
	"errors"
	"flag"
	"io"
	"strings"

	"agentrelay/internal/protocol"
)

// ParseWrite requires one explicit content source. A misplaced option must never truncate a file.
func ParseWrite(fs *flag.FlagSet, args []string, stdin io.Reader) (protocol.WriteFileReq, error) {
	var req protocol.WriteFileReq
	var supplied bool
	fs.Func("content", "text to write (use --content= to explicitly clear)", func(s string) error {
		if supplied {
			return errors.New("duplicate --content")
		}
		supplied = true
		req.Content = s
		return nil
	})
	fromStdin := fs.Bool("stdin", false, "read from stdin")
	fs.BoolVar(&req.Append, "append", false, "append instead of overwrite")
	if err := fs.Parse(args); err != nil {
		return req, err
	}
	if fs.NArg() != 1 || strings.TrimSpace(fs.Arg(0)) == "" || supplied == *fromStdin {
		return req, errors.New("usage: write (--content TEXT | --stdin) [--append] <remote_path> (options before path)")
	}
	if *fromStdin {
		data, err := io.ReadAll(stdin)
		if err != nil {
			return req, err
		}
		if len(data) == 0 {
			return req, errors.New("empty stdin; use --content= to explicitly clear a file")
		}
		req.Content = string(data)
	}
	req.Path = fs.Arg(0)
	req.MkdirParents = true
	return req, nil
}
