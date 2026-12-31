/*
Copyright © 2020 Christian González Di Antonio christian@slashdevops.com

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/
package awshelper

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
)

const (
	exampleAccessKeyID     = "AKIAIOSFODNN7EXAMPLE"
	exampleSecretAccessKey = "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"
)

// unsetAWSEnv removes every AWS_* variable for the duration of the test, so the
// result depends neither on the developer's environment nor on other tests.
func unsetAWSEnv(t *testing.T) {
	t.Helper()
	for _, kv := range os.Environ() {
		key, value, _ := strings.Cut(kv, "=")
		if !strings.HasPrefix(key, "AWS_") {
			continue
		}
		t.Setenv(key, value) // restores the original value when the test ends
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLoadConfig(t *testing.T) {
	// Every case sets AWS_SHARED_CREDENTIALS_FILE and AWS_CONFIG_FILE, otherwise
	// the SDK reads the developer's own files in ~/.aws
	testCases := []struct {
		name       string
		envVars    map[string]string
		want       aws.Credentials
		wantRegion string
	}{
		{
			name: "EnvVars",
			envVars: map[string]string{
				"AWS_SHARED_CREDENTIALS_FILE": "testdata/nothing",
				"AWS_CONFIG_FILE":             "testdata/nothing",
				"AWS_ACCESS_KEY_ID":           exampleAccessKeyID,
				"AWS_SECRET_ACCESS_KEY":       exampleSecretAccessKey,
				"AWS_SESSION_TOKEN":           "TheToken",
				"AWS_REGION":                  "eu-west-1",
			},
			want: aws.Credentials{
				AccessKeyID:     exampleAccessKeyID,
				SecretAccessKey: exampleSecretAccessKey,
				SessionToken:    "TheToken",
				Source:          "EnvConfigCredentials",
			},
			wantRegion: "eu-west-1",
		},
		{
			name: "FilesDefaultProfile",
			envVars: map[string]string{
				"AWS_SHARED_CREDENTIALS_FILE": "testdata/default/credentials",
				"AWS_CONFIG_FILE":             "testdata/default/config",
			},
			want: aws.Credentials{
				AccessKeyID:     exampleAccessKeyID,
				SecretAccessKey: exampleSecretAccessKey,
				SessionToken:    "DefaultToken",
				Source:          "SharedConfigCredentials: testdata/default/credentials",
			},
			wantRegion: "eu-west-1",
		},
		{
			name: "FilesNamedProfile",
			envVars: map[string]string{
				"AWS_SHARED_CREDENTIALS_FILE": "testdata/case1/credentials",
				"AWS_CONFIG_FILE":             "testdata/case1/config",
				"AWS_PROFILE":                 "case1",
			},
			want: aws.Credentials{
				AccessKeyID:     exampleAccessKeyID,
				SecretAccessKey: exampleSecretAccessKey,
				Source:          "SharedConfigCredentials: testdata/case1/credentials",
			},
			wantRegion: "us-west-1",
		},
		{
			name: "EnvVarsOverrideFiles",
			envVars: map[string]string{
				"AWS_SHARED_CREDENTIALS_FILE": "testdata/default/credentials",
				"AWS_CONFIG_FILE":             "testdata/default/config",
				"AWS_ACCESS_KEY_ID":           exampleAccessKeyID,
				"AWS_SECRET_ACCESS_KEY":       exampleSecretAccessKey,
				"AWS_SESSION_TOKEN":           "EnvToken",
			},
			want: aws.Credentials{
				AccessKeyID:     exampleAccessKeyID,
				SecretAccessKey: exampleSecretAccessKey,
				SessionToken:    "EnvToken",
				Source:          "EnvConfigCredentials",
			},
			wantRegion: "eu-west-1",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			unsetAWSEnv(t)
			for key, value := range tc.envVars {
				t.Setenv(key, value)
			}

			cfg, err := LoadConfig(t.Context(), slog.New(slog.DiscardHandler))
			if err != nil {
				t.Fatal(err)
			}

			got, err := cfg.Credentials.Retrieve(t.Context())
			if err != nil {
				t.Fatalf("getting the credentials: %s", err)
			}
			if got.AccessKeyID != tc.want.AccessKeyID ||
				got.SecretAccessKey != tc.want.SecretAccessKey ||
				got.SessionToken != tc.want.SessionToken ||
				got.Source != tc.want.Source {
				t.Errorf("credentials:\n got: %+v\nwant: %+v", got, tc.want)
			}
			if cfg.Region != tc.wantRegion {
				t.Errorf("region: got %q, want %q", cfg.Region, tc.wantRegion)
			}
		})
	}
}

// fakeSTS answers to AssumeRole with the credentials ASSUMED, and records the
// role of the requests.
func fakeSTS(t *testing.T) (url string, roles *[]string) {
	t.Helper()

	roles = new([]string)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*roles = append(*roles, r.FormValue("Action")+" "+r.FormValue("RoleArn"))
		action := r.FormValue("Action")
		w.Header().Set("Content-Type", "text/xml")
		_, _ = fmt.Fprintf(w, `<%[1]sResponse xmlns="https://sts.amazonaws.com/doc/2011-06-15/"><%[1]sResult><Credentials>
			<AccessKeyId>ASSUMED</AccessKeyId><SecretAccessKey>secret</SecretAccessKey><SessionToken>token</SessionToken>
			<Expiration>2100-01-01T00:00:00Z</Expiration></Credentials></%[1]sResult></%[1]sResponse>`, action)
	}))
	t.Cleanup(srv.Close)

	return srv.URL, roles
}

func TestLoadConfigAssumesRole(t *testing.T) {
	const role = "arn:aws:iam::123456789012:role/exporter"

	testCases := []struct {
		name    string
		envVars map[string]string
		want    string
	}{
		{
			name: "RoleARN",
			envVars: map[string]string{
				"AWS_ACCESS_KEY_ID":     exampleAccessKeyID,
				"AWS_SECRET_ACCESS_KEY": exampleSecretAccessKey,
			},
			want: "AssumeRole " + role,
		},
		{
			// The role is the one of the web identity, it cannot assume itself again
			name:    "WebIdentity",
			envVars: map[string]string{"AWS_WEB_IDENTITY_TOKEN_FILE": "testdata/webidentity/token"},
			want:    "AssumeRoleWithWebIdentity " + role,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			url, roles := fakeSTS(t)

			unsetAWSEnv(t)
			t.Setenv("AWS_SHARED_CREDENTIALS_FILE", "testdata/nothing")
			t.Setenv("AWS_CONFIG_FILE", "testdata/nothing")
			t.Setenv("AWS_REGION", "eu-west-1")
			t.Setenv("AWS_ENDPOINT_URL_STS", url)
			t.Setenv("AWS_ROLE_ARN", role)
			for key, value := range tc.envVars {
				t.Setenv(key, value)
			}

			cfg, err := LoadConfig(t.Context(), slog.New(slog.DiscardHandler))
			if err != nil {
				t.Fatal(err)
			}
			got, err := cfg.Credentials.Retrieve(t.Context())
			if err != nil {
				t.Fatal(err)
			}

			if got.AccessKeyID != "ASSUMED" {
				t.Errorf("got credentials %q, want the ones of the role", got.AccessKeyID)
			}
			if len(*roles) != 1 || (*roles)[0] != tc.want {
				t.Errorf("requests to STS: got %q, want only %q", *roles, tc.want)
			}
			if cfg.Region != "eu-west-1" {
				t.Errorf("region: got %q", cfg.Region)
			}
		})
	}
}
