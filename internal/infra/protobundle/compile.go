package protobundle

import (
	"context"
	"os"
	"sort"

	"github.com/bufbuild/protocompile/experimental/fdp"
	"github.com/bufbuild/protocompile/experimental/incremental"
	"github.com/bufbuild/protocompile/experimental/incremental/queries"
	"github.com/bufbuild/protocompile/experimental/ir"
	"github.com/bufbuild/protocompile/experimental/report"
	"github.com/bufbuild/protocompile/experimental/source"
	"github.com/cockroachdb/errors"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

// CompileParams configures the protocompile compilation.
type CompileParams struct {
	Roots   []string        // import roots for resolver
	Files   []string        // relative paths to compile
	Openers []source.Opener // additional sources after filesystem roots and well-known types
}

// Compile produces a FileDescriptorSet from discovered proto files.
// The returned descriptor set contains all compiled files and their transitive dependencies,
// sorted by file name for deterministic output.
func Compile(ctx context.Context, params CompileParams) (*descriptorpb.FileDescriptorSet, error) {
	if len(params.Files) == 0 {
		return nil, errors.New("no files to compile")
	}

	openers := make(source.Openers, 0, len(params.Roots)+1)
	for _, root := range params.Roots {
		openers = append(openers, &source.FS{FS: os.DirFS(root)})
	}

	openers = append(openers, source.WKTs())
	openers = append(openers, params.Openers...)

	compiled, diagnostics, err := incremental.Run(ctx, incremental.New(), queries.FDS{
		Opener:    &openers,
		Session:   new(ir.Session),
		Workspace: source.NewWorkspace(params.Files...),
		Options:   fdp.Options{},
	})
	if err != nil {
		return nil, errors.Wrap(err, "protocompile failed")
	}

	if compiled[0].Fatal != nil {
		return nil, errors.Wrap(compiled[0].Fatal, "protocompile failed")
	}

	diagnosticText, errorCount, _ := (report.Renderer{}).RenderString(diagnostics)
	if errorCount > 0 {
		return nil, errors.Newf("protocompile failed: %s", diagnosticText)
	}

	descriptors := compiled[0].Value.GetFile()
	// Sort by file name for deterministic output.
	sort.Slice(descriptors, func(i, j int) bool {
		return descriptors[i].GetName() < descriptors[j].GetName()
	})

	fds := &descriptorpb.FileDescriptorSet{File: descriptors}

	encoded, err := proto.Marshal(fds)
	if err != nil {
		return nil, errors.Wrap(err, "failed to encode descriptor set")
	}

	err = proto.Unmarshal(encoded, fds)
	if err != nil {
		return nil, errors.Wrap(err, "failed to normalize descriptor set options")
	}

	return fds, nil
}
