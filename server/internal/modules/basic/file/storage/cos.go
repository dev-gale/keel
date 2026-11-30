package storage

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/tencentyun/cos-go-sdk-v5"

	"keel/server/internal/config"
)

type COS struct {
	client    *cos.Client
	bucket    string
	secretID  string
	secretKey string
}

func NewCOS(cfg config.COSConfig) (*COS, error) {
	if cfg.SecretID == "" || cfg.SecretKey == "" || cfg.Bucket == "" || cfg.Region == "" {
		return nil, fmt.Errorf("cos storage requires secret_id, secret_key, bucket and region")
	}
	baseURL := cfg.BaseURL
	if baseURL == "" {
		baseURL = fmt.Sprintf("https://%s.cos.%s.myqcloud.com", cfg.Bucket, cfg.Region)
	}
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return nil, err
	}
	client := cos.NewClient(&cos.BaseURL{BucketURL: parsed}, &http.Client{
		Timeout: 60 * time.Second,
		Transport: &cos.AuthorizationTransport{
			SecretID:  cfg.SecretID,
			SecretKey: cfg.SecretKey,
		},
	})
	return &COS{client: client, bucket: cfg.Bucket, secretID: cfg.SecretID, secretKey: cfg.SecretKey}, nil
}

func (c *COS) Name() string   { return "cos" }
func (c *COS) Bucket() string { return c.bucket }

func (c *COS) Put(ctx context.Context, key string, reader io.Reader, size int64, contentType string) error {
	options := &cos.ObjectPutOptions{ObjectPutHeaderOptions: &cos.ObjectPutHeaderOptions{ContentType: contentType}}
	if size > 0 {
		options.ContentLength = size
	}
	_, err := c.client.Object.Put(ctx, key, reader, options)
	return err
}

func (c *COS) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	resp, err := c.client.Object.Get(ctx, key, nil)
	if err != nil {
		return nil, err
	}
	return resp.Body, nil
}

func (c *COS) Delete(ctx context.Context, key string) error {
	_, err := c.client.Object.Delete(ctx, key)
	return err
}

func (c *COS) SignedURL(ctx context.Context, key string, expires time.Duration) (string, error) {
	u, err := c.client.Object.GetPresignedURL(ctx, http.MethodGet, key, c.secretID, c.secretKey, expires, nil)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(u.String()), nil
}
