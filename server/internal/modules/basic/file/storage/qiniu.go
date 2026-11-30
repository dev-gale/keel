package storage

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/qiniu/go-sdk/v7/auth/qbox"
	qiniu "github.com/qiniu/go-sdk/v7/storage"

	"keel/server/internal/config"
)

type Qiniu struct {
	mac    *qbox.Mac
	bucket string
	domain string
	cfg    qiniu.Config
	client *http.Client
}

func NewQiniu(cfg config.QiniuConfig) (*Qiniu, error) {
	if cfg.AccessKey == "" || cfg.SecretKey == "" || cfg.Bucket == "" || cfg.Domain == "" {
		return nil, fmt.Errorf("qiniu storage requires access_key, secret_key, bucket and domain")
	}
	return &Qiniu{
		mac: qbox.NewMac(cfg.AccessKey, cfg.SecretKey), bucket: cfg.Bucket,
		domain: strings.TrimRight(cfg.Domain, "/"),
		cfg:    qiniu.Config{UseHTTPS: true, UseCdnDomains: false},
		client: &http.Client{Timeout: 30 * time.Second},
	}, nil
}

func (q *Qiniu) Name() string   { return "qiniu" }
func (q *Qiniu) Bucket() string { return q.bucket }

func (q *Qiniu) Put(ctx context.Context, key string, reader io.Reader, size int64, contentType string) error {
	policy := qiniu.PutPolicy{Scope: q.bucket}
	token := policy.UploadToken(q.mac)
	uploader := qiniu.NewFormUploader(&q.cfg)
	ret := qiniu.PutRet{}
	err := uploader.Put(ctx, &ret, token, key, reader, size, &qiniu.PutExtra{MimeType: contentType})
	return err
}

func (q *Qiniu) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	deadline := time.Now().Add(5 * time.Minute).Unix()
	url := qiniu.MakePrivateURL(q.mac, q.domain, key, deadline)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := q.client.Do(request)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		resp.Body.Close()
		return nil, fmt.Errorf("qiniu download returned %s", resp.Status)
	}
	return resp.Body, nil
}

func (q *Qiniu) Delete(ctx context.Context, key string) error {
	manager := qiniu.NewBucketManager(q.mac, &q.cfg)
	return manager.Delete(q.bucket, key)
}

func (q *Qiniu) SignedURL(ctx context.Context, key string, expires time.Duration) (string, error) {
	deadline := time.Now().Add(expires).Unix()
	return qiniu.MakePrivateURL(q.mac, q.domain, key, deadline), nil
}
