package pbs

import (
	_ "embed"
	"io/fs"
	"maps"
	"sync"

	"github.com/bufbuild/protocompile"
	"github.com/bufbuild/protocompile/experimental/source"
	"github.com/cockroachdb/errors"
	"github.com/jhump/protoreflect/v2/protoprint"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"

	"github.com/bavix/gripmock/v3/internal/infra/protobundle"
)

//go:embed googleapis.pbs
var googleapis []byte

//go:embed protobuf.pbs
var protobuf []byte

//nolint:gochecknoglobals // memoization has to outlive individual resolvers;
var (
	protobufIndex   = sync.OnceValues(func() (fileIndex, error) { return decodeIndex(protobuf) })
	googleapisIndex = sync.OnceValues(func() (fileIndex, error) { return decodeIndex(googleapis) })
	embeddedSources = sync.OnceValues(newSourceOpener)
)

type fileIndex map[string]*descriptorpb.FileDescriptorProto

func decodeIndex(compressed []byte) (fileIndex, error) {
	fds, err := protobundle.Decode(compressed)
	if err != nil {
		return nil, errors.Wrap(err, "failed to decode embedded descriptor")
	}

	return indexOf([]*descriptorpb.FileDescriptorSet{fds}), nil
}

func indexOf(sets []*descriptorpb.FileDescriptorSet) fileIndex {
	size := 0
	for _, set := range sets {
		size += len(set.GetFile())
	}

	index := make(fileIndex, size)

	for _, set := range sets {
		for _, file := range set.GetFile() {
			if _, seen := index[file.GetName()]; !seen {
				index[file.GetName()] = file
			}
		}
	}

	return index
}

type ThirdPartyResolver struct {
	items []*descriptorpb.FileDescriptorSet

	indexOnce sync.Once
	index     fileIndex

	embedded bool
}

func NewResolver() (*ThirdPartyResolver, error) {
	index, err := protobufIndex()
	if err != nil {
		return nil, err
	}

	return &ThirdPartyResolver{index: index, embedded: true}, nil
}

type embeddedSourceOpener struct {
	files fileIndex
}

func NewSourceOpener() (*embeddedSourceOpener, error) {
	return embeddedSources()
}

func newSourceOpener() (*embeddedSourceOpener, error) {
	protobufFiles, err := protobufIndex()
	if err != nil {
		return nil, err
	}

	googleapisFiles, err := googleapisIndex()
	if err != nil {
		return nil, err
	}

	files := make(map[string]*descriptorpb.FileDescriptorProto, len(protobufFiles)+len(googleapisFiles))
	maps.Copy(files, googleapisFiles)
	maps.Copy(files, protobufFiles)

	return &embeddedSourceOpener{files: files}, nil
}

func (o *embeddedSourceOpener) Open(path string) (*source.File, error) {
	closure, ok := descriptorClosure(path, o.files)
	if !ok {
		return nil, fs.ErrNotExist
	}

	linked, err := protodesc.NewFiles(&descriptorpb.FileDescriptorSet{File: closure})
	if err != nil {
		return nil, errors.Wrapf(err, "failed to link embedded descriptor %s", path)
	}

	descriptor, err := linked.FindFileByPath(path)
	if err != nil {
		return nil, errors.Wrapf(err, "failed to find embedded descriptor %s", path)
	}

	printer := protoprint.Printer{}

	text, err := printer.PrintProtoToString(descriptor)
	if err != nil {
		return nil, errors.Wrapf(err, "failed to print embedded descriptor %s", path)
	}

	return source.NewFile(path, text), nil
}

func descriptorClosure(path string, files fileIndex) ([]*descriptorpb.FileDescriptorProto, bool) {
	closure := make([]*descriptorpb.FileDescriptorProto, 0)
	seen := make(map[string]struct{})

	var add func(string) bool

	add = func(path string) bool {
		if _, ok := seen[path]; ok {
			return true
		}

		file, ok := files[path]
		if !ok {
			return false
		}

		seen[path] = struct{}{}

		for _, dependency := range file.GetDependency() {
			if !add(dependency) {
				return false
			}
		}

		closure = append(closure, file)

		return true
	}

	return closure, add(path)
}

func (p *ThirdPartyResolver) FindFileByPath(path string) (protocompile.SearchResult, error) {
	p.indexOnce.Do(func() {
		if p.index == nil {
			p.index = indexOf(p.items)
		}
	})

	if file, ok := p.index[path]; ok {
		return protocompile.SearchResult{Proto: file}, nil
	}

	if p.embedded {
		index, err := googleapisIndex()
		if err != nil {
			return protocompile.SearchResult{}, err
		}

		if file, ok := index[path]; ok {
			return protocompile.SearchResult{Proto: file}, nil
		}
	}

	return protocompile.SearchResult{}, protoregistry.NotFound
}
