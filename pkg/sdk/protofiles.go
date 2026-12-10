package sdk

import (
	"context"
	"fmt"
	"path/filepath"

	"google.golang.org/protobuf/types/descriptorpb"

	"github.com/bavix/gripmock/v3/internal/infra/protobundle"
)

// compileProtoFiles compiles .proto source files into a FileDescriptorSet
// (including all transitive dependencies), with protoc's standard well-known-type
// imports available. Each file's directory becomes an import root so sibling
// imports resolve. Returns nil for an empty input.
func compileProtoFiles(ctx context.Context, paths []string) (*descriptorpb.FileDescriptorSet, error) {
	if len(paths) == 0 {
		return &descriptorpb.FileDescriptorSet{}, nil
	}

	rootSeen := make(map[string]bool, len(paths))
	roots := make([]string, 0, len(paths))
	files := make([]string, 0, len(paths))

	for _, p := range paths {
		dir := filepath.Dir(p)
		if !rootSeen[dir] {
			rootSeen[dir] = true
			roots = append(roots, dir)
		}

		files = append(files, filepath.Base(p))
	}

	compiled, err := protobundle.Compile(ctx, protobundle.CompileParams{
		Roots: roots,
		Files: files,
	})
	if err != nil {
		return nil, fmt.Errorf("gripmock: WithProtoFiles compile failed: %w", err)
	}

	return compiled, nil
}
