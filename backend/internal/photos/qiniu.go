package photos

import (
	"context"
	"errors"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/qiniu/go-sdk/v7/client"
	"github.com/qiniu/go-sdk/v7/storagev2/credentials"
	httpclient "github.com/qiniu/go-sdk/v7/storagev2/http_client"
	"github.com/qiniu/go-sdk/v7/storagev2/objects"
	"github.com/qiniu/go-sdk/v7/storagev2/region"
	"github.com/qiniu/go-sdk/v7/storagev2/uptoken"
)

type Bucket struct {
	name, base  string
	credentials *credentials.Credentials
	regions     region.RegionsProvider
	objects     *objects.Bucket
}

func FromEnv() (*Bucket, error) {
	name, base := os.Getenv("QINIU_S3_BUCKET"), strings.TrimRight(os.Getenv("QINIU_PUBLIC_BASE_URL"), "/")
	ak, sk := os.Getenv("QINIU_ACCESS_KEY"), os.Getenv("QINIU_SECRET_KEY")
	if name == "" && base == "" && ak == "" && sk == "" {
		return nil, nil
	}
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || name == "" || ak == "" || sk == "" {
		return nil, errors.New("incomplete Qiniu configuration or invalid public HTTPS base URL")
	}
	query, err := region.NewBucketRegionsQuery(httpclient.DefaultBucketHosts(), nil)
	if err != nil {
		return nil, errors.New("cannot initialize Qiniu region discovery")
	}
	cred := credentials.NewCredentials(ak, sk)
	provider := query.Query(ak, name)
	return NewBucket(name, base, cred, provider), nil
}

// NewBucket constructs a storage adapter from explicit credentials and a region provider.
func NewBucket(name, base string, cred *credentials.Credentials, provider region.RegionsProvider) *Bucket {
	obj := objects.NewObjectsManager(&objects.ObjectsManagerOptions{Options: httpclient.Options{Credentials: cred, Regions: provider}}).Bucket(name)
	return &Bucket{name, base, cred, provider, obj}
}

func (b *Bucket) Name() string              { return b.name }
func (b *Bucket) ReadURL(key string) string { return b.base + "/" + key }
func (b *Bucket) Authorize(ctx context.Context, key, mime string, size int64, expires time.Time) (string, string, error) {
	regions, err := b.regions.GetRegions(ctx)
	if err != nil {
		return "", "", err
	}
	if len(regions) == 0 || len(regions[0].Up.Preferred) == 0 {
		return "", "", errors.New("missing upload endpoint")
	}
	policy, err := uptoken.NewPutPolicyWithKey(b.name, key, expires)
	if err != nil {
		return "", "", err
	}
	policy.SetInsertOnly(1).SetDetectMime(1).SetMimeLimit(mime).SetFsizeMin(size).SetFsizeLimit(size)
	signed, err := uptoken.NewSigner(policy, b.credentials).GetUpToken(ctx)
	return "https://" + regions[0].Up.Preferred[0], signed, err
}
func (b *Bucket) Stat(ctx context.Context, key string) (string, int64, error) {
	obj, err := b.objects.Object(key).Stat().Call(ctx)
	if err != nil {
		return "", 0, err
	}
	return obj.MimeType, obj.Size, nil
}

func (b *Bucket) Delete(ctx context.Context, key string) error {
	err := b.objects.Object(key).Delete().Call(ctx)
	var info *client.ErrorInfo
	if errors.As(err, &info) && info.Code == 612 {
		return nil
	}
	return err
}
