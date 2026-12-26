// Package lab contains the local beta's closed set of synthetic endpoints.
package lab

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

func Client(caPath, name string) (*http.Client, error) {
	pem, err := os.ReadFile(caPath)
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		return nil, errors.New("invalid lab CA")
	}
	return &http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{ServerName: name, RootCAs: pool, MinVersion: tls.VersionTLS12}}}, nil
}

// Only the run-specific credentials produced by the local AWS Emulator are read.
func inventoryClient() (*s3.Client, error) {
	const dir = "/aws/9297/"
	client, err := Client(dir+"ca.pem", "127.0.0.1")
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(dir + "emulator_credentials")
	if err != nil {
		return nil, err
	}
	keys := map[string]string{}
	for _, line := range strings.Split(string(b), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok {
			keys[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	if keys["aws_access_key_id"] == "" || keys["aws_secret_access_key"] == "" {
		return nil, errors.New("missing emulator keys")
	}
	return s3.New(s3.Options{HTTPClient: readOnlyInventory{client}, Region: "us-east-1", BaseEndpoint: aws.String("https://aws:9297"), UsePathStyle: true, RetryMaxAttempts: 1, Credentials: credentials.NewStaticCredentialsProvider(keys["aws_access_key_id"], keys["aws_secret_access_key"], "")}), nil
}

// Restrict this transport to the emulator's bucket list, including SDK retries.
type readOnlyInventory struct{ client *http.Client }

func (t readOnlyInventory) Do(r *http.Request) (*http.Response, error) {
	if r.Method != http.MethodGet || r.URL.Scheme != "https" || r.URL.Host != "aws:9297" || r.URL.EscapedPath() != "/" || r.URL.User != nil || (r.Host != "" && r.Host != r.URL.Host) {
		return nil, errors.New("operation outside lab inventory")
	}
	t.client.CheckRedirect = httpClient.CheckRedirect
	return t.client.Do(r)
}
