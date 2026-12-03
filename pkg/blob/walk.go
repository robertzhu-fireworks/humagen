package blob

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"cloud.google.com/go/storage"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"google.golang.org/api/iterator"
)

// ObjectWalker lists stored object metadata in key order, without opening its
// bytes. It starts strictly after the provided key. A false visitor result
// stops the walk without reading further pages.
type ObjectWalker interface {
	WalkObjects(ctx context.Context, tenant, prefix, after string, visit func(Info) bool) error
}

func checkWalkPrefix(tenant, prefix string) error {
	if prefix == "" {
		return check(tenant, "x")
	}
	return check(tenant, strings.TrimSuffix(prefix, "/"))
}

func (m *Memory) WalkObjects(ctx context.Context, tenant, prefix, after string, visit func(Info) bool) error {
	if err := checkWalkPrefix(tenant, prefix); err != nil {
		return err
	}
	objects, err := m.List(ctx, tenant, prefix)
	if err != nil {
		return err
	}
	for _, object := range objects {
		if err := ctx.Err(); err != nil {
			return err
		}
		if object.Key > after && !visit(object) {
			break
		}
	}
	return nil
}

func (d *Disk) WalkObjects(ctx context.Context, tenant, prefix, after string, visit func(Info) bool) error {
	if err := checkWalkPrefix(tenant, prefix); err != nil {
		return err
	}
	base := path.Join(tenant, path.Dir(prefix))
	root := d.root.FS()
	if _, err := fs.Stat(root, base); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	stopped := errors.New("blob: stopped walking objects")

	// Directory paths compare with their trailing slash when ordering keys.
	// A directory named "a" follows a sibling file named "a-1".
	var walk func(string) error
	walk = func(dir string) error {
		entries, err := fs.ReadDir(root, dir)
		if err != nil {
			return err
		}
		slices.SortFunc(entries, func(a, b fs.DirEntry) int {
			key := func(e fs.DirEntry) string {
				if e.IsDir() {
					return e.Name() + "/"
				}
				return e.Name()
			}
			return strings.Compare(key(a), key(b))
		})
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			name := path.Join(dir, entry.Name())
			key := strings.TrimPrefix(name, tenant+"/")
			if entry.IsDir() {
				dirPrefix := key + "/"
				if !strings.HasPrefix(dirPrefix, prefix) && !strings.HasPrefix(prefix, dirPrefix) {
					continue
				}
				if dirPrefix < after && !strings.HasPrefix(after, dirPrefix) {
					continue
				}
				if err := walk(name); err != nil {
					return err
				}
			} else if entry.Type().IsRegular() && key > after && strings.HasPrefix(key, prefix) && !strings.HasSuffix(key, ".part") {
				info, err := entry.Info()
				if err != nil {
					return err
				}
				if !visit(Info{Key: key, Size: info.Size(), At: info.ModTime()}) {
					return stopped
				}
			}
		}
		return nil
	}
	if err := walk(base); err != nil && !errors.Is(err, stopped) {
		return err
	}
	return nil
}

func (s *S3) WalkObjects(ctx context.Context, tenant, prefix, after string, visit func(Info) bool) error {
	if err := checkWalkPrefix(tenant, prefix); err != nil {
		return err
	}
	root := s.prefix + tenant + "/"
	input := &s3.ListObjectsV2Input{Bucket: aws.String(s.bucket), Prefix: aws.String(root + prefix)}
	if after != "" {
		input.StartAfter = aws.String(root + after)
	}
	pages := s3.NewListObjectsV2Paginator(s.client, input)
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return fmt.Errorf("blob: s3: %w", err)
		}
		for _, object := range page.Contents {
			key, ok := strings.CutPrefix(aws.ToString(object.Key), root)
			if ok && key > after && check(tenant, key) == nil &&
				!visit(Info{Key: key, Size: aws.ToInt64(object.Size), At: aws.ToTime(object.LastModified)}) {
				return nil
			}
		}
	}
	return nil
}

func (g *GCS) WalkObjects(ctx context.Context, tenant, prefix, after string, visit func(Info) bool) error {
	if err := checkWalkPrefix(tenant, prefix); err != nil {
		return err
	}
	root := g.prefix + tenant + "/"
	query := &storage.Query{Prefix: root + prefix}
	if after != "" {
		query.StartOffset = root + after
	}
	objects := g.bucket.Objects(ctx, query)
	for {
		object, err := objects.Next()
		if errors.Is(err, iterator.Done) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("blob: gcs: %w", err)
		}
		key, ok := strings.CutPrefix(object.Name, root)
		if ok && key > after && check(tenant, key) == nil && !visit(gcsInfo(key, object)) {
			return nil
		}
	}
}
